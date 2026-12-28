package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/browser"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// StateListMsg is sent when state list completes.
type StateListMsg struct {
	Resources []sdk.Resource
	Err       error
	read      uint64 // numbers the load, or the failed mutation, that produced the message
	partial   string // the sdk.PartialResult of a delete that failed midway
}

// ResourceDetailMsg is sent when resource detail loads.
type ResourceDetailMsg struct {
	Address   string
	Deposed   string // as in sdk.Resource
	Reveal    string // the attribute whose value Detail shows; "" when the details open
	Detail    string
	Sensitive []string // the attributes that can be revealed, in the order of Detail
	Err       error
	read      uint64 // numbers the load that produced the message
}

// StateDeletedMsg is sent when a resource is successfully removed from state.
type StateDeletedMsg struct {
	Address string
	read    uint64 // numbers the mutation, as in StateListMsg
}

// StateMovedMsg is sent when a resource is successfully moved.
type StateMovedMsg struct {
	Source string
	read   uint64 // numbers the mutation, as in StateListMsg
}

// cliRmDoneMsg signals that a CLI-driven `state rm` finished. Err is set on
// the first failure encountered while iterating targets.
type cliRmDoneMsg struct {
	Err     error
	partial string
}

// Plugin implements the state browser feature.
type Plugin struct {
	sdk.PluginBase
	// reads counts what supersedes an operation's result: a reset, a mutation or a
	// load. A result numbered before the last one changes nothing on screen.
	reads        uint64
	stack        *sdk.Stack
	timer        ui.Timer
	status       sdk.Status
	listed       bool
	resources    []sdk.Resource
	list         *browser.Browser[sdk.Resource]
	detail       *browser.Detail
	deposed      string // the deposed key of the object in detail
	mutating     bool
	mutation     uint64 // the latest mutation's number in reads
	running      string // says what the running mutation does
	stale        bool   // a mutation ended after the list was loaded
	invalidating bool   // the plan invalidation of State's own delete or move is on the way
	errMsg       string
	partial      string // the line above errMsg when a batch failed midway
	inspectErr   string
	revealing    bool   // terraform reads the value of detail.Revealed()
	revealErr    string // why the last reveal failed, until the next key
	lockInfo     *sdk.StateLock
	cancelFn     context.CancelFunc
	input        Input
}

// New creates a new state browser plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("state", "State Browser", "Browse and inspect terraform state resources"),
		stack:      sdk.NewStack(),
	}
	p.Svc = svc
	p.list = browser.New(browser.Options[sdk.Resource]{
		Plugin:   &p.PluginBase,
		Stack:    p.stack,
		Address:  func(r sdk.Resource) string { return r.Address },
		Row:      p.renderRow,
		Inspect:  p.InspectSelected,
		Values:   func(r sdk.Resource) []sdk.ResourceValue { return r.Values },
		Withheld: p.withheldHints,
	})
	p.detail = browser.NewDetail(&p.PluginBase)
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (e *Plugin) Ready() bool        { return e.status == sdk.StatusDone }
func (e *Plugin) Status() sdk.Status { return e.status }
func (e *Plugin) Busy() bool         { return e.mutating }
func (e *Plugin) Invalidating() bool { return e.invalidating }
func (e *Plugin) Filter() string     { return e.list.Filter() }
func (e *Plugin) Count() (int, int)  { return len(e.list.Shown()), len(e.resources) }
func (e *Plugin) Stack() *sdk.Stack  { return e.stack }

// Filtering reports whether the filter takes the keys.
func (e *Plugin) Filtering() bool { return e.list.Filtering() }

// CapturesKeys implements sdk.KeyCapturer.
func (e *Plugin) CapturesKeys() bool { return e.Filtering() }

// Configure applies plugin-specific options from config.
func (e *Plugin) Configure(cfg map[string]interface{}) error {
	return nil
}

// Init wires the plugin to its shared dependencies. Does not auto-load state.
func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	e.InitBase(deps)
	e.reset()
	return nil
}

// HandlePlanInvalidated implements sdk.PlanInvalidatedHandler. State's own delete
// or move already loads the list again, or shows how far it got before it failed;
// neither may be dropped here.
func (e *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	if e.invalidating {
		e.invalidating = false
		if e.status == sdk.StatusDone {
			// The new list arrived first, and the App marks it stale only now.
			return func() tea.Msg { return sdk.StateRefreshedEvent{} }
		}
		return nil
	}
	return e.invalidate()
}

// invalidatePlan tells the other plugins that a delete or move changed the state.
func (e *Plugin) invalidatePlan() tea.Cmd {
	e.invalidating = true
	return func() tea.Msg { return sdk.PlanInvalidatedEvent{} }
}

// HandleLockCleared implements sdk.LockClearedHandler.
func (e *Plugin) HandleLockCleared(_ sdk.LockClearedEvent) tea.Cmd {
	e.lockInfo = nil
	return e.invalidate()
}

// HandleContextChanged implements sdk.ContextChangedHandler. A pin toggle
// (same chdir + workspace) must not wipe the loaded list: rows read the new pin
// set straight from Context on the next render, so only the pinned-only view
// needs re-filtering. A chdir or workspace switch fully resets — the App has
// already reset pins on the new Context, so no clear needs to be re-requested
// here.
func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	var load tea.Cmd
	e.ReactToContext(ev, func() {
		frames.CloseActions(e.stack)
		e.list.PinsChanged()
	}, func() {
		e.list.LeavePinnedOnly()
		load = e.invalidate()
	})
	return load
}

// invalidate drops the list, which the next entry loads again. With the filter
// open the user is in the list already, so it returns that load; a running
// mutation's end returns it instead.
func (e *Plugin) invalidate() tea.Cmd {
	e.reset()
	if !e.Filtering() || e.mutating {
		return nil
	}
	return e.Refresh()
}

// reset clears all plugin state to initial values, except a filter the user is
// typing in: closing it would hand the next key to the App.
func (e *Plugin) reset() {
	e.stopReveal()
	e.reads++
	if !e.mutating {
		e.timer.Stop()
	}
	e.status = sdk.StatusIdle
	e.listed = false
	e.resources = nil
	e.errMsg = ""
	e.partial = ""
	e.inspectErr = ""
	e.detail.Close()
	e.list.Clear()
	if !e.Filtering() {
		e.stack.Clear()
	}
}

// Activate stores the typed input and returns the initial command.
func (e *Plugin) Activate(input Input) tea.Cmd {
	e.input = input
	switch input.Subcommand {
	case "":
		// fall through to interactive browser
	case "rm":
		return e.runCLIPerTarget("rm", "removed", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.StateRm(ctx, addr)
		})
	case "taint":
		return e.runCLIPerTarget("taint", "tainted", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.Taint(ctx, addr)
		})
	case "untaint":
		return e.runCLIPerTarget("untaint", "untainted", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.Untaint(ctx, addr)
		})
	case "mv":
		return e.runCLIMv(input.Targets)
	default:
		e.status = sdk.StatusError
		e.errMsg = fmt.Sprintf("unknown state subcommand: %s", input.Subcommand)
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	if e.mutating {
		// A load would cancel the mutation, whose end loads the list anyway.
		return e.timer.Tick()
	}
	if e.stale {
		return e.Refresh()
	}
	if e.status == sdk.StatusIdle || e.status == sdk.StatusError {
		e.status = sdk.StatusLoading
		return tea.Batch(e.loadState(), e.timer.Start())
	}
	if e.status == sdk.StatusLoading && e.timer.Running() {
		return e.timer.Tick()
	}
	return nil
}

// runCLIPerTarget runs op for each address in addresses. The first error
// short-circuits the loop and is reported through cliRmDoneMsg, with how many
// addresses were changed before it.
func (e *Plugin) runCLIPerTarget(name, changed string, addresses []string, op func(context.Context, string) error) tea.Cmd {
	if len(addresses) == 0 {
		e.status = sdk.StatusError
		e.errMsg = fmt.Sprintf("state %s requires at least one address", name)
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	e.mutating = true
	e.status = sdk.StatusLoading
	log := e.Log
	return func() tea.Msg {
		for i, addr := range addresses {
			if err := op(ctx, addr); err != nil {
				log.Debug("state."+name+".error", "address", addr, "error", err.Error())
				return cliRmDoneMsg{Err: err, partial: sdk.PartialResult(i, len(addresses), changed)}
			}
			log.Debug("state."+name+".success", "address", addr)
		}
		return cliRmDoneMsg{}
	}
}

// runCLIMv runs `terraform state mv <source> <dest>` from the CLI.
func (e *Plugin) runCLIMv(args []string) tea.Cmd {
	if len(args) != 2 {
		e.status = sdk.StatusError
		e.errMsg = "state mv requires source and destination addresses"
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	e.mutating = true
	e.status = sdk.StatusLoading
	svc := e.Svc
	log := e.Log
	source, dest := args[0], args[1]
	return func() tea.Msg {
		if err := svc.StateMove(ctx, source, dest); err != nil {
			log.Debug("state.mv.error", "source", source)
			return cliRmDoneMsg{Err: err}
		}
		log.Debug("state.mv.success", "source", source)
		return cliRmDoneMsg{}
	}
}

// Refresh reloads the state.
func (e *Plugin) Refresh() tea.Cmd {
	e.reset()
	e.stale = false
	e.status = sdk.StatusLoading
	return tea.Batch(e.loadState(sdk.SkipCache()), e.timer.Start())
}

// Cancel aborts any in-flight terraform operation. The user left the view, so it
// also drops the result of a load, which may have arrived already: the next entry
// shows the list the load left, or loads one.
func (e *Plugin) Cancel() {
	e.stopReveal()
	e.cancelInflight()
	e.inspectErr = ""
	if e.status != sdk.StatusLoading || e.mutating {
		return
	}
	e.reads++
	e.timer.Stop()
	e.errMsg = ""
	e.status = sdk.StatusIdle
	if len(e.resources) > 0 {
		e.status = sdk.StatusDone
	}
}

func (e *Plugin) cancelInflight() {
	if e.cancelFn != nil {
		e.cancelFn()
		e.cancelFn = nil
	}
}

func (e *Plugin) loadState(opts ...sdk.StateListOption) tea.Cmd {
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	svc := e.Svc
	e.reads++
	read := e.reads
	return func() tea.Msg {
		resources, err := svc.StateList(ctx, opts...)
		return StateListMsg{Resources: resources, Err: err, read: read}
	}
}

func (e *Plugin) loadDetail(key sdk.InstanceKey, reveal string) tea.Cmd {
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	svc := e.Svc
	e.reads++
	read := e.reads
	return func() tea.Msg {
		detail, err := svc.Show(ctx, key, reveal)
		return ResourceDetailMsg{
			Address: key.Address, Deposed: key.Deposed, Reveal: reveal,
			Detail: detail.Text, Sensitive: detail.Sensitive, Err: err, read: read,
		}
	}
}

// settle ends the running mutation if read is its number, and reports whether a
// newer operation superseded the one that read numbers. A superseded mutation
// kept a load from starting after the reset, so its end returns that load.
func (e *Plugin) settle(read uint64) (superseded bool, load tea.Cmd) {
	superseded = read != 0 && read != e.reads
	if !e.mutating || read != e.mutation {
		return superseded, nil
	}
	e.mutating = false
	e.running = ""
	e.stale = true
	e.timer.Stop()
	if superseded && e.status == sdk.StatusIdle {
		load = e.Refresh()
	}
	return superseded, load
}

// Update processes messages and returns the updated plugin.
func (e *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		if !e.detailOnTop() {
			e.stopReveal() // q closes the frame without telling the plugin
		}
		return e, e.timer.Tick()

	case StateListMsg:
		if superseded, load := e.settle(msg.read); superseded {
			if msg.partial != "" {
				load = tea.Batch(load, e.invalidatePlan())
			}
			return e, load
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.partial = msg.partial
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			if msg.read == e.mutation {
				// A failed mv quotes its destination; a failed rm logged its error itself.
				e.Log.Debug("state.load.error")
			} else {
				e.listed = false
				e.Log.Debug("state.load.error", "error", msg.Err.Error())
			}
			// A mutation can fail with a sub-frame open or a load pending; neither may
			// cover its error.
			e.reads++
			e.stack.Clear()
			var cmds []tea.Cmd
			if e.lockInfo != nil {
				cmds = append(cmds, func() tea.Msg { return sdk.LockDetectedEvent{Lock: e.lockInfo} })
			}
			if e.partial != "" {
				cmds = append(cmds, e.invalidatePlan())
			}
			return e, tea.Batch(cmds...)
		}
		e.status = sdk.StatusDone
		e.listed = true
		e.resources = msg.Resources
		e.list.SetItems(msg.Resources, 0)
		e.Log.Debug("state.load.complete", "resources", len(msg.Resources))
		return e, func() tea.Msg { return sdk.StateRefreshedEvent{} }

	case StateDeletedMsg:
		if superseded, load := e.settle(msg.read); superseded {
			return e, tea.Batch(load, e.invalidatePlan())
		}
		e.Log.Debug("state.deleted", "address", msg.Address)
		return e, tea.Batch(e.Refresh(), e.invalidatePlan())

	case cliRmDoneMsg:
		e.mutating = false
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.partial = msg.partial
			return e, nil
		}
		e.status = sdk.StatusDone
		return e, nil

	case StateMovedMsg:
		if superseded, load := e.settle(msg.read); superseded {
			return e, tea.Batch(load, e.invalidatePlan())
		}
		e.Log.Debug("state.moved", "source", msg.Source)
		return e, tea.Batch(e.Refresh(), e.invalidatePlan())

	case ResourceDetailMsg:
		if msg.read != e.reads {
			return e, nil
		}
		if msg.Reveal != "" {
			e.finishReveal(msg)
			return e, nil
		}
		e.timer.Stop()
		e.status = sdk.StatusDone
		if msg.Err != nil {
			e.Log.Debug("state.inspect.error", "address", msg.Address, "error", msg.Err.Error())
			e.inspectErr = "Cannot inspect: " + diagnosticSummary(msg.Err)
			return e, nil
		}
		e.detail.Open(msg.Address, ui.VisibleText(msg.Detail))
		e.deposed = msg.Deposed
		e.detail.SetSensitive(msg.Sensitive)
		e.revealErr = ""
		e.Log.Debug("state.inspect", "address", msg.Address)
		e.stack.Push(&detailFrame{plugin: e})
		return e, nil

	case tea.KeyMsg:
		cmd := e.stack.Update(msg)
		return e, cmd
	}
	return e, nil
}

func diagnosticSummary(err error) string {
	text := err.Error()
	// terraform-exec puts the exit status above terraform's own diagnostic.
	if _, diagnostic, ok := strings.Cut(text, "\nError: "); ok {
		text = "Error: " + diagnostic
	}
	summary, _, _ := strings.Cut(text, "\n")
	return summary
}

// SelectedResource returns the currently selected resource (empty if on branch node).
func (e *Plugin) SelectedResource() sdk.Resource {
	r, _ := e.list.Selected()
	return r
}

// InspectSelected loads detail for the selected resource.
func (e *Plugin) InspectSelected() tea.Cmd {
	if e.status == sdk.StatusLoading || e.mutating {
		return nil
	}
	r := e.SelectedResource()
	if r.Address == "" {
		cursor, _ := e.list.Position()
		e.Log.Debug("state.inspect.skip", "reason", "empty address", "cursor", cursor, "filtered", len(e.list.Shown()))
		return nil
	}
	e.Log.Debug("state.inspect.start", "address", r.Address)
	e.stopReveal()
	e.status = sdk.StatusLoading
	if e.Filtering() {
		e.stack.Pop()
	}
	e.errMsg = "Loading " + r.Address + "..."
	return tea.Batch(e.loadDetail(r.InstanceKey(), ""), e.timer.Start())
}

// detailKey names the object in the open details.
func (e *Plugin) detailKey() sdk.InstanceKey {
	return sdk.InstanceKey{Address: e.detail.Address(), Deposed: e.deposed}
}

// revealNext hides the revealed attribute and reads the value of the next one.
func (e *Plugin) revealNext() tea.Cmd {
	moved, refused := e.detail.HandleReveal()
	if !moved {
		return refused
	}
	e.stopReveal()
	name := e.detail.Revealed()
	if name == "" {
		return nil
	}
	e.revealing = true
	return tea.Batch(e.loadDetail(e.detailKey(), name), e.timer.Start())
}

// stopReveal cancels the read that a reveal waits for, if any, and drops its answer.
func (e *Plugin) stopReveal() {
	if !e.revealing {
		return
	}
	e.revealing = false
	e.cancelInflight()
	e.reads++
	e.timer.Stop()
}

// finishReveal shows the value in msg, unless the details that asked for it are gone or
// moved on to another attribute.
func (e *Plugin) finishReveal(msg ResourceDetailMsg) {
	e.revealing = false
	e.timer.Stop()
	if !e.detailOnTop() || (sdk.InstanceKey{Address: msg.Address, Deposed: msg.Deposed}) != e.detailKey() || msg.Reveal != e.detail.Revealed() {
		return
	}
	if msg.Err != nil {
		e.Log.Debug("state.reveal.error", "address", msg.Address, "attribute", msg.Reveal, "error", msg.Err.Error())
		e.detail.Mask()
		e.revealErr = "Cannot reveal " + sdk.Printable(msg.Reveal) + ": " + diagnosticSummary(msg.Err)
		return
	}
	e.Log.Debug("state.reveal", "address", msg.Address, "attribute", msg.Reveal)
	e.detail.SetText(ui.VisibleText(msg.Detail))
	e.detail.ScrollToPrefix(topLevelKey(msg.Reveal))
}

// topLevelKey is how the row of a top-level attribute starts in the text of Show. A key
// inside an attribute has a deeper indent.
func topLevelKey(name string) string {
	key, _ := json.Marshal(name) // a string always encodes
	return "    " + string(key) + ": "
}

// Leave implements sdk.Leaver: a revealed value does not outlast the look at it.
func (e *Plugin) Leave() {
	e.stopReveal()
	e.detail.Mask()
	e.revealErr = ""
}

func (e *Plugin) detailOnTop() bool {
	top := e.stack.Peek()
	return top != nil && top.ID() == "inspect"
}

// listOnTop reports whether the list, with or without its filter, is the view on
// screen instead of a frame that covers it.
func (e *Plugin) listOnTop() bool {
	top := e.stack.Peek()
	return top == nil || top.ID() == "list" || top.ID() == "filter"
}

// View renders the state browser plugin, below a line that says what a running
// mutation does.
func (e *Plugin) View(width, height int) string {
	if e.running == "" {
		return e.renderBody(width, height)
	}
	elapsed := "... " + e.timer.FormatElapsed()
	status := sdk.StyleFaintItalic.Render(ansi.Truncate(e.running, max(0, width-len(elapsed)), "…") + elapsed)
	return status + "\n\n" + e.renderBody(width, height-2)
}

func (e *Plugin) renderBody(width, height int) string {
	if !e.listOnTop() {
		return e.stack.Peek().View(width, height)
	}

	switch e.status {
	case sdk.StatusIdle:
		if e.running != "" {
			return e.list.OpenFilterLine(width)
		}
		return e.list.OpenFilterLine(width) + sdk.StyleFaintItalic.Render("Loading state...")

	case sdk.StatusLoading:
		msg := "Loading terraform state..."
		if e.errMsg != "" {
			msg = e.errMsg
		}
		return e.list.OpenFilterLine(width) + sdk.StyleFaintItalic.Render(msg+" "+e.timer.FormatElapsed())

	case sdk.StatusError:
		if e.lockInfo != nil {
			actions := []ui.ActionChip{{Key: "u", Label: "force-unlock"}}
			return e.partial + sdk.FormatLockInfo(e.lockInfo) + ui.RenderActionsBar(actions, width)
		}
		return e.partial + sdk.StyleError.Render("Error: "+e.errMsg)

	case sdk.StatusDone:
		return ui.ClipHeight(e.renderResources(width, height), height)

	default:
		return ""
	}
}

func (e *Plugin) CursorPosition() (int, int) {
	if e.status != sdk.StatusDone || !e.listOnTop() || len(e.list.Shown()) == 0 {
		return 0, 0
	}
	pos, count := e.list.Position()
	return pos + 1, count
}

// listActions are the actions of the list. An open filter has none: it takes their
// keys as text.
func (e *Plugin) listActions() []ui.ActionChip {
	if e.Filtering() {
		return nil
	}
	chips := e.detailActions()
	if e.PinnedCount() > 0 && !e.mutating {
		chips = append(chips, ui.ActionChip{Key: "!", Label: "batch"})
	}
	return chips
}

func (e *Plugin) renderResources(width, height int) string {
	filterLine := e.list.FilterLine(width)
	rows, bar := sdk.StyleFaintItalic.Render("No resources found."), ""
	if len(e.list.Shown()) > 0 {
		if filterLine != "" {
			height -= 2
		}
		rows = e.list.Window(e.list.Rows(), nil, width, ui.HeightBudget(height, ui.ActionsBarHeight))
		bar = ui.RenderActionsBar(e.listActions(), width)
	}
	if e.inspectErr != "" {
		filterLine, bar = e.showInspectErr(filterLine, bar, width)
	}
	return filterLine + rows + bar
}

// showInspectErr overwrites a blank line, because a line of its own would take a
// row from the list. A short pane cuts off the actions bar but never the filter.
func (e *Plugin) showInspectErr(filterLine, bar string, width int) (string, string) {
	failure := "\n" + sdk.StyleError.Render(ansi.Truncate(ui.VisibleText(e.inspectErr), width, "…"))
	if filterLine != "" {
		return strings.TrimSuffix(filterLine, "\n\n") + failure + "\n", bar
	}
	return filterLine, failure + strings.TrimPrefix(bar, "\n")
}

// renderRow draws a resource after its pin marker; label is its address, or the last part
// of it in the tree.
func (e *Plugin) renderRow(r sdk.Resource, label string) string {
	row := label + deposedMark(r.Deposed) + "  " + r.Type
	if r.Tainted {
		row += " " + sdk.StyleUpdate.Render("[tainted]")
	}
	if e.list.TreeMode() {
		if score, ok := e.list.Score(r.Address); ok {
			row += fmt.Sprintf(" [%d]", score)
		}
	}
	if path := e.list.MatchedPath(r); path != "" {
		row += " (matches " + sdk.Printable(path) + ")"
	}
	return row
}

// deposedMark tells a deposed object from the current one at its address.
func deposedMark(key string) string {
	if key == "" {
		return ""
	}
	return " (deposed " + sdk.Printable(key) + ")"
}

func (e *Plugin) detailActions() []ui.ActionChip {
	if e.mutating {
		return []ui.ActionChip{{Key: "e", Label: "edit"}}
	}
	return []ui.ActionChip{
		{Key: "d", Label: "delete"},
		{Key: "e", Label: "edit"},
		{Key: "t", Label: "taint"},
		{Key: "T", Label: "untaint"},
	}
}

func (e *Plugin) renderDetail(width, height int) string {
	marks := deposedMark(e.deposed)
	if e.isTainted(e.detailKey()) {
		marks += " " + sdk.StyleUpdate.Render("[tainted]")
	}
	if e.revealing {
		elapsed := "... " + e.timer.FormatElapsed()
		name := ansi.Truncate("Revealing "+sdk.Printable(e.detail.Revealed()), max(0, width/2-len(elapsed)), "…")
		marks += " " + sdk.StyleFaintItalic.Render(name+elapsed)
	}
	title, body := e.detail.Render(marks, width, ui.HeightBudget(height-2, ui.ActionsBarHeight))
	failure := sdk.StyleError.Render(ansi.Truncate(ui.VisibleText(e.revealErr), width, "…"))
	return ui.ClipHeight(title+"\n"+failure+"\n"+body+ui.RenderActionsBar(e.detailActions(), width), height)
}

func (e *Plugin) isTainted(key sdk.InstanceKey) bool {
	for _, r := range e.resources {
		if r.InstanceKey() == key {
			return r.Tainted
		}
	}
	return false
}

// Stdout produces stdout content for standalone/CI mode.
func (e *Plugin) Stdout() ([]byte, error) {
	if e.status == sdk.StatusError && !e.listed {
		return nil, nil
	}
	if e.input.JSON {
		type resourceJSON struct {
			Address string `json:"address"`
			Type    string `json:"type"`
			Tainted bool   `json:"tainted,omitempty"`
		}
		out := make([]resourceJSON, 0, len(e.resources))
		for _, r := range e.resources {
			out = append(out, resourceJSON{
				Address: r.Address,
				Type:    r.Type,
				Tainted: r.Tainted,
			})
		}
		return sdk.MarshalJSON(out), nil
	}

	var b strings.Builder
	for _, r := range e.resources {
		b.WriteString(r.Address)
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

// Stderr returns the post-quit stderr message: the captured error from a
// CLI-driven state subcommand, or nil when the run succeeded.
func (e *Plugin) Stderr() []byte {
	if e.status == sdk.StatusError && e.errMsg != "" {
		return []byte(e.partial + e.errMsg + "\n")
	}
	return nil
}

// ExitCode returns 1 when a CLI-driven state subcommand failed, 0 otherwise.
func (e *Plugin) ExitCode() int {
	if e.status == sdk.StatusError {
		return 1
	}
	return 0
}
