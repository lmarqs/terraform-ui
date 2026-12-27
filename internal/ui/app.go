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
	childCfg    *config.ChildConfig
	standalone  *StandaloneConfig
	width       int
	height      int

	// startupPins are the root -target pins that the pending startup member pick
	// carries into its Context, nil once no such pick is pending.
	startupPins sdk.Pins

	entryWaits bool // the standalone entry command starts once no plugin is busy

	header        components.Header
	contentBorder components.ContentBorder
	commandBar    components.CommandBar
	statusBar     components.StatusBar
	homeView      views.HomeView

	activePlugin    sdk.Plugin   // nil = home screen
	turn            uint64       // counts what ends earlier requests; see origin
	scope           uint64       // counts what ends the pins; see origin
	navStack        []sdk.Plugin // LIFO stack of return destinations; empty = no history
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

	var childCfg *config.ChildConfig
	if rootCfg != nil {
		childCfg, _ = config.LoadChild(startupDir(cfg))
	}

	var sc *StandaloneConfig
	if len(standalone) > 0 && standalone[0] != nil {
		sc = standalone[0]
	}

	review := planreview.New()
	return App{
		cfg:           cfg,
		svc:           svc,
		registry:      registry,
		holder:        &contextHolder{screen: sdk.DefaultScreen},
		review:        review,
		risk:          riskassess.New(cfg, review),
		bus:           bus,
		sourceIndex:   sourceIndex,
		rootCfg:       rootCfg,
		childCfg:      childCfg,
		standalone:    sc,
		startupPins:   startupPinsFrom(cfg.Pins),
		header:        header,
		contentBorder: components.NewContentBorder(),
		commandBar:    components.NewCommandBar(),
		statusBar:     components.NewStatusBar().WithBinaryName(filepath.Base(cfg.TerraformBinary())),
		homeView:      views.NewHomeView(registry.MenuItems()),
	}
}

// ActivePlugin returns the currently active plugin (for output extraction after TUI exit).
func (a App) ActivePlugin() sdk.Plugin {
	return a.activePlugin
}

// IsStandalone reports whether the app is running in standalone mode.
func (a App) IsStandalone() bool {
	return a.standalone != nil
}

func (a App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.loadWorkspace}

	// Seed holder with a bootstrap Context so plugins that read deps.Context()
	// during Init never see a nil pointer. In the TUI the first
	// ContextChangedEvent replaces it; a standalone verb runs on the startup
	// Context rebuilt for the selected workspace once it is known. Every later
	// Context goes through replaceContext, which tells the plan review.
	a.holder.current = a.startupContext(sdk.WorkspaceDefault)

	holder := a.holder
	deps := plugin.PluginDeps{
		Logger:      logging.Logger(),
		Service:     a.holder.current.Service,
		Context:     func() *sdk.Context { return holder.current },
		Screen:      func() sdk.Screen { return holder.screen },
		PlanCurrent: a.review.Current,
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

	// Defer context picker to Update() where mutations persist
	cmds = append(cmds, func() tea.Msg { return openContextOnStartupMsg{} })

	return tea.Batch(cmds...)
}

// --- Messages ---

type workspaceLoadedMsg struct {
	workspace sdk.Workspace
}

type openContextOnStartupMsg struct{}

// --- Async commands ---

func (a App) loadWorkspace() tea.Msg {
	ws, err := a.svc.Workspace(context.Background())
	if err != nil {
		return workspaceLoadedMsg{workspace: sdk.WorkspaceDefault}
	}
	return workspaceLoadedMsg{workspace: sdk.NewWorkspace(ws)}
}

// --- Update ---

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	wasBusy := isBusy(a.activePlugin)
	model, cmd := a.update(msg)
	app := model.(App)
	if !wasBusy && isBusy(app.activePlugin) {
		app.turn++
	}
	if app.entryWaits && app.busyPlugin() == nil {
		app.entryWaits = false
		// Asking again also picks up a workspace switched to meanwhile, and lets the
		// change's own events arrive before the entry command starts.
		cmd = tea.Batch(cmd, app.loadWorkspace)
	}
	if app.input.isOpen() {
		app.commandError = "" // it would hide the prompt, which takes the next key
	}
	return app, forOrigin(app.origin(), cmd)
}

func (a App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case originRequestMsg:
		if msg.origin.ended(msg.request, a.origin()) {
			logging.Logger().Debug("view.request.late", "from", msg.origin.view, "type", fmt.Sprintf("%T", msg.request))
			return a, nil
		}
		return a.update(msg.request)

	case workspaceLoadedMsg:
		// The switch to the selected workspace would reset a running change and drop
		// its busy guard.
		if a.standalone != nil && a.changeRuns() {
			a.entryWaits = true
			return a, nil
		}
		a.activeWorkspace = msg.workspace
		a.header = a.header.WithWorkspace(msg.workspace.String())
		// Standalone mode: activate the entry plugin directly, on the
		// selected workspace's tfui.hcl settings.
		if a.standalone != nil {
			a.activeChdir = a.startupChdir()
			// Home took keys meanwhile, so a plugin can already work in the bootstrap
			// Context: this ends its plan as any switch does.
			switched := a.bus.Dispatch(a.replaceContext(a.startupContext(msg.workspace), sdk.ContextSwitched)())
			if p, ok := a.registry.ByID(a.standalone.entryID()); ok {
				a.activePlugin = p
				a.dropNavStack() // a view opened from Home is no way back from the entry
				var cmd tea.Cmd
				if a.standalone.Activate != nil {
					cmd = a.standalone.Activate(p)
				} else if activatable, ok := p.(sdk.Activatable); ok {
					cmd = activatable.Activate()
				}
				return a, tea.Batch(switched, cmd)
			}
			return a, switched
		}
		return a, nil

	case openContextOnStartupMsg:
		if a.standalone != nil {
			return a, nil
		}
		// Skip chdir picker if scope is pre-set or data is loaded externally
		if a.cfg.Chdir != "" || a.cfg.PreloadedData {
			if a.cfg.Chdir != "" {
				return a.update(sdk.ContextSwitchRequestMsg{Chdir: sdk.Chdir(a.cfg.Chdir), Workspace: sdk.WorkspaceDefault})
			}
			if a.cfg.BaseDir != "" {
				a.activeChdir = sdk.Chdir(a.cfg.BaseDir)
			}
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
		chdir := msg.Chdir
		workspace := msg.Workspace
		absChdir := filepath.Join(a.cfg.Dir, chdir.String())
		a.activeChdir = chdir
		a.activeWorkspace = workspace
		a.lockInfo = nil
		a.staleState = false
		if a.rootCfg != nil {
			childCfg, err := config.LoadChild(absChdir)
			if err != nil {
				logging.Logger().Debug("config.load_child", "dir", absChdir, "err", err)
			}
			a.childCfg = childCfg
		}
		a.header = a.header.WithChdir(chdir.String()).WithWorkspace(workspace.String()).WithLockInfo(nil).WithStale(false)
		next := a.rebuildContext(chdir, absChdir, workspace).WithPins(a.startupPins)
		ctxCmd := a.replaceContext(next, sdk.ContextSwitched)
		return a, tea.Batch(a.bus.Dispatch(ctxCmd()), a.closePicker(msg.Closes))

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
		if a.activePlugin == nil {
			// The user left for home while the plan ran, when the busy guard
			// refused goHome's clear.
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
		if a.activePlugin != nil {
			a.cancelPlugin(a.activePlugin)
			if a.standalone != nil && a.activePlugin.ID() == a.standalone.PluginID {
				return a, tea.Quit
			}
			if len(a.navStack) > 0 {
				view, isApply := a.activePlugin.(*tfuiapply.Plugin)
				asItWas := a.navOf(a.activePlugin) == plugin.NavSwitch || isApply && view.Status() == sdk.StatusError
				ended := a.navigateBack()
				if asItWas {
					return a, tea.Batch(ended, a.resume(a.activePlugin))
				}
				return a, tea.Batch(ended, a.activate(a.activePlugin))
			}
			// Standalone mode: quit when root plugin deactivates
			if a.standalone != nil {
				return a, tea.Quit
			}
			return a, a.goHome(a.activePlugin.ID())
		}
		return a, nil

	case sdk.RequestInputMsg:
		a.turn++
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
			importPlugin := p.(*tfuiimport.Plugin)
			a.navStack = append(a.navStack, a.activePlugin)
			a.activePlugin = p
			logging.Logger().Debug("view.transition", "from", activeViewID(a.navStack), "to", "import")
			return a, importPlugin.Activate(tfuiimport.Input{Addr: msg.Address, OfferPlan: true})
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
			a.navStack = append(a.navStack, a.activePlugin)
			a.activePlugin = p
			cmd := p.(*tfuiapply.Plugin).ApplyPlan(msg.PlanFile, tfuiapply.Input{
				AutoApprove: msg.AutoApprove,
				Lock:        msg.Lock,
				LockTimeout: msg.LockTimeout,
				Plan:        msg.Plan,
				Risk:        msg.Risk,
				Targeted:    msg.Targeted,
			})
			logging.Logger().Debug("view.transition", "from", "plan", "to", "apply",
				"plan", msg.PlanFile, "auto_approve", msg.AutoApprove)
			return a, cmd
		}
		return a, nil

	case tea.KeyMsg:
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
		if a.activePlugin != nil {
			updated, cmd := a.activePlugin.Update(msg)
			a.activePlugin = updated
			return a, cmd
		}
		return a, nil
	}

	// Broadcast result messages to all plugins — each handles only its own types
	wasBusy := a.busyPlugin() != nil
	var cmds []tea.Cmd
	for _, p := range a.registry.All() {
		updated, cmd := p.Update(msg)
		if p == a.activePlugin {
			a.activePlugin = updated
		}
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

func (a *App) invalidatePlan() tea.Cmd {
	a.review.Invalidate()
	a.staleState = true
	a.header = a.header.WithStale(true)
	return a.bus.Dispatch(sdk.PlanInvalidatedEvent{})
}

func (a App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	a.commandError = ""

	activeView := "home"
	if a.activePlugin != nil {
		activeView = a.activePlugin.ID()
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
		a.turn++
		a.commandMode = true
		a.commandInput = ""
		return a, nil
	case "q":
		// Standalone mode: q always quits (after clearing sub-frames)
		if a.standalone != nil {
			if a.activePlugin != nil {
				if stackable, ok := a.activePlugin.(sdk.Stackable); ok {
					if stackable.Stack().Depth() > 1 {
						stackable.Stack().Clear()
						return a, nil
					}
				}
			}
			return a, a.cmdQuit()
		}
		if a.activePlugin != nil {
			// For stackable plugins, clear sub-frames first before deactivating
			if stackable, ok := a.activePlugin.(sdk.Stackable); ok {
				if stackable.Stack().Depth() > 1 {
					stackable.Stack().Clear()
					return a, nil
				}
			}
			if isBusy(a.activePlugin) {
				// Don't cancel plugins holding a terraform lock
			} else {
				a.cancelPlugin(a.activePlugin)
			}
			return a, a.goHome(a.activePlugin.ID())
		}
		return a, a.cmdQuit()
	default:
		if p, ok := a.switchTarget(global); ok {
			return a, a.navigateTo(p)
		}
	}

	// If a plugin is active, delegate key to it
	if a.activePlugin != nil {
		// For stackable plugins, route keys through the navigation stack
		if stackable, ok := a.activePlugin.(sdk.Stackable); ok {
			wasEmpty := stackable.Stack().IsEmpty()
			if !wasEmpty {
				top := stackable.Stack().Peek()
				cmd := stackable.Stack().Update(msg)
				if stackable.Stack().IsEmpty() {
					if _, ok := a.activePlugin.(*tfuiapply.Plugin); ok {
						return a, cmd // closing the log uncovers Apply's own result
					}
					if len(a.navStack) > 0 {
						ended := a.navigateBack()
						return a, tea.Batch(cmd, ended, a.activate(a.activePlugin))
					}
					if a.standalone != nil {
						quit := a.cmdQuit()
						if quit == nil {
							stackable.Stack().Push(top) // the refused quit leaves the frame open
						}
						return a, tea.Batch(cmd, quit)
					}
					return a, tea.Batch(cmd, a.goHome(a.activePlugin.ID()))
				}
				return a, cmd
			}
		}
		updated, cmd := a.activePlugin.Update(msg)
		a.activePlugin = updated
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
	capturer, ok := a.activePlugin.(sdk.KeyCapturer)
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
	if !ok || a.standalone != nil || a.navOf(p) != plugin.NavSwitch || !a.inMenuView() || p.ID() == a.activePlugin.ID() {
		return nil, false
	}
	return p, true
}

// inMenuView reports whether the active view is one the Home menu lists. The
// others are steps of a workflow, such as Apply's confirmation.
func (a App) inMenuView() bool {
	return a.activePlugin != nil && a.registry.MenuVisible(a.activePlugin.ID())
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
	nav := a.navOf(p)
	// The pins end before p activates, so Plan cannot plan with them.
	ended := a.endStartupPick()
	from := "home"
	if a.activePlugin != nil {
		from = a.activePlugin.ID()
	}
	enter := a.activate
	if slices.Contains(a.navStack, p) {
		if a.uncover(p) {
			enter = a.reopen
		}
	} else if p != a.activePlugin || nav != plugin.NavPush {
		a.leaveFor(nav)
	}
	a.activePlugin = p
	a.turn++
	logging.Logger().Debug("plugin.activate", "id", p.ID())
	logging.Logger().Debug("view.transition", "from", from, "to", p.ID())
	return tea.Batch(ended, enter(p))
}

// reopen returns to p, which an analysis view covered, because the user asked for it by
// name. Unlike resume after Esc, it runs again what failed, and Plan answers for itself.
func (a App) reopen(p sdk.Plugin) tea.Cmd {
	if plan, ok := p.(*tfuiplan.Plugin); ok {
		return plan.Reopen()
	}
	if view, ok := p.(sdk.Statusable); ok && view.Status() == sdk.StatusError {
		return a.activate(p)
	}
	return a.resume(p)
}

// uncover closes the views above p, one of the views to return to, so that opening it
// again returns to it. It reports whether p stayed as it was: an analysis view covers
// the view below it, while any other view cancelled it.
func (a *App) uncover(p sdk.Plugin) (asItWas bool) {
	i := slices.Index(a.navStack, p)
	views := append(a.navStack[i+1:], a.activePlugin)
	for _, above := range views {
		a.closeView(above)
	}
	a.navStack = a.navStack[:i]
	return a.navOf(views[0]) == plugin.NavSwitch
}

// closeView cancels a view and leaves it on its root frame, so that its next entry
// does not find the details or the confirmation it had open.
func (a *App) closeView(p sdk.Plugin) {
	a.cancelPlugin(p)
	if s, ok := p.(sdk.Stackable); ok {
		s.Stack().Clear()
	}
}

// leaveFor leaves the active view for one that enters by nav: it cancels the view,
// unless the new one only covers it, and updates the views to return to.
func (a *App) leaveFor(nav plugin.NavBehavior) {
	overMenuView := nav == plugin.NavSwitch && a.inMenuView()
	if overMenuView && a.navOf(a.activePlugin) != plugin.NavSwitch {
		a.navStack = append(a.navStack, a.activePlugin)
		return
	}
	if nav == plugin.NavPush {
		if a.activePlugin != nil {
			a.cancelPlugin(a.activePlugin)
		}
		a.navStack = append(a.navStack, a.activePlugin)
		return
	}
	if a.activePlugin != nil {
		a.closeView(a.activePlugin)
	}
	if !overMenuView { // else one analysis view replaces another over the same view
		a.dropNavStack()
	}
}

// resume returns the view that an analysis view or a failed apply covered to the
// screen. It stayed as it was, and activating it would reset Init's form or run a
// stale plan again, so only a view that was reset meanwhile is activated.
func (a App) resume(p sdk.Plugin) tea.Cmd {
	if s, ok := p.(sdk.Stackable); ok && s.Stack().IsEmpty() {
		return a.activate(p)
	}
	view, ok := p.(sdk.Statusable)
	switch {
	case ok && view.Status() == sdk.StatusIdle:
		return a.activate(p)
	case ok && view.Status() == sdk.StatusLoading:
		// Its last tick went to the view that covered it.
		return func() tea.Msg { return sdkui.TimerTickMsg{} }
	}
	return nil
}

// dropNavStack discards the views to return to. One that an analysis view covered
// may still load, or have details or a confirmation open that the next entry must
// not find, so each is cancelled and left on its root frame. The active plugin can
// be among them, and its caller decides whether to cancel it.
func (a *App) dropNavStack() {
	for _, p := range a.navStack {
		if p == nil || p == a.activePlugin {
			continue
		}
		a.closeView(p)
	}
	a.navStack = nil
}

func (a *App) navigateBack() tea.Cmd {
	a.turn++
	ended := a.endStartupPick()
	from := ""
	if a.activePlugin != nil {
		from = a.activePlugin.ID()
	}
	if len(a.navStack) == 0 {
		a.activePlugin = nil
		logging.Logger().Debug("view.transition", "from", from, "to", "home")
		return ended
	}
	prev := a.navStack[len(a.navStack)-1]
	a.navStack = a.navStack[:len(a.navStack)-1]
	a.activePlugin = prev
	to := "home"
	if prev != nil {
		to = prev.ID()
	}
	logging.Logger().Debug("view.transition", "from", from, "to", to)
	return ended
}

// endStartupPick clears the startup pins when the user leaves the chdir picker
// without picking a member: a pick replaces the Context, and with it startupPins,
// before the picker pops.
func (a *App) endStartupPick() tea.Cmd {
	if a.startupPins == nil || a.activePlugin == nil || a.activePlugin.ID() != "chdir" {
		return nil
	}
	return a.clearPins()
}

// goHome resets navigation to the app root and clears the pins: leaving the
// plan/re-plan workflow ends the targeting selection (#38). It clears them before
// it returns, because a key that reopens Plan can arrive before any message a Cmd
// would send. clearPins makes this a no-op when nothing is pinned or pruned, so
// callers invoke goHome unconditionally.
func (a *App) goHome(prev string) tea.Cmd {
	a.dropNavStack()
	a.activePlugin = nil
	a.scope++
	logging.Logger().Debug("view.transition", "from", prev, "to", "home")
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

// clearPinsLeftAtHome clears the pins that goHome had to leave because terraform
// ran, once it has ended. A request cancelled earlier can end while another
// plan still runs, whose own end then clears them.
func (a *App) clearPinsLeftAtHome() tea.Cmd {
	if a.activePlugin != nil || a.busyPlugin() != nil {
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
	resolved := config.Resolve(a.rootCfg, a.childCfg, next.Workspace.String())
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
	_, takesPlan := a.activePlugin.(sdk.PlanCompletedHandler)
	view, ok := a.activePlugin.(sdk.Statusable)
	if !takesPlan || !ok || view.Status() != sdk.StatusLoading {
		return nil
	}
	return a.activePlugin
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
		a.turn++
		a.scope++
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

// closePicker goes back from the picker id. Another pushed view stays on the screen,
// and is loaded again if the Context switch reset it. Any other view is left as the
// switch left it, because loading Plan or Risk runs terraform unasked.
func (a *App) closePicker(id string) tea.Cmd {
	if a.activePlugin == nil {
		return nil
	}
	if a.activePlugin.ID() == id {
		ended := a.navigateBack()
		return tea.Batch(ended, a.activate(a.activePlugin))
	}
	if a.navOf(a.activePlugin) == plugin.NavPush {
		return a.resume(a.activePlugin)
	}
	return nil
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

// changeRuns reports whether a plugin is busy with something other than planning,
// which a Context switch ends properly.
func (a *App) changeRuns() bool {
	for _, p := range a.registry.All() {
		switch p.ID() {
		case "plan", "risk", "phantom", "blastradius":
			continue
		}
		if isBusy(p) {
			return true
		}
	}
	return false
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
	taintPlugin := p.(*tfuitaint.Plugin)
	a.navStack = append(a.navStack, a.activePlugin)
	a.activePlugin = p
	logging.Logger().Debug("view.transition", "from", activeViewID(a.navStack), "to", id, "targets", len(input.Addrs))
	return taintPlugin.Activate(input)
}

func activeViewID(navStack []sdk.Plugin) string {
	if len(navStack) == 0 {
		return "home"
	}
	last := navStack[len(navStack)-1]
	if last == nil {
		return "home"
	}
	return last.ID()
}
