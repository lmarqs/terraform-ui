package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/editor"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/navigation"
	"github.com/lmarqs/terraform-ui/internal/planreview"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/riskassess"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/internal/ui/components"
	"github.com/lmarqs/terraform-ui/internal/ui/views"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuivalidate "github.com/lmarqs/terraform-ui/plugins/validate"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
)

// StandaloneConfig configures the app to run a single plugin without
// home screen or inter-plugin navigation (the fzf model).
type StandaloneConfig struct {
	PluginID string // the verb's plugin: ending it ends the program
	EntryID  string // the plugin activated at startup; empty means PluginID
	Activate func(sdk.Plugin) tea.Cmd
}

func (c StandaloneConfig) entryID() string {
	if c.EntryID != "" {
		return c.EntryID
	}
	return c.PluginID
}

// contextHolder is a heap-allocated indirection so that plugin closures
// captured at Init() see the App's *current* Context after every atomic
// replacement. App is passed by value through bubbletea's Update loop, so a
// closure that captures &App's current field would observe a stale copy;
// shared indirection through a holder makes the live read trivially correct.
type contextHolder struct {
	current *sdk.Context
	screen  sdk.Screen
	member  *config.ChildConfig // the settings the next Context is built from
	reading *workspaceRead      // not nil until terraform names the workspace of the next Context
	failure error               // why the session cannot start in its member
}

// workspaceRead asks terraform for the workspace selected in dir, whose settings the
// next Context needs. No other terraform work starts meanwhile.
type workspaceRead struct {
	dir     string
	member  *config.ChildConfig
	request *sdk.ContextSwitchRequestMsg // the switch that waits; nil for the startup Context
	startup bool                         // there is no Context yet to stay on
}

type App struct {
	cfg         config.Config
	svc         sdk.Service
	registry    *plugin.Registry
	holder      *contextHolder
	review      *planreview.Review
	risk        *riskassess.Coordinator
	bus         *sdk.EventBus
	sourceIndex *terraform.SourceIndex
	rootCfg     *config.RootConfig
	configErr   error
	standalone  *StandaloneConfig
	width       int
	height      int

	// startupPins are the root -target pins that the pending startup member pick
	// carries into its Context, nil once no such pick is pending.
	startupPins sdk.Pins

	heldKeys []tea.KeyMsg // pressed during a workspaceRead, for the view it leads to

	header        components.Header
	contentBorder components.ContentBorder
	commandBar    components.CommandBar
	statusBar     components.StatusBar
	homeView      views.HomeView

	nav             *navigation.Navigation
	activeOverlay   sdk.Overlay
	activeChdir     sdk.Chdir     // tracks last known active chdir for header updates
	activeWorkspace sdk.Workspace // tracks current workspace for config re-resolution
	lockInfo        *sdk.StateLock
	staleState      bool
	commandMode     bool
	commandInput    string
	commandError    string

	input inputPrompt
}

func NewApp(cfg config.Config, svc sdk.Service, registry *plugin.Registry, rootCfg *config.RootConfig, standalone ...*StandaloneConfig) App {
	workDir := cfg.WorkingDir()
	sourceIndex, _ := terraform.NewSourceIndex(workDir)
	header := components.NewHeader(workDir, sdk.WorkspaceDefault.String())
	if cfg.Chdir != "" {
		header = header.WithChdir(cfg.Chdir)
	} else if cfg.BaseDir != "" {
		header = header.WithChdir(cfg.BaseDir)
	}

	bus := sdk.NewEventBus(registry.All())

	var sc *StandaloneConfig
	var verb string
	if len(standalone) > 0 && standalone[0] != nil {
		sc = standalone[0]
		verb = sc.PluginID
	}

	var childCfg *config.ChildConfig
	var configErr error
	if rootCfg != nil {
		childCfg, configErr = config.LoadMember(cfg.Dir, startupDir(cfg))
		if member, ok := loneMemberPick(cfg, rootCfg, registry); ok && sc == nil && configErr == nil {
			_, configErr = config.LoadMember(cfg.Dir, filepath.Join(cfg.Dir, member))
		}
	}

	review := planreview.New()
	app := App{
		cfg:           cfg,
		svc:           svc,
		registry:      registry,
		holder:        &contextHolder{screen: sdk.DefaultScreen, member: childCfg},
		review:        review,
		risk:          riskassess.New(cfg, review),
		bus:           bus,
		sourceIndex:   sourceIndex,
		rootCfg:       rootCfg,
		configErr:     configErr,
		standalone:    sc,
		startupPins:   startupPinsFrom(cfg.Pins),
		header:        header,
		contentBorder: components.NewContentBorder(),
		commandBar:    components.NewCommandBar(),
		statusBar:     components.NewStatusBar().WithBinaryName(filepath.Base(cfg.TerraformBinary())),
		homeView:      views.NewHomeView(registry.MenuItems()),
	}
	app.nav = navigation.New(navigation.Config{
		Registry:  registry,
		Cancel:    app.cancelPlugin,
		Verb:      verb,
		IsRequest: func(msg tea.Msg) bool { _, ok := msg.(tfuiplan.ApplyRequestMsg); return ok },
	})
	return app
}

// loadMember returns the settings that the tfui.hcl in dir declares, nil without any.
func (a App) loadMember(dir string) (*config.ChildConfig, error) {
	if a.rootCfg == nil {
		return nil, nil
	}
	return config.LoadMember(a.cfg.Dir, dir)
}

// loneMemberPick returns the member that the full TUI picks at startup without
// asking: the project's only one.
func loneMemberPick(cfg config.Config, rootCfg *config.RootConfig, registry *plugin.Registry) (string, bool) {
	if _, picks := registry.ByID("chdir"); !picks || cfg.Chdir != "" || cfg.PreloadedData || len(rootCfg.Members) != 1 {
		return "", false
	}
	return rootCfg.Members[0].Path, true
}

// ConfigError is why the member the session starts in cannot be used. The App must
// not run when it is non-nil: terraform would run without that member's settings. The
// App also ends by itself when it finds such an error, so ask again after the run.
func (a App) ConfigError() error {
	if a.holder.failure != nil {
		return a.holder.failure
	}
	return a.configErr
}

// ActivePlugin returns the currently active plugin (for output extraction after TUI exit).
func (a App) ActivePlugin() sdk.Plugin {
	return a.nav.Active()
}

// IsStandalone reports whether the app is running in standalone mode.
func (a App) IsStandalone() bool {
	return a.standalone != nil
}

func (a App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		// Defer the member picker to Update() where mutations persist. It comes first: the
		// pick of a lone member then takes the place of the startup Context.
		func() tea.Msg { return openContextOnStartupMsg{} },
		a.readWorkspace(a.svc, &workspaceRead{dir: startupDir(a.cfg), member: a.holder.member, startup: true}),
	}

	// Seed holder with a bootstrap Context so plugins that read deps.Context()
	// during Init never see a nil pointer. No key acts on it: the startup Context
	// replaces it once terraform names the selected workspace. Every later Context
	// goes through replaceContext, which tells the plan review.
	a.holder.current = a.startupContext(sdk.WorkspaceDefault)

	holder := a.holder
	deps := plugin.PluginDeps{
		Logger:      logging.Logger(),
		Service:     a.holder.current.Service,
		Context:     func() *sdk.Context { return holder.current },
		Screen:      func() sdk.Screen { return holder.screen },
		PlanCurrent: a.review.Current,
		ReloadSettings: func() error {
			member, err := a.loadMember(holder.current.WorkingDir)
			if err == nil {
				holder.member = member
			}
			return err
		},
		Pin: func(addresses ...string) tea.Cmd {
			return func() tea.Msg { return sdk.PinToggleRequestMsg{Addresses: addresses} }
		},
		ClearPins: func() tea.Cmd {
			return func() tea.Msg { return sdk.PinClearRequestMsg{} }
		},
	}

	for _, p := range a.registry.All() {
		pluginDeps := deps
		requester := p.ID()
		pluginDeps.RequestAssessment = func(summary *sdk.PlanSummary) (sdk.AssessmentID, tea.Cmd) {
			return a.risk.Request(requester, holder.current, summary)
		}
		pluginDeps.RequestPlan = func() (sdk.PlanRequestID, tea.Cmd) {
			return a.risk.RequestPlan(requester, holder.current)
		}
		if cmd := p.Init(&pluginDeps); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return tea.Batch(cmds...)
}

// --- Messages ---

type workspaceLoadedMsg struct {
	read      *workspaceRead
	workspace sdk.Workspace
	err       error
}

type openContextOnStartupMsg struct{}

// UserRequest returns the request that msg carries for the view that made it, or msg
// itself if it is none. A program's message filter sees the message that carries it.
func UserRequest(msg tea.Msg) tea.Msg { return navigation.UserRequest(msg) }

// --- Async commands ---

// readWorkspace starts read, which replaces a pending one. svc runs in read.dir.
func (a App) readWorkspace(svc sdk.Service, read *workspaceRead) tea.Cmd {
	a.holder.reading = read
	return func() tea.Msg {
		name, err := svc.Workspace(context.Background())
		if err != nil {
			return workspaceLoadedMsg{read: read, workspace: sdk.WorkspaceDefault, err: err}
		}
		return workspaceLoadedMsg{read: read, workspace: sdk.NewWorkspace(name)}
	}
}

// --- Update ---

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	wasBusy := isBusy(a.nav.Active())
	model, cmd := a.update(msg)
	app := model.(App)
	if !wasBusy && isBusy(app.nav.Active()) {
		app.nav.Supersede()
	}
	if app.input.isOpen() {
		app.commandError = "" // it would hide the prompt, which takes the next key
	}
	cmd = app.nav.Tie(cmd)
	if app.holder.reading != nil || len(app.heldKeys) == 0 {
		return app, cmd
	}
	cmds, keys := []tea.Cmd{cmd}, app.heldKeys
	app.heldKeys = nil
	for _, key := range keys {
		model, cmd := app.Update(key)
		app = model.(App)
		cmds = append(cmds, cmd)
	}
	return app, tea.Batch(cmds...)
}

func (a App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	msg, ok := a.nav.Accept(msg)
	if !ok {
		return a, nil
	}
	switch msg := msg.(type) {
	case workspaceLoadedMsg:
		return a, a.workspaceLoaded(msg)

	case openContextOnStartupMsg:
		if a.standalone != nil {
			return a, nil
		}
		// Skip chdir picker if scope is pre-set or data is loaded externally
		if a.cfg.Chdir != "" || a.cfg.PreloadedData {
			a.startupPins = nil
			return a, nil
		}
		// On startup, activate the chdir plugin directly for member selection
		if p, ok := a.registry.ByID("chdir"); ok {
			return a, a.navigateTo(p)
		}
		a.startupPins = nil
		return a, nil

	case sdk.PinToggleRequestMsg:
		if !a.requireIdle("pin") {
			return a, nil
		}
		current := a.holder.current
		if current == nil {
			return a, nil
		}
		next := current.TogglePins(msg.Addresses...)
		return a, a.bus.Dispatch(a.replaceContext(next, sdk.ContextPinsChanged)())

	case sdk.PinClearRequestMsg:
		return a, a.clearPins()

	case sdk.ContextSwitchRequestMsg:
		// Single chokepoint: chdir/workspace plugins emit this when the user
		// picks a member or workspace. The App rebuilds Context (atomic
		// replacement, ADR-0018) and dispatches ContextChangedEvent on the
		// bus for plugins to react to. The App owns path resolution: relative
		// chdir → absolute via filepath.Join with the project root.
		//
		// Busy-guard: ADR-0016 forbids reentrant terraform calls; switching
		// chdir/workspace while a plugin holds DirLock would either deadlock
		// (ExecService rejects) or strand the running command pointing at the
		// old context. Reject upfront with a uniform message. A workspace that
		// terraform already selected is the exception: refusing it would leave the
		// App on the old one.
		if !msg.Selected && !a.requireIdle("context-switch") {
			return a, nil
		}
		if msg.Selected {
			return a, a.switchContext(msg)
		}
		dir := a.memberDir(msg.Chdir)
		member, err := a.loadMember(dir)
		if err != nil {
			return a, a.refuseSwitch(msg, err)
		}
		if msg.Workspace == "" {
			return a, a.switchToSelectedWorkspace(msg, dir, member)
		}
		a.holder.member = member
		return a, a.switchContext(msg)

	case sdk.PlanCompletedEvent:
		if !a.review.Complete(msg.Request, msg.Context) {
			return a, nil
		}
		a.risk.CancelPlans()
		waiting := a.viewAwaitingPlan()
		// The unpin is the plan's own Context change: it lands before the
		// completion, so plugins that reset on it keep the plan.
		prune := a.pruneStalePins(msg.Summary)
		completed := a.bus.Dispatch(msg)
		if a.nav.Active() == nil {
			// The user left for home while the plan ran, when the busy guard
			// refused to clear the pins.
			return a, tea.Batch(prune, completed, a.clearPins())
		}
		if waiting == nil {
			return a, tea.Batch(prune, completed)
		}
		// The unpin also reset the open view, so the completion found no request
		// to replace. Activating a view that did replace its request does nothing.
		return a, tea.Batch(prune, completed, a.activate(waiting))

	case riskassess.Result:
		if msg.Stale() {
			return a, nil
		}
		return a, tea.Batch(a.bus.Dispatch(msg.Event), a.clearPinsLeftAtHome())

	case riskassess.PlanResult:
		if msg.Stale() {
			return a, nil
		}
		return a, tea.Batch(a.bus.Dispatch(msg.Event), a.clearPinsLeftAtHome())

	case sdk.PlanInvalidatedEvent:
		return a, a.invalidatePlan()

	case sdk.LockDetectedEvent:
		a.lockInfo = msg.Lock
		a.header = a.header.WithLockInfo(msg.Lock)
		return a, a.bus.Dispatch(msg)

	case sdk.LockClearedEvent:
		a.lockInfo = nil
		a.header = a.header.WithLockInfo(nil)
		return a, a.bus.Dispatch(msg)

	case sdk.StateRefreshedEvent:
		a.staleState = false
		a.header = a.header.WithStale(false)
		return a, a.bus.Dispatch(msg)

	case sdk.OverlayDismissMsg:
		a.activeOverlay = nil
		return a, nil

	case sdk.NavigateMsg:
		if p, ok := a.registry.ByID(msg.PluginID); ok {
			// Standalone mode: only allow NavPush navigation (sub-states)
			if a.standalone != nil && a.registry.NavBehaviorFor(msg.PluginID) != plugin.NavPush {
				return a, nil
			}
			return a, a.navigateTo(p)
		}
		return a, nil

	case sdk.DeactivateMsg:
		ended := a.endStartupPick()
		return a, tea.Batch(ended, a.follow(a.nav.Deactivate()))

	case sdk.RequestInputMsg:
		a.nav.Supersede()
		a.input.open(msg.Request)
		a.fitInput()
		return a, nil

	case sdk.EditRequestMsg:
		if a.sourceIndex == nil {
			return a, nil
		}
		var locs []editor.SourceLocation
		for _, addr := range msg.Addresses {
			if loc, ok := a.sourceIndex.Lookup(addr); ok {
				locs = append(locs, loc)
			}
		}
		if len(locs) == 0 {
			logging.Logger().Debug("editor.lookup.failed", "addresses", msg.Addresses)
			return a, nil
		}
		logging.Logger().Debug("editor.open", "addresses", msg.Addresses, "count", len(locs))
		return a, editor.OpenMultiple(locs)

	case editor.EditorClosedMsg:
		if msg.Modified {
			return a, func() tea.Msg { return sdk.PlanInvalidatedEvent{} }
		}
		return a, nil

	case sdk.TaintRequestMsg:
		cmd := a.openTaint("taint", tfuitaint.Input{Addrs: msg.Addresses, MarkedPinned: msg.MarkedPinned, Batch: msg.Batch, OfferPlan: true})
		return a, cmd

	case sdk.UntaintRequestMsg:
		cmd := a.openTaint("untaint", tfuitaint.Input{Addrs: msg.Addresses, MarkedPinned: msg.MarkedPinned, Batch: msg.Batch, OfferPlan: true})
		return a, cmd

	case sdk.ActionRefusedMsg:
		a.commandError = msg.Reason
		return a, nil

	case sdk.ImportRequestMsg:
		if p, ok := a.registry.ByID("import"); ok {
			a.nav.Step(p)
			return a, p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: msg.Address, OfferPlan: true})
		}
		return a, nil

	case tfuiplan.ApplyRequestMsg:
		if !a.review.Current(msg.Request) {
			// Plan asks the same module, so the user's next A replans, or applies the
			// newer plan that Plan shows.
			logging.Logger().Debug("apply.stale_plan", "plan", msg.PlanFile)
			return a, nil
		}
		if !a.requireIdle("apply") {
			return a, nil
		}
		if p, ok := a.registry.ByID("apply"); ok {
			logging.Logger().Debug("apply.open", "plan", msg.PlanFile, "auto_approve", msg.AutoApprove)
			a.nav.Step(p)
			return a, p.(*tfuiapply.Plugin).ApplyPlan(msg.PlanFile, tfuiapply.Input{
				AutoApprove: msg.AutoApprove,
				Lock:        msg.Lock,
				LockTimeout: msg.LockTimeout,
				Plan:        msg.Plan,
				Risk:        msg.Risk,
				Targeted:    msg.Targeted,
			})
		}
		return a, nil

	case tea.KeyMsg:
		if a.holder.reading != nil {
			return a.holdKey(msg)
		}
		return a.handleKey(msg)

	case tea.WindowSizeMsg:
		a.width = usableDimension(msg.Width, fallbackWidth)
		a.height = usableDimension(msg.Height, fallbackHeight)
		a.holder.screen = sdk.Screen{Width: a.width, Height: a.height}
		a.fitInput()
		return a, nil
	}

	// If an overlay is active, route messages to it
	if a.activeOverlay != nil {
		updated, cmd := a.activeOverlay.Update(msg)
		if updated == nil {
			a.activeOverlay = nil
		} else {
			a.activeOverlay = updated
		}
		return a, cmd
	}

	// Timer ticks route only to the active plugin (ticks are unscoped —
	// broadcasting would cause exponential growth when multiple timers run).
	// Inactive timers resume via Activate() on re-entry.
	if _, ok := msg.(sdkui.TimerTickMsg); ok {
		if active := a.nav.Active(); active != nil {
			_, cmd := active.Update(msg)
			return a, cmd
		}
		return a, nil
	}

	// Broadcast result messages to all plugins — each handles only its own types
	wasBusy := a.busyPlugin() != nil
	var cmds []tea.Cmd
	for _, p := range a.registry.All() {
		_, cmd := p.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	// Even a failed apply uses up the plan and its pins. Both end here, once Apply is
	// no longer busy: a key that is already queued would come before a message, and
	// apply the plan again or plan with the same pins.
	if _, ok := msg.(tfuiapply.ApplyResultMsg); ok {
		cmds = append(cmds, a.clearPins(), a.invalidatePlan())
	}
	if wasBusy {
		cmds = append(cmds, a.clearPinsLeftAtHome())
	}
	return a, tea.Batch(cmds...)
}

// holdKey keeps a key pressed before the workspace is known for the view that opens
// then. A standalone verb drops it: its view could be a question the user has not seen.
func (a App) holdKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Type == tea.KeyCtrlC:
		return a, tea.Quit
	case a.standalone == nil:
		a.heldKeys = append(a.heldKeys, msg)
	}
	return a, nil
}

// switchToSelectedWorkspace makes the switch msg asks for once terraform names the
// workspace selected in dir.
func (a *App) switchToSelectedWorkspace(msg sdk.ContextSwitchRequestMsg, dir string, member *config.ChildConfig) tea.Cmd {
	pending := a.holder.reading
	if pending != nil && pending.dir == dir {
		pending.member, pending.request = member, &msg
		return nil
	}
	return a.readWorkspace(a.svc.WithDir(dir), &workspaceRead{
		dir: dir, member: member, request: &msg, startup: pending != nil && pending.startup,
	})
}

// workspaceLoaded makes the Context that waited for the workspace.
func (a *App) workspaceLoaded(msg workspaceLoadedMsg) tea.Cmd {
	read := msg.read
	if read != a.holder.reading {
		return nil // a later switch replaced it
	}
	a.holder.reading = nil
	// Without the name, no one can tell which workspace block applies. A seeded plan or
	// state is read without terraform, which need not be there.
	if msg.err != nil && read.member != nil && len(read.member.Workspaces) > 0 && !a.cfg.PreloadedData {
		err := fmt.Errorf("the settings of %s depend on the workspace: %w", filepath.Join(read.dir, config.HCLConfigFileName), msg.err)
		a.heldKeys = nil
		if read.startup {
			a.holder.failure = err
			return tea.Quit
		}
		return a.refuseSwitch(*read.request, err)
	}
	if read.request != nil {
		a.holder.member = read.member
		request := *read.request
		request.Workspace = msg.workspace
		return a.switchContext(request)
	}
	a.activeChdir = a.startupChdir()
	a.activeWorkspace = msg.workspace
	a.header = a.header.WithWorkspace(msg.workspace.String())
	pins := a.startupPins
	next := a.startupContext(msg.workspace).WithPins(a.holder.current.Pins)
	switched := a.bus.Dispatch(a.replaceContext(next, sdk.ContextSwitched)())
	if a.standalone == nil {
		a.startupPins = pins // the member pick is still to come
		return switched
	}
	p, ok := a.registry.ByID(a.standalone.entryID())
	if !ok {
		return switched
	}
	a.nav.Start(p)
	if a.standalone.Activate != nil {
		return tea.Batch(switched, a.standalone.Activate(p))
	}
	if activatable, ok := p.(sdk.Activatable); ok {
		return tea.Batch(switched, activatable.Activate())
	}
	return switched
}

// refuseSwitch reports err and leaves the session on its Context.
func (a *App) refuseSwitch(msg sdk.ContextSwitchRequestMsg, err error) tea.Cmd {
	a.commandError = err.Error()
	return a.follow(a.nav.PickerRefused(msg.Closes))
}

// switchContext replaces the Context with the one msg names, on the settings in the holder.
func (a *App) switchContext(msg sdk.ContextSwitchRequestMsg) tea.Cmd {
	a.activeChdir = msg.Chdir
	a.activeWorkspace = msg.Workspace
	a.lockInfo = nil
	a.staleState = false
	a.header = a.header.WithChdir(msg.Chdir.String()).WithWorkspace(msg.Workspace.String()).WithLockInfo(nil).WithStale(false)
	next := a.rebuildContext(msg.Chdir, a.memberDir(msg.Chdir), msg.Workspace).WithPins(a.startupPins)
	switched := a.bus.Dispatch(a.replaceContext(next, sdk.ContextSwitched)())
	return tea.Batch(switched, a.follow(a.nav.PickerDone(msg.Closes)))
}

func (a App) memberDir(chdir sdk.Chdir) string { return filepath.Join(a.cfg.Dir, chdir.String()) }

func (a *App) invalidatePlan() tea.Cmd {
	a.review.Invalidate()
	a.staleState = true
	a.header = a.header.WithStale(true)
	return a.bus.Dispatch(sdk.PlanInvalidatedEvent{})
}

func (a App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	a.commandError = ""

	active := a.nav.Active()
	activeView := "home"
	if active != nil {
		activeView = active.ID()
	}
	if !a.takesText() && !frames.IsTextInput(msg) {
		logging.Logger().Debug("key.press", "key", msg.String(), "view", activeView)
	}

	// Overlay captures all input when active
	if a.activeOverlay != nil {
		updated, cmd := a.activeOverlay.Update(msg)
		if updated == nil {
			a.activeOverlay = nil
		} else {
			a.activeOverlay = updated
		}
		return a, cmd
	}

	// Input prompt mode
	if a.input.isOpen() {
		cmd := a.input.update(msg)
		return a, cmd
	}

	// Command input mode
	if a.commandMode {
		switch msg.String() {
		case "esc":
			a.commandMode = false
			a.commandInput = ""
		case "enter":
			a.commandMode = false
			input := a.commandInput
			// Auto-complete: if input matches a single plugin, use it
			if match := a.bestCommandMatch(input); match != "" {
				input = match
			}
			cmd := a.executeCommand(input)
			a.commandInput = ""
			return a, cmd
		case "tab":
			if match := a.bestCommandMatch(a.commandInput); match != "" {
				a.commandInput = match
			}
		case "backspace", "ctrl+h", "delete":
			if len(a.commandInput) > 0 {
				a.commandInput = a.commandInput[:len(a.commandInput)-1]
			} else {
				a.commandMode = false
			}
		default:
			if len(msg.String()) == 1 && msg.String() >= " " {
				a.commandInput += msg.String()
			}
		}
		return a, nil
	}

	// Global keys. A plugin capturing keys keeps all but ctrl+c and ctrl+s.
	global := msg.String()
	if a.capturesKeys() && global != "ctrl+c" && global != "ctrl+s" {
		global = ""
	}
	switch global {
	case "ctrl+c":
		return a, tea.Quit
	case "C":
		if a.standalone != nil {
			break
		}
		if p, ok := a.registry.ByID("context"); ok {
			return a, a.navigateTo(p)
		}
		return a, nil
	case "ctrl+s":
		logging.Logger().Info("screen.capture", "view", activeView)
		return a, nil
	case ":":
		if a.standalone != nil {
			break
		}
		a.nav.Supersede()
		a.commandMode = true
		a.commandInput = ""
		return a, nil
	case "q":
		// Sub-frames close first.
		if stackable, ok := active.(sdk.Stackable); ok && stackable.Stack().Depth() > 1 {
			stackable.Stack().Clear()
			return a, nil
		}
		if a.standalone != nil || active == nil {
			return a, a.cmdQuit()
		}
		return a, a.follow(a.nav.GoHome())
	default:
		if p, ok := a.switchTarget(global); ok {
			return a, a.navigateTo(p)
		}
	}

	// If a plugin is active, delegate key to it
	if active != nil {
		// For stackable plugins, route keys through the frame stack
		if stackable, ok := active.(sdk.Stackable); ok && !stackable.Stack().IsEmpty() {
			top := stackable.Stack().Peek()
			cmd := stackable.Stack().Update(msg)
			if !stackable.Stack().IsEmpty() {
				return a, cmd
			}
			ended := a.endStartupPick()
			change := a.nav.LastFrameClosed()
			if change.Quits && !a.requireIdle("quit") {
				stackable.Stack().Push(top) // the refused quit leaves the frame open
				return a, cmd
			}
			return a, tea.Batch(cmd, ended, a.follow(change))
		}
		_, cmd := active.Update(msg)
		return a, cmd
	}

	// Home screen key handling
	return a.updateHome(msg)
}

// takesText reports whether the next key goes to something the user types into.
// That text can hold a secret, so it stays out of the debug log.
func (a App) takesText() bool {
	return a.activeOverlay != nil || a.input.isOpen() || a.commandMode || a.capturesKeys()
}

func (a App) capturesKeys() bool {
	capturer, ok := a.nav.Active().(sdk.KeyCapturer)
	return ok && capturer.CapturesKeys()
}

func (a App) updateHome(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		a.homeView = a.homeView.MoveUp()
	case "down", "j":
		a.homeView = a.homeView.MoveDown()
	case "enter":
		item := a.homeView.SelectedItem()
		if p, ok := a.registry.ByKey(item.Key); ok {
			return a, a.navigateTo(p)
		}
		return a, nil
	default:
		// Check if key matches a plugin binding
		if p, ok := a.registry.ByKey(msg.String()); ok {
			return a, a.navigateTo(p)
		}
	}
	return a, nil
}

// switchTarget returns the plugin that key opens from any Home menu view, unless
// the view is that plugin's own. Home opens it through updateHome.
func (a App) switchTarget(key string) (sdk.Plugin, bool) {
	p, ok := a.registry.ByKey(key)
	if !ok || a.standalone != nil || a.navOf(p) != plugin.NavSwitch || !a.inMenuView() || p.ID() == a.nav.Active().ID() {
		return nil, false
	}
	return p, true
}

// inMenuView reports whether the active view is one the Home menu lists. The
// others are steps of a workflow, such as Apply's confirmation.
func (a App) inMenuView() bool {
	return a.nav.Active() != nil && a.registry.MenuVisible(a.nav.Active().ID())
}

func (a App) navOf(p sdk.Plugin) plugin.NavBehavior {
	return a.registry.NavBehaviorFor(p.ID())
}

func (a *App) navigateTo(p sdk.Plugin) tea.Cmd {
	// Busy-guard: a plugin switch may run terraform on Activate (plan, state,
	// apply via the menu, etc). While ANY plugin is Busy() the dir lock is
	// held; a fresh terraform call from a newly-activated plugin would
	// deadlock at ExecService. Reject the switch instead.
	if !a.requireIdle("navigate:" + p.ID()) {
		return nil
	}
	ended := a.endStartupPick()
	return tea.Batch(ended, a.follow(a.nav.Open(p)))
}

// follow does what a change of view leaves to the App.
func (a *App) follow(c navigation.Change) tea.Cmd {
	switch {
	case c.Quits:
		return tea.Quit
	case c.WentHome:
		// Leaving the plan/re-plan workflow ends the targeting selection (#38). The pins
		// end here, not in a message, because a key that reopens Plan can come first.
		return a.clearPins()
	}
	switch c.Entry {
	case navigation.Activate:
		return a.activate(c.View)
	case navigation.Reopen:
		return c.View.(sdk.Reopener).Reopen()
	case navigation.Tick:
		return func() tea.Msg { return sdkui.TimerTickMsg{} }
	}
	return nil
}

// endStartupPick clears the startup pins when the user leaves the chdir picker
// without picking a member: a pick replaces the Context, and with it startupPins,
// before the picker closes. It runs before navigation decides how the next view
// continues, because the clear can reset that view.
func (a *App) endStartupPick() tea.Cmd {
	if a.startupPins == nil || a.nav.Active() == nil || a.nav.Active().ID() != "chdir" {
		return nil
	}
	return a.clearPins()
}

// clearPins removes every pin and ends the scope of a plan whose pins the App
// pruned.
func (a *App) clearPins() tea.Cmd {
	current := a.holder.current
	if current == nil {
		return nil
	}
	if !current.Pins.HasAny() && (!a.review.Targeted() || a.busyPlugin() != nil) {
		// Nothing to clear, or only a pruned scope the user cannot see, which is no
		// reason to report a refusal while a plugin is busy. Skip the Context
		// replacement so we don't fire a redundant ContextChangedEvent — that would
		// needlessly reset plugins, and if a handler re-emits clear it could loop.
		// This guard is what makes the return-to-home / apply-terminal pin clears
		// (#38) safe to fire unconditionally.
		return nil
	}
	if !a.requireIdle("pin") {
		return nil
	}
	return a.bus.Dispatch(a.replaceContext(current.WithPins(nil), sdk.ContextPinsChanged)())
}

// clearPinsLeftAtHome clears the pins that going home had to leave because terraform
// ran, once it has ended. A request cancelled earlier can end while another
// plan still runs, whose own end then clears them.
func (a *App) clearPinsLeftAtHome() tea.Cmd {
	if a.nav.Active() != nil || a.busyPlugin() != nil {
		return nil
	}
	return a.clearPins()
}

// rebuildContext constructs a fresh, immutable Context snapshot from the
// app's config + the supplied chdir/workspace. It populates ALL six
// terraform-affecting exec fields (var-files, vars, parallelism, lock,
// lock-timeout, extra-args) from config.Resolve — NOT just var-files/vars.
// Pins are intentionally NOT carried over: a chdir or workspace switch ends
// the current plan/re-plan cycle, so the new snapshot starts with no targeting
// selection (Pins defaults to nil). The caller adds startupPins for the startup
// member pick.
func (a *App) rebuildContext(chdir sdk.Chdir, absChdir string, workspace sdk.Workspace) *sdk.Context {
	scopedSvc := a.svc
	if absChdir != "" {
		scopedSvc = a.svc.WithDir(absChdir)
	}
	next := &sdk.Context{
		Chdir:      chdir,
		WorkingDir: absChdir,
		Workspace:  workspace,
		Service:    scopedSvc,
		ExtraArgs:  a.cfg.ExtraArgs,
	}
	next = a.withResolvedConfig(next)
	logging.Logger().Debug("context.rebuilt",
		"chdir", chdir,
		"var_files", len(next.VarFiles),
		"parallelism", next.Parallelism,
	)
	return next
}

// withResolvedConfig fills next's terraform-affecting exec settings (var-files,
// vars, parallelism, lock, lock-timeout) from tfui.hcl for next's workspace.
func (a *App) withResolvedConfig(next *sdk.Context) *sdk.Context {
	if a.rootCfg == nil {
		return next
	}
	resolved := config.Resolve(a.rootCfg, a.holder.member, next.Workspace.String())
	next.VarFiles = resolved.VarFiles()
	next.Vars = resolved.Vars()
	next.Parallelism = resolved.Parallelism()
	next.Lock = sdk.LockModeFromPtr(resolved.Lock())
	next.LockTimeout = sdk.LockTimeout(resolved.LockTimeout())
	return next
}

// startupContext is the Context the session starts in: the startup chdir in
// workspace, with that workspace's tfui.hcl settings.
// Session supplies the service in the startup directory; re-scoping it here
// would discard the pre-seeded cache.
func (a *App) startupContext(workspace sdk.Workspace) *sdk.Context {
	dir := startupDir(a.cfg)
	return a.withResolvedConfig(&sdk.Context{
		Chdir:      a.startupChdir(),
		WorkingDir: dir,
		Workspace:  workspace,
		Service:    a.svc,
		ExtraArgs:  a.cfg.ExtraArgs,
		Pins:       a.startupPins.Clone(),
	})
}

// startupPinsFrom pins each -target address once, in the order given.
func startupPinsFrom(targets []string) sdk.Pins {
	if len(targets) == 0 {
		return nil
	}
	return sdk.Pins(nil).Toggle(targets...)
}

// startupDir is the directory the session starts in: the --chdir member, else
// the working directory.
func startupDir(cfg config.Config) string {
	if cfg.Chdir != "" {
		return filepath.Join(cfg.Dir, cfg.Chdir)
	}
	return cfg.WorkingDir()
}

// startupChdir is the member the session starts in: --chdir, else --basedir.
func (a *App) startupChdir() sdk.Chdir {
	if a.cfg.Chdir != "" {
		return sdk.Chdir(a.cfg.Chdir)
	}
	return sdk.Chdir(a.cfg.BaseDir)
}

// cancelPlugin cancels p's operation and p's pending risk assessment or plan
// request, whose host-run plan would otherwise keep Terraform and its state
// lock busy.
func (a App) cancelPlugin(p sdk.Plugin) {
	if c, ok := p.(sdk.Cancellable); ok {
		c.Cancel()
	}
	a.risk.Cancel(p.ID())
}

// pruneStalePins unpins the addresses summary no longer changes, so the pins
// stay within the plan the user reviews. While a plugin is busy it leaves them
// without an error, since the user asked for nothing; the next plan prunes them.
func (a *App) pruneStalePins(summary *sdk.PlanSummary) tea.Cmd {
	current := a.holder.current
	if !current.Pins.HasAny() {
		return nil
	}
	changed := make([]string, len(summary.Changes))
	for i, c := range summary.Changes {
		changed[i] = c.Resource.Address
	}
	_, stale := current.Pins.Resolve(changed)
	if len(stale) == 0 || a.busyPlugin() != nil {
		return nil
	}
	logging.Logger().Debug("plan.pin.prune", "stale", len(stale), "remaining", current.Pins.Count()-len(stale))
	unpin := a.replaceContext(current.WithPins(current.Pins.Without(stale)), sdk.ContextPinsPruned)
	return a.bus.Dispatch(unpin())
}

// viewAwaitingPlan returns the active plugin while it loads a result that a
// completed plan replaces, or nil. Plan publishes completions and takes none, so
// it is never returned.
func (a *App) viewAwaitingPlan() sdk.Plugin {
	active := a.nav.Active()
	_, takesPlan := active.(sdk.PlanCompletedHandler)
	view, ok := active.(sdk.Statusable)
	if !takesPlan || !ok || view.Status() != sdk.StatusLoading {
		return nil
	}
	return active
}

// replaceContext atomically swaps the active Context and returns a Cmd that
// dispatches a single ContextChangedEvent carrying both snapshots and the
// reason for the change. Callers must build `next` via rebuildContext (or
// WithPins on an existing Context) — never mutate `current` in place — and pass
// the reason so plugins react to intent, not to an inferred diff (#37).
//
// Every replacement is logged so every transition is observable in the debug
// log: prev/next chdir and target counts, and whether the workspace changed. The
// user may have typed the workspace's name, so it stays out of the log.
func (a *App) replaceContext(next *sdk.Context, reason sdk.ContextChangeReason) tea.Cmd {
	prev := a.holder.current
	a.holder.current = next
	a.startupPins = nil
	// Before any plugin reacts: taint and untaint drop the addresses their
	// question is worded from.
	a.fitInput()
	a.review.ContextReplaced(reason)
	if reason == sdk.ContextSwitched {
		// What was asked before names resources of the old directory or workspace.
		a.input.close()
		a.nav.ContextSwitched()
	}
	logging.Logger().Debug("context.replaced",
		"prev_chdir", contextChdir(prev),
		"next_chdir", contextChdir(next),
		"workspace_changed", contextWorkspace(prev) != contextWorkspace(next),
		"prev_targets", contextTargetCount(prev),
		"next_targets", contextTargetCount(next),
		"reason", reason,
	)
	return func() tea.Msg {
		return sdk.ContextChangedEvent{Prev: prev, Next: next, Reason: reason}
	}
}

func contextChdir(c *sdk.Context) string {
	if c == nil {
		return ""
	}
	return c.WorkingDir
}

func contextWorkspace(c *sdk.Context) string {
	if c == nil {
		return ""
	}
	return c.Workspace.String()
}

func contextTargetCount(c *sdk.Context) int {
	if c == nil {
		return 0
	}
	return c.Pins.Count()
}

func (a App) activate(p sdk.Plugin) tea.Cmd {
	// Plugins migrated to the typed-Input port (version/validate/output) use
	// this dispatch with a default Input. The cmd side passes real
	// flag-derived Input via StandaloneConfig.Activate. taint/untaint/import
	// use their own RequestMsg handlers (specific dispatch) and never hit
	// this path.
	switch tp := p.(type) {
	case *tfuiversion.Plugin:
		return tp.Activate(tfuiversion.Input{})
	case *tfuivalidate.Plugin:
		return tp.Activate(tfuivalidate.Input{})
	case *tfuioutput.Plugin:
		return tp.Activate(tfuioutput.Input{})
	case *tfuiplan.Plugin:
		return tp.Activate(tfuiplan.Input{})
	case *tfuiforceunlock.Plugin:
		return tp.Activate(tfuiforceunlock.Input{})
	case *tfuiinit.Plugin:
		return tp.Activate(tfuiinit.Input{})
	case *tfuistate.Plugin:
		return tp.Activate(tfuistate.Input{})
	case *tfuirisk.Plugin:
		return tp.Activate(tfuirisk.Input{})
	}
	if activatable, ok := p.(sdk.Activatable); ok {
		return activatable.Activate()
	}
	return nil
}

type builtinCommand struct {
	name string
	fn   func(*App) tea.Cmd
}

var builtinCommands = []builtinCommand{
	{"q", (*App).cmdQuit},
	{"q!", (*App).cmdForceQuit},
}

// requireIdle is the universal busy-guard chokepoint. Every action that
// would mutate terraform inputs, replace the active Context, or start a
// new terraform call routes through this. While ANY registered plugin is
// Busy — holding a terraform operation (DirLock per ADR-0016) — the action is
// rejected and `commandError` is set to a uniform message instructing the user
// to escape via `:q!`. A pending policy-only assessment holds no lock, so the
// action proceeds and cancelPlugin or the Context change cancels it. UI-only
// actions (scrolling, filtering, esc) bypass this on purpose — see
// `docs/development/architecture.md` § Navigation.
//
// reason is a short label used in the rejection message ("plan", "chdir",
// "quit", …) so the user knows which action was refused.
func (a *App) requireIdle(reason string) bool {
	p := a.busyPlugin()
	if p == nil {
		return true
	}
	a.commandError = fmt.Sprintf("%s is running — press :q! to force-quit (blocked: %s)", p.ID(), reason)
	logging.Logger().Debug("busy.guard.reject", "reason", reason, "busy_plugin", p.ID())
	return false
}

// busyPlugin returns a plugin that holds the directory, or nil.
func (a *App) busyPlugin() sdk.Plugin {
	for _, p := range a.registry.All() {
		if isBusy(p) {
			return p
		}
	}
	return nil
}

func (a *App) cmdQuit() tea.Cmd {
	if !a.requireIdle("quit") {
		return nil
	}
	return tea.Quit
}

func (a *App) cmdForceQuit() tea.Cmd {
	for _, p := range a.registry.All() {
		a.cancelPlugin(p)
	}
	return tea.Quit
}

func (a *App) executeCommand(input string) tea.Cmd {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}

	lower := strings.ToLower(input)
	for _, cmd := range builtinCommands {
		if cmd.name == lower {
			return cmd.fn(a)
		}
	}

	for _, p := range a.registry.All() {
		if strings.ToLower(p.ID()) == lower || strings.HasPrefix(strings.ToLower(p.Name()), lower) {
			return a.navigateTo(p)
		}
	}
	return nil
}

func (a App) bestCommandMatch(input string) string {
	if input == "" {
		return ""
	}
	lower := strings.ToLower(input)
	var match string
	count := 0
	for _, cmd := range builtinCommands {
		if strings.HasPrefix(cmd.name, lower) {
			match = cmd.name
			count++
		}
	}
	for _, p := range a.registry.All() {
		id := strings.ToLower(p.ID())
		name := strings.ToLower(p.Name())
		if strings.HasPrefix(id, lower) || strings.HasPrefix(name, lower) {
			match = p.ID()
			count++
		}
	}
	if count == 1 {
		return match
	}
	return ""
}

func (a App) commandMatches() []string {
	if a.commandInput == "" {
		var all []string
		for _, cmd := range builtinCommands {
			all = append(all, cmd.name)
		}
		for _, p := range a.registry.All() {
			all = append(all, p.ID())
		}
		return all
	}
	lower := strings.ToLower(a.commandInput)
	var matches []string
	for _, cmd := range builtinCommands {
		if strings.HasPrefix(cmd.name, lower) {
			matches = append(matches, cmd.name)
		}
	}
	for _, p := range a.registry.All() {
		id := strings.ToLower(p.ID())
		name := strings.ToLower(p.Name())
		if strings.HasPrefix(id, lower) || strings.HasPrefix(name, lower) {
			matches = append(matches, p.ID())
		}
	}
	return matches
}

// fitInput words an open question for the current screen and Context, or closes it
// unanswered when it cannot stand.
func (a *App) fitInput() {
	closed := a.input.reword()
	if closed == "" {
		return
	}
	a.input.close()
	a.commandError = "Question closed, nothing changed: " + closed
}

// fallbackWidth and fallbackHeight stand in for a terminal that reports no
// usable window size. A PTY allocated without a winsize — `script`, some CI
// harnesses — sends 0x0, and rendering into that produces nothing at all; the
// plan is already computed by then, so a conventional 80x24 shows it rather than
// stranding the user on "Loading...".
const (
	fallbackWidth  = 80
	fallbackHeight = 24
)

// usableDimension replaces a non-positive terminal dimension with a fallback.
func usableDimension(reported, fallback int) int {
	if reported <= 0 {
		return fallback
	}
	return reported
}

// openTaint pushes the taint or untaint plugin and activates it with input.
func (a *App) openTaint(id string, input tfuitaint.Input) tea.Cmd {
	p, ok := a.registry.ByID(id)
	if !ok {
		return nil
	}
	logging.Logger().Debug("taint.open", "id", id, "targets", len(input.Addrs))
	a.nav.Step(p)
	return p.(*tfuitaint.Plugin).Activate(input)
}

func isBusy(p sdk.Plugin) bool {
	b, ok := p.(sdk.Busy)
	return ok && b.Busy()
}
