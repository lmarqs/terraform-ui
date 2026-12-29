package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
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
	current  *sdk.Context
	settings *config.Settings // what the next Context is built from
	reading  *workspaceRead   // not nil until terraform names the workspace of the next Context
	failure  error            // why the session cannot start in its member
	unseen   map[string]bool  // the views whose run ended while another view was on the screen
}

// workspaceRead asks terraform for the workspace selected in place, whose settings the
// next Context needs. Until it ends, no key acts and no other terraform work starts.
type workspaceRead struct {
	place    config.Place
	settings *config.Settings
	request  *sdk.ContextSwitchRequestMsg // the pick that waits; nil at startup
}

// startup is where the session starts.
type startup struct {
	place config.Place
	svc   sdk.Service // runs in place
	// chosen says that no member is left to pick.
	chosen bool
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
	load        SettingsLoader
	configErr   error
	quitting    bool // nothing acts any more: the program ends once it takes the QuitMsg
	standalone  *StandaloneConfig
	start       startup
	width       int
	height      int

	// startupPins are the root -target pins, and startupArgs the arguments after --,
	// that the pending startup member pick carries into its Context, nil once no such
	// pick is pending.
	startupPins sdk.Pins
	startupArgs []string

	header        components.Header
	contentBorder components.ContentBorder
	commandBar    components.CommandBar
	statusBar     components.StatusBar
	homeView      views.HomeView

	nav             *navigation.Navigation
	activeChdir     sdk.Chdir     // tracks last known active chdir for header updates
	activeWorkspace sdk.Workspace // tracks current workspace for config re-resolution
	lockInfo        *sdk.StateLock
	staleState      bool
	commandMode     bool
	commandInput    string
	commandError    string

	input   inputPrompt
	lastKey keyTrace
}

// keyTrace is what ReplayKey cannot see after a key.
type keyTrace struct {
	refused     bool       // the App refused what the key asked for
	commandLine bool       // the command line took the key
	running     sdk.Plugin // the busy view that the key went to, or nil
	overLog     bool       // the log of its run was on top
}

// SettingsLoader reads and checks the tfui.hcl files that apply to dir, as config.Load does.
type SettingsLoader func(dir string) (*config.Settings, error)

// NewApp returns an App that takes the settings of each Context from load, or has none
// when load is nil.
func NewApp(cfg config.Config, svc sdk.Service, registry *plugin.Registry, load SettingsLoader, standalone ...*StandaloneConfig) App {
	named, _ := cfg.Start()
	indexed := cfg.Dir
	if cfg.Chdir == "" { // -chdir keeps the other members in the index
		indexed = named.Dir
	}
	sourceIndex, _ := terraform.NewSourceIndex(indexed)
	header := components.NewHeader(cfg.Dir, sdk.WorkspaceDefault.String()).WithChdir(named.Name)

	bus := sdk.NewEventBus(registry.All())

	var sc *StandaloneConfig
	var verb string
	if len(standalone) > 0 && standalone[0] != nil {
		sc = standalone[0]
		verb = sc.PluginID
	}

	start := newStartup(cfg, svc, registry, sc != nil)
	if load == nil {
		load = func(string) (*config.Settings, error) { return &config.Settings{}, nil }
	}
	settings, configErr := load(start.place.Dir)

	review := planreview.New()
	app := App{
		cfg:           cfg,
		svc:           svc,
		registry:      registry,
		holder:        &contextHolder{settings: settings, unseen: map[string]bool{}},
		review:        review,
		risk:          riskassess.New(cfg, review),
		bus:           bus,
		sourceIndex:   sourceIndex,
		load:          load,
		configErr:     configErr,
		standalone:    sc,
		start:         start,
		startupPins:   startupPinsFrom(cfg.Pins),
		startupArgs:   cfg.ExtraArgs,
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

// Shutdown releases what the plugins and the App's own plans leave on disk.
func (a App) Shutdown() {
	a.registry.Shutdown()
	a.risk.Shutdown()
}

// newStartup chooses where the session starts, before terraform is asked anything:
// the directory the user named, else the project's only member, else the project, where a
// member picker can still follow. A verb and data from a file take no lone member.
func newStartup(cfg config.Config, svc sdk.Service, registry *plugin.Registry, verb bool) startup {
	place, named := cfg.Start()
	if named || verb || cfg.PreloadedData {
		return startup{place: place, svc: svc, chosen: named || cfg.PreloadedData}
	}
	picker, _ := registry.ByID("chdir")
	if lone, ok := picker.(interface{ LoneMember() (string, bool) }); ok {
		if member, ok := lone.LoneMember(); ok {
			place = cfg.Member(member)
			return startup{place: place, svc: svc.WithDir(place.Dir), chosen: true}
		}
	}
	return startup{place: place, svc: svc}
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
	cmds := []tea.Cmd{a.readWorkspace(a.start.svc, &workspaceRead{place: a.start.place, settings: a.holder.settings})}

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
		PlanCurrent: a.review.Current,
		ReloadSettings: func() error {
			settings, err := a.load(holder.current.WorkingDir)
			if err == nil {
				holder.settings = settings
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

// UserRequest returns the request that msg carries for the view that made it, or msg
// itself if it is none. A program's message filter sees the message that carries it.
func UserRequest(msg tea.Msg) tea.Msg { return navigation.UserRequest(msg) }

// --- Async commands ---

// readWorkspace starts read, which replaces a pending one. svc runs in read.place.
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
	if a.quitting {
		return a, nil
	}
	before := a.nav.Active()
	wasBusy, hadPushes := isBusy(before), framePushes(before)
	busy := slices.DeleteFunc(slices.Clone(a.registry.All()), func(p sdk.Plugin) bool { return !isBusy(p) })
	unseen := a.holder.unseen // a switch of the Context replaces it
	model, cmd := a.update(msg)
	app := model.(App)
	active := app.nav.Active()
	for _, p := range busy {
		if !isBusy(p) {
			unseen[p.ID()] = true
		}
	}
	if active != nil {
		delete(a.holder.unseen, active.ID())
	}
	if left, ok := before.(sdk.Leaver); ok && before != active {
		left.Leave()
	}
	if !wasBusy && isBusy(active) || framePushes(active) != hadPushes {
		app.nav.Supersede()
	}
	if app.input.isOpen() {
		app.commandError = "" // it would hide the prompt, which takes the next key
	}
	return app, app.nav.Tie(cmd)
}

func framePushes(p sdk.Plugin) uint64 {
	if s, ok := p.(sdk.Stackable); ok {
		return s.Stack().Pushes()
	}
	return 0
}

func topFrame(p sdk.Plugin) sdk.Frame {
	if s, ok := p.(sdk.Stackable); ok {
		return s.Stack().Peek()
	}
	return nil
}

func (a App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	msg, ok := a.nav.Accept(msg)
	if !ok {
		return a, nil
	}
	switch msg := msg.(type) {
	case workspaceLoadedMsg:
		return a, a.workspaceLoaded(msg)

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
		// replacement) and dispatches ContextChangedEvent on the
		// bus for plugins to react to.
		//
		// Busy-guard: switching chdir/workspace while a plugin holds DirLock
		// would either deadlock (ExecService rejects) or strand the running command pointing at the
		// old context. Reject upfront with a uniform message. A workspace that
		// terraform already selected is the exception: refusing it would leave the
		// App on the old one.
		a.holder.reading = nil // an earlier pick ends here, even if this one is refused
		if !msg.Selected && !a.requireIdle("context-switch") {
			return a, nil
		}
		if msg.Selected {
			// The settings were loaded for the directory of the current Context.
			current := a.holder.current
			return a, a.switchContext(msg, config.Place{Name: current.Chdir.String(), Dir: current.WorkingDir})
		}
		place := a.cfg.Member(msg.Chdir.String())
		settings, err := a.load(place.Dir)
		if err != nil {
			return a, a.refuseSwitch(msg, err)
		}
		if msg.Workspace == "" {
			return a, a.readWorkspace(a.svc.WithDir(place.Dir), &workspaceRead{place: place, settings: settings, request: &msg})
		}
		a.holder.settings = settings
		return a, a.switchContext(msg, place)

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
		return a, a.bus.Dispatch(msg.Event)

	case riskassess.PlanResult:
		if msg.Stale() {
			return a, nil
		}
		return a, a.bus.Dispatch(msg.Event)

	case sdk.PlanInvalidatedEvent:
		invalidated := a.invalidatePlan()
		// The open view may have been opened before this event and reset by it.
		view := a.nav.Active()
		_, takesPlan := view.(sdk.PlanCompletedHandler)
		if status, ok := view.(sdk.Statusable); takesPlan && ok && status.Status() == sdk.StatusIdle {
			return a, tea.Batch(invalidated, a.activate(view))
		}
		return a, invalidated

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
		return a, a.follow(a.nav.Deactivate())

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
		cmd := a.openTaint("taint", tfuitaint.Input{Addrs: msg.Addresses, Batch: msg.Batch, OfferPlan: a.standalone == nil})
		return a, cmd

	case sdk.UntaintRequestMsg:
		cmd := a.openTaint("untaint", tfuitaint.Input{Addrs: msg.Addresses, Batch: msg.Batch, OfferPlan: a.standalone == nil})
		return a, cmd

	case sdk.ActionRefusedMsg:
		a.commandError = msg.Reason
		return a, nil

	case sdk.ImportRequestMsg:
		if p, ok := a.registry.ByID("import"); ok && a.requireIdle("import") {
			a.nav.Step(p)
			return a, p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: msg.Address, FromPins: msg.FromPins, OfferPlan: a.standalone == nil})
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
				Plan:        msg.Plan,
				Risk:        msg.Risk,
				Targeted:    msg.Targeted,
			})
		}
		return a, nil

	case tea.KeyMsg:
		a.lastKey = a.traceKey()
		if !a.AcceptsKey(msg) {
			return a, nil
		}
		if a.holder.reading != nil {
			cmd := a.quit()
			return a, cmd
		}
		return a.handleKey(msg)

	case tea.WindowSizeMsg:
		a.width = usableDimension(msg.Width, fallbackWidth)
		a.height = usableDimension(msg.Height, fallbackHeight)
		a.fitInput()
		return a, nil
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
	return a, tea.Batch(cmds...)
}

// UnknownWorkspaceError says that the settings to use in dir are unknown, because cause
// kept terraform from naming the selected workspace.
func UnknownWorkspaceError(dir string, cause error) error {
	return fmt.Errorf("terraform does not say which workspace is selected in %s: %w", dir, cause)
}

// workspaceLoaded makes the Context that waited for the workspace.
func (a *App) workspaceLoaded(msg workspaceLoadedMsg) tea.Cmd {
	read := msg.read
	if read != a.holder.reading {
		return nil // a later request ended it
	}
	a.holder.reading = nil
	var err error
	if msg.err != nil {
		err = UnknownWorkspaceError(read.place.Dir, msg.err)
	}
	switch {
	case read.request == nil:
		return a.startSession(msg.workspace, err)
	case err != nil:
		return a.refuseSwitch(*read.request, err)
	}
	a.holder.settings = read.settings
	request := *read.request
	request.Workspace = msg.workspace
	return a.switchContext(request, read.place)
}

// startSession makes the startup Context, then starts the verb or opens the member picker.
func (a *App) startSession(workspace sdk.Workspace, unknown error) tea.Cmd {
	if unknown != nil {
		// The session goes on only to read a given plan or state, as on the default
		// workspace. The service refuses whatever would run terraform.
		refuser, ok := a.start.svc.(interface{ RefuseTerraform(error) })
		if !ok || !a.cfg.PreloadedData {
			a.holder.failure = unknown
			return a.quit()
		}
		refuser.RefuseTerraform(unknown)
	}
	a.activeChdir = sdk.Chdir(a.start.place.Name)
	a.activeWorkspace = workspace
	a.header = a.header.WithChdir(a.start.place.Name).WithWorkspace(workspace.String())
	pins := a.startupPins
	switched := a.bus.Dispatch(a.replaceContext(a.startupContext(workspace), sdk.ContextSwitched)())
	return tea.Batch(switched, a.startWork(pins))
}

func (a *App) startWork(pins sdk.Pins) tea.Cmd {
	if a.standalone == nil {
		picker, ok := a.registry.ByID("chdir")
		if !ok || a.start.chosen {
			return nil
		}
		a.startupPins, a.startupArgs = pins, a.cfg.ExtraArgs
		return a.navigateTo(picker)
	}
	p, ok := a.registry.ByID(a.standalone.entryID())
	if !ok {
		return nil
	}
	a.nav.Start(p)
	if a.standalone.Activate != nil {
		return a.standalone.Activate(p)
	}
	if activatable, ok := p.(sdk.Activatable); ok {
		return activatable.Activate()
	}
	return nil
}

// refuseSwitch reports err and leaves the session on its Context.
func (a *App) refuseSwitch(msg sdk.ContextSwitchRequestMsg, err error) tea.Cmd {
	a.commandError = err.Error()
	return a.follow(a.nav.PickerRefused(msg.Closes))
}

// switchContext replaces the Context with one in place, on the workspace that msg names and
// the settings in the holder.
func (a *App) switchContext(msg sdk.ContextSwitchRequestMsg, place config.Place) tea.Cmd {
	a.activeChdir = sdk.Chdir(place.Name)
	a.activeWorkspace = msg.Workspace
	a.lockInfo = nil
	a.staleState = false
	a.header = a.header.WithChdir(place.Name).WithWorkspace(msg.Workspace.String()).WithLockInfo(nil).WithStale(false)
	next := a.rebuildContext(place, msg.Workspace).WithPins(a.startupPins)
	switched := a.bus.Dispatch(a.replaceContext(next, sdk.ContextSwitched)())
	return tea.Batch(switched, a.follow(a.nav.PickerDone(msg.Closes)))
}

func (a *App) invalidatePlan() tea.Cmd {
	a.review.Invalidate()
	a.staleState = true
	a.header = a.header.WithStale(true)
	return a.bus.Dispatch(sdk.PlanInvalidatedEvent{})
}

// AcceptsKey reports whether Update acts on msg. It drops every key after a quit, all but
// ctrl+c until terraform names the workspace, and a yes to a question that the terminal
// does not show. A recording leaves out what it drops.
func (a App) AcceptsKey(msg tea.KeyMsg) bool {
	saysYes := msg.String() == "y" || msg.String() == "Y"
	switch {
	case a.quitting, saysYes && a.asksUnseen():
		return false
	}
	return a.holder.reading == nil || msg.Type == tea.KeyCtrlC
}

// ReplayKey returns the key that does in a replay what pressed, the last key, just did, or
// false if none does. A replay ends each command before the next key: nothing is busy, so
// nothing is refused, and the log of a running command is gone.
func (a App) ReplayKey(pressed tea.KeyMsg) (tea.KeyMsg, bool) {
	if frames.IsTextInput(pressed) {
		pressed.Runes = a.takenText(pressed.Runes)
		return pressed, len(pressed.Runes) > 0
	}
	last := a.lastKey
	switch {
	case a.quitting:
		return pressed, true
	case last.refused && last.commandLine:
		return tea.KeyMsg{Type: tea.KeyEsc}, true // the refusal closed the command line
	case last.refused:
		return pressed, false
	}
	onlyLog := last.running == a.nav.Active() && !a.commandMode && (last.overLog || showsLog(last.running))
	return pressed, !onlyLog
}

// takenText returns the part of pasted that the open text prompt or filter took. Nothing
// else takes a paste, and as single keys it would act on the view.
func (a App) takenText(pasted []rune) []rune {
	accepts := func(rune) bool { return false }
	if a.input.isOpen() {
		accepts = a.input.accepts
	} else if filter, ok := topFrame(a.nav.Active()).(*frames.FilterFrame); ok {
		accepts = filter.Accepts
	}
	var taken []rune
	for _, r := range pasted {
		if accepts(r) {
			taken = append(taken, r)
		}
	}
	return taken
}

func (a App) traceKey() keyTrace {
	trace := keyTrace{commandLine: a.commandMode}
	active := a.nav.Active()
	// Not isBusy: once terraform has ended, a key can leave the log.
	if b, ok := active.(sdk.Busy); ok && b.Busy() && !a.takesText() {
		trace.running, trace.overLog = active, showsLog(active)
	}
	return trace
}

// escIgnored reports whether Esc would quit a standalone run while terraform changes
// something. As q does, it then stays.
func (a App) escIgnored() bool {
	active := a.nav.Active()
	if a.standalone == nil || active == nil || a.viewAsks() || a.busyPlugin() == nil {
		return false
	}
	s, ok := active.(sdk.Stackable)
	quits := active.ID() == a.standalone.PluginID || len(a.nav.Below()) == 0
	return quits && (!ok || s.Stack().Depth() <= 1)
}

func showsLog(p sdk.Plugin) bool {
	_, ok := topFrame(p).(frames.Quitter)
	return ok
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

	quits := msg.String() == "ctrl+c"
	if log, ok := topFrame(active).(frames.Quitter); ok && !a.takesText() {
		quits = log.Quits(msg)
	}
	if quits {
		cmd := a.quit()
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

	if msg.String() == "esc" && a.escIgnored() {
		a.lastKey.refused = true
		return a, nil
	}

	global := msg.String()
	if a.capturesKeys() && global != "ctrl+s" {
		global = ""
	}
	switch global {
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
			cmd := stackable.Stack().Update(msg)
			if !stackable.Stack().IsEmpty() {
				return a, cmd
			}
			return a, tea.Batch(cmd, a.follow(a.nav.LastFrameClosed()))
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
	return a.input.isOpen() || a.commandMode || a.capturesKeys()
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
	if b, ok := p.(sdk.Busy); ok && b.Busy() {
		// Opening p closes the views above it, which would cancel another run.
		if !a.requireIdleBut(p, "navigate:"+p.ID()) {
			return nil
		}
		return a.returnToRun(p)
	}
	// Busy-guard: a plugin switch may run terraform on Activate (plan, state,
	// apply via the menu, etc). While ANY plugin is Busy() the dir lock is
	// held; a fresh terraform call from a newly-activated plugin would
	// deadlock at ExecService. Reject the switch instead.
	if !a.requireIdle("navigate:" + p.ID()) {
		return nil
	}
	return a.follow(a.nav.Open(p))
}

// returnToRun shows the work p has running. It never activates p, which could start
// terraform again.
func (a *App) returnToRun(p sdk.Plugin) tea.Cmd {
	if p != a.nav.Active() { // opening the active view would cancel its work
		a.nav.Open(p)
	}
	if s, ok := p.(runShower); ok {
		s.ShowRun()
	}
	return a.follow(navigation.Change{View: p, Entry: navigation.Tick})
}

// follow does what a change of view leaves to the App.
func (a *App) follow(c navigation.Change) tea.Cmd {
	if !a.inMemberPicker() {
		a.startupPins, a.startupArgs = nil, nil
	}
	if c.Quits {
		return a.quit()
	}
	switch {
	case c.Entry == navigation.Stay:
		return nil
	case c.Entry == navigation.Tick || hasStatus(c.View, sdk.StatusLoading):
		return restartClock
	case a.holder.unseen[c.View.ID()] && !hasStatus(c.View, sdk.StatusIdle):
		return nil // the user has yet to see how its run ended
	case c.Entry == navigation.Reopen:
		return c.View.(sdk.Reopener).Reopen()
	}
	return a.activate(c.View)
}

func (a *App) inMemberPicker() bool {
	active := a.nav.Active()
	return active != nil && active.ID() == "chdir"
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
		return nil
	}
	if !a.requireIdle("pin") {
		return nil
	}
	return a.bus.Dispatch(a.replaceContext(current.WithPins(nil), sdk.ContextPinsChanged)())
}

// rebuildContext constructs a fresh, immutable Context snapshot from the
// app's config + the supplied place/workspace. It populates ALL five
// terraform-affecting exec fields (var-files, vars, parallelism, lock,
// lock-timeout) from config.Resolve — NOT just var-files/vars.
// The command line's flags and the arguments after -- end here: they belong to
// the Context the session started in. Only the startup member pick keeps the
// arguments.
// Pins are intentionally NOT carried over: a chdir or workspace switch ends
// the current plan/re-plan cycle, so the new snapshot starts with no targeting
// selection (Pins defaults to nil). The caller adds startupPins for the startup
// member pick.
func (a *App) rebuildContext(place config.Place, workspace sdk.Workspace) *sdk.Context {
	next := a.withResolvedConfig(&sdk.Context{
		Chdir:      sdk.Chdir(place.Name),
		WorkingDir: place.Dir,
		Workspace:  workspace,
		Service:    a.svc.WithDir(place.Dir),
		ExtraArgs:  a.startupArgs,
	}, nil)
	logging.Logger().Debug("context.rebuilt",
		"chdir", place.Name,
		"var_files", len(next.VarFiles),
	)
	return next
}

// withResolvedConfig returns next with the tfui.hcl settings of its workspace, and
// typed after them.
func (a *App) withResolvedConfig(next *sdk.Context, typed sdk.TypedFlags) *sdk.Context {
	resolved := a.holder.settings.Resolve(next.Workspace.String())
	return next.WithSettings(resolved.TerraformSettings(typed))
}

// startupContext is the Context the session starts in, in workspace, with that
// workspace's tfui.hcl settings and the command line's flags after them. Its
// service keeps the pre-seeded cache.
func (a *App) startupContext(workspace sdk.Workspace) *sdk.Context {
	return a.withResolvedConfig(&sdk.Context{
		Chdir:      sdk.Chdir(a.start.place.Name),
		WorkingDir: a.start.place.Dir,
		Workspace:  workspace,
		Service:    a.start.svc,
		ExtraArgs:  a.cfg.ExtraArgs,
		Pins:       a.startupPins.Clone(),
	}, a.cfg.CommandFlags)
}

// startupPinsFrom pins each -target address once, in the order given.
func startupPinsFrom(targets []string) sdk.Pins {
	if len(targets) == 0 {
		return nil
	}
	return sdk.Pins(nil).Toggle(targets...)
}

// cancelPlugin cancels p's operation.
func (a App) cancelPlugin(p sdk.Plugin) {
	if c, ok := p.(sdk.Cancellable); ok {
		c.Cancel()
	}
}

// pruneStalePins unpins the addresses summary no longer changes, so the pins
// stay within the plan the user reviews. While a plugin is busy it leaves them
// without an error, since the user asked for nothing; the next plan prunes them.
// A failed plan prunes none: it may only have left an address out.
func (a *App) pruneStalePins(summary *sdk.PlanSummary) tea.Cmd {
	current := a.holder.current
	if !current.Pins.HasAny() || summary.Errored {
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
	a.startupPins, a.startupArgs = nil, nil
	a.fitInput()
	a.review.ContextReplaced(reason)
	if reason == sdk.ContextSwitched {
		// What was asked before names resources of the old directory or workspace.
		a.input.close()
		a.holder.unseen = map[string]bool{}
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

// requireIdle refuses an action, which reason names, while a plugin's terraform holds the
// directory, or while the plan invalidation of an ended change is still queued:
// Plan would open on the old plan.
func (a *App) requireIdle(reason string) bool { return a.requireIdleBut(nil, reason) }

// requireIdleBut is requireIdle for an action that the work of own does not hinder.
func (a *App) requireIdleBut(own sdk.Plugin, reason string) bool {
	p := a.busyPluginBut(own)
	if p == nil {
		return true
	}
	wayOut := ":q! to force-quit"
	if a.standalone != nil {
		wayOut = "ctrl+c to stop it"
	}
	a.lastKey.refused = true
	a.commandError = fmt.Sprintf("%s is running — press %s (blocked: %s)", p.ID(), wayOut, reason)
	logging.Logger().Debug("busy.guard.reject", "reason", reason, "busy_plugin", p.ID())
	return false
}

// busyPlugin returns a plugin that requireIdle waits for, or nil.
func (a *App) busyPlugin() sdk.Plugin { return a.busyPluginBut(nil) }

func (a *App) busyPluginBut(own sdk.Plugin) sdk.Plugin {
	for _, p := range a.registry.All() {
		if p != own && isBusy(p) {
			return p
		}
	}
	return nil
}

func (a *App) cmdQuit() tea.Cmd {
	if !a.requireIdle("quit") {
		return nil
	}
	return a.quit()
}

func (a *App) cmdForceQuit() tea.Cmd {
	for _, p := range a.registry.All() {
		a.cancelPlugin(p)
	}
	return a.quit()
}

// quit ends the session. Messages can still arrive before the program takes the QuitMsg,
// and none of them may act.
func (a *App) quit() tea.Cmd {
	a.quitting = true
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

// fitInput closes an open question unanswered when it cannot stand.
func (a *App) fitInput() {
	closed := a.input.closed()
	if closed == "" && !a.questionFits() {
		closed = "the terminal is too small for it"
	}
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
	if !ok || !a.requireIdle(id) {
		return nil
	}
	logging.Logger().Debug("taint.open", "id", id, "targets", len(input.Addrs))
	a.nav.Step(p)
	return p.(*tfuitaint.Plugin).Activate(input)
}

// invalidating is a plugin that waits for the PlanInvalidatedEvent of its own change.
type invalidating interface {
	Invalidating() bool
}

// runShower is a plugin whose running log can be closed while the run goes on.
type runShower interface {
	ShowRun()
}

func isBusy(p sdk.Plugin) bool {
	if i, ok := p.(invalidating); ok && i.Invalidating() {
		return true
	}
	b, ok := p.(sdk.Busy)
	return ok && b.Busy()
}

func hasStatus(p sdk.Plugin, status sdk.Status) bool {
	s, ok := p.(sdk.Statusable)
	return ok && s.Status() == status
}

// restartClock starts the clock of a view that shows its work again: the last tick went
// to another view.
func restartClock() tea.Msg { return sdkui.TimerTickMsg{} }
