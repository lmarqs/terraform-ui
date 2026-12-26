package plan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

// Input is the typed input port for the plan plugin. Callers populate this
// from CLI flags (or via app.go's typed dispatch) before invoking Activate.
type Input struct {
	// Targets bind to the cmd-side --target flag. When non-empty, the plugin
	// scopes the plan to these resources via PlanOptions.Targets.
	Targets []string
	// JSON, when true, runs `terraform plan` and returns the raw bytes from
	// `terraform show -json <planfile>` via Stdout. The TUI tree view is
	// skipped on the headless path; the full ANSI rendering is still
	// available in the BubbleTea path.
	JSON bool
	// Lock overrides the state-locking mode resolved from config for this run.
	// LockDefault — the zero value — means the caller passed no --lock flag.
	Lock sdk.LockMode
	// LockTimeout overrides the resolved -lock-timeout for this run. Empty means
	// the caller passed no --lock-timeout flag.
	LockTimeout sdk.LockTimeout
}

// PlanResultMsg is sent when the plan operation completes.
type PlanResultMsg struct {
	Summary *sdk.PlanSummary
	Err     error
	// run identifies the plan run, so a late result of a run the plugin
	// cancelled or superseded is dropped.
	run context.Context
}

// planJSONMsg carries the raw bytes captured from terraform show -json.
type planJSONMsg struct {
	Data []byte
	Err  error
	// run identifies the plan run, as PlanResultMsg.run does.
	run context.Context
}

// changeItem wraps sdk.PlanChange to implement tree.Item.
type changeItem struct {
	change sdk.PlanChange
}

func (c changeItem) Address() string { return c.change.Resource.Address }

// Plugin implements the plan review feature.
type Plugin struct {
	sdk.PluginBase
	stack        *sdk.Stack
	fuzzy        *ui.FuzzyFilter[sdk.PlanChange]
	timer        ui.Timer
	status       sdk.Status
	summary      *sdk.PlanSummary
	filtered     []sdk.PlanChange
	tree         *tree.Tree
	treeMode     bool
	filterScores map[string]int
	filter       string
	errMsg       string
	assessment   *sdk.PolicyAssessment
	rows         sdk.AssessmentRows
	assessedRisk sdk.RiskLevel
	assessing    bool
	riskHint     string
	requestRisk  func(*sdk.PlanSummary) (sdk.AssessmentID, tea.Cmd)
	pending      sdk.AssessmentID
	lockInfo     *sdk.StateLock
	stale        bool
	outdated     bool // stale because the configuration or the state changed, not only the pins
	listPanel    *ui.ContentPanel
	listOffset   int        // the list's top row, as RenderWindow returned it
	blocks       []ui.Block // the rows of each resource and output, as last drawn
	pinnedOnly   bool
	outputCursor int // the output under the cursor, from 1; 0 while it is on a resource row
	cancelFn     context.CancelFunc
	run          context.Context     // the plan run whose result the plugin awaits
	lastStream   *frames.StreamFrame // retained for L key re-display after success
	streamCh     <-chan string       // stored so callers can batch WaitForLine separately
	planFile     sdk.PlanFile        // plan artifact produced by the most recent run
	targeted     bool                // the latest plan was made for targets, which the pins no longer show once pruned
	reviewed     sdk.AssessmentID    // identifies planFile's plan to the App, as PlanCompletedEvent.Request
	// pendingApply records that the user pressed `a` against a stale plan;
	// the apply intent is held until the in-flight replan succeeds. Cleared on
	// any cancel path so an aborted replan never silently fires apply later.
	pendingApply bool
	// detail view state
	detail        string
	detailAddr    string
	detailDeposed string
	detailScroll  int
	detailPanel   *ui.ContentPanel
	viewWidth     int
	input         Input // typed input from cmd/tfui or app.go's typed dispatch
	// cfgTargets is the project-level default target list from
	// `plugin "plan" { targets = [...] }`. Used only when no explicit selection
	// exists, so an explicit --target or pin narrows rather than widens.
	cfgTargets  []string
	jsonBytes   []byte // captured raw bytes from svc.PlanJSON when input.JSON
	jsonChanges int    // change count read from jsonBytes; drives ExitCode in JSON mode
}

// New creates a new plan plugin.
func New(svc sdk.Service) sdk.Plugin {
	listPanel := ui.NewContentPanel()
	listPanel.SelectedStyle = func(s string, w int) string {
		return sdk.StyleSelected.Width(w).Render(s)
	}
	detailPanel := ui.NewContentPanel()

	p := &Plugin{
		PluginBase:  sdk.NewPluginBase("plan", "Plan", "Review terraform plan changes"),
		tree:        tree.New(nil),
		listPanel:   listPanel,
		detailPanel: detailPanel,
		fuzzy: ui.NewFuzzyFilter(func(c sdk.PlanChange) string {
			return c.Resource.Address
		}),
	}
	p.Svc = svc
	p.stack = sdk.NewStack()
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (e *Plugin) Ready() bool        { return e.status == sdk.StatusDone && !e.assessing }
func (e *Plugin) Status() sdk.Status { return e.status }
func (e *Plugin) Busy() bool         { return e.status == sdk.StatusLoading }
func (e *Plugin) Stack() *sdk.Stack  { return e.stack }
func (e *Plugin) Filter() string     { return e.filter }

// Filtering reports whether the filter takes the keys. The view draws the filter's
// input line from it too, so an input on screen always has the keys.
func (e *Plugin) Filtering() bool {
	_, ok := e.stack.Peek().(*frames.FilterFrame)
	return ok
}

// CapturesKeys implements sdk.KeyCapturer.
func (e *Plugin) CapturesKeys() bool { return e.Filtering() }

func (e *Plugin) Summary() *sdk.PlanSummary {
	return e.summary
}

// Assessment is the host's assessment of the reviewed plan, or nil while none
// has arrived.
func (e *Plugin) Assessment() *sdk.PolicyAssessment {
	return e.assessment
}

func (e *Plugin) Count() (int, int) {
	if e.summary == nil {
		return 0, 0
	}
	return len(e.filtered), len(e.summary.Changes)
}

// Configure applies plugin-specific options from config.
func (e *Plugin) Configure(cfg map[string]interface{}) error {
	e.cfgTargets = sdk.PlanTargets(cfg)
	return nil
}

// Init wires the plugin to its shared dependencies. Does not auto-run plan —
// the user must explicitly activate the plugin to trigger a plan.
func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	e.InitBase(deps)
	e.requestRisk = deps.RequestAssessment
	e.reset()
	return nil
}

// HandleLockCleared implements sdk.LockClearedHandler.
func (e *Plugin) HandleLockCleared(_ sdk.LockClearedEvent) tea.Cmd {
	e.lockInfo = nil
	e.reset()
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler. When only the
// pinned targets changed (same chdir + workspace), UI state is preserved and the
// cached plan summary becomes stale, unless the App pruned pins the plan does not
// change; on chdir or workspace changes the plugin fully resets.
func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return e.ReactToContext(ev, func() {
		frames.CloseActions(e.stack)
		if ev.Reason == sdk.ContextPinsPruned {
			// The plan stays current, so A applies all of it. Its changes can lie
			// outside the pins, such as a target's dependency, and the pinned-only
			// view would hide them.
			if e.pinnedOnly {
				e.showEveryChange()
			}
			return
		}
		// In pinned-only view the filtered slice is derived from the pin set,
		// so re-run the filter to drop newly-unpinned rows (and admit newly-
		// pinned ones). Flat/full view reads pins live and needs no refilter.
		if e.pinnedOnly {
			e.pinnedOnly = e.HasPins()
			e.SetFilter(e.filter)
		}
		// The host drops results requested before a pin toggle.
		e.assessing = false
		e.stale = true
		// A pin toggle invalidates any in-flight replan-then-apply: the
		// replan's plan file would be wrong for the new pin set, and firing
		// apply against it would surprise the user. The next `a` press will
		// queue a fresh replan with the latest pins.
		e.clearPendingApply()
	}, func() {
		e.pinnedOnly = false
		e.reset()
	})
}

// togglePinnedOnly turns the pinned-only view on or off. Without a pin that view
// would hide every row, so it stays off.
func (e *Plugin) togglePinnedOnly() {
	if !e.HasPins() {
		return
	}
	e.pinnedOnly = !e.pinnedOnly
	e.SetFilter(e.filter)
}

// HandlePlanInvalidated implements sdk.PlanInvalidatedHandler.
func (e *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	if e.status == sdk.StatusDone {
		// Keep results visible; Activate() will re-plan on next entry. The host
		// drops results requested before the invalidation.
		e.assessing = false
		e.stale, e.outdated = true, true
		return nil
	}
	e.reset()
	return nil
}

// Reopen returns to a plan that stayed on the return path. It assesses that plan again,
// since the risk policy may have changed, and plans only when there is no plan or the
// configuration or the state changed. A pin change alone narrows only the next plan.
func (e *Plugin) Reopen() tea.Cmd {
	if e.status == sdk.StatusDone && !e.outdated {
		return e.requestAssessment()
	}
	return e.Activate(Input{})
}

// reset clears all plugin state to initial values, except a filter the user is
// typing in: closing it would hand the next key to the App. Removes any stale
// plan artifact from disk so subsequent runs start clean.
func (e *Plugin) reset() {
	e.cancelInflight()
	e.assessment = nil
	e.rows = nil
	e.assessing = false
	e.planFile.Cleanup()
	e.planFile = sdk.PlanFile{}
	e.status = sdk.StatusIdle
	e.stale, e.outdated = false, false
	e.clearPendingApply()
	e.summary = nil
	e.jsonBytes = nil
	e.jsonChanges = 0
	e.filtered = nil
	e.tree = tree.New(nil)
	e.filterScores = nil
	e.errMsg = ""
	e.lockInfo = nil
	e.lastStream = nil
	e.streamCh = nil
	e.listPanel.ResetScroll()
	e.detail = ""
	e.detailAddr = ""
	e.detailScroll = 0
	e.detailPanel.ResetScroll()
	e.fuzzy.SetItems(nil)
	if !e.Filtering() {
		e.filter = ""
		e.stack.Clear()
	}
}

// Activate stores the typed input and returns the initial command.
func (e *Plugin) Activate(input Input) tea.Cmd {
	e.input = input
	if e.status == sdk.StatusIdle || e.status == sdk.StatusError || e.stale {
		// Re-entering after an error is a retry: a plan file that failed to
		// read must not give way to the plan cached before it.
		reread := e.status == sdk.StatusError
		e.stale, e.outdated = false, false
		e.status = sdk.StatusLoading
		e.Log.Debug("plan.start", "json", input.JSON)
		planCmd := e.runPlan(reread)
		if input.JSON {
			return tea.Batch(planCmd, e.timer.Start())
		}
		return tea.Batch(planCmd, frames.WaitForLine(e.streamCh), e.timer.Start())
	}
	if e.status == sdk.StatusDone && !input.JSON {
		return e.requestAssessment()
	}
	if e.status == sdk.StatusLoading && e.timer.Running() {
		return e.timer.Tick()
	}
	return nil
}

// Refresh re-runs the plan; a plan seeded from a file is read from it again. An
// explicit ctrl+r refresh discards any deferred apply intent — the user is
// asking for a fresh look, not a deferred apply.
func (e *Plugin) Refresh() tea.Cmd {
	e.clearPendingApply()
	return e.startReplan(true)
}

// refreshable reports whether ctrl+r has anything to refresh. A plan seeded
// from stdin is a snapshot that cannot be read again.
func (e *Plugin) refreshable() bool {
	snapshot, ok := e.Svc.(sdk.PlanSnapshotter)
	return !ok || !snapshot.PlanSnapshot()
}

// Cancel aborts any in-flight terraform operation. Also drops any deferred
// apply intent — the user's cancel must not silently fire apply once the
// in-flight replan unwinds.
func (e *Plugin) Cancel() {
	e.cancelInflight()
	e.clearPendingApply()
	e.assessing = false
	if e.status == sdk.StatusLoading {
		e.timer.Stop()
		e.status = sdk.StatusError
		e.errMsg = "cancelled"
		e.stale = true
		e.showList()
	}
}

// showList leaves the list frame as the only frame. Stack.Clear keeps the root,
// which is already a list frame, so pushing another would take two q presses to leave Plan.
func (e *Plugin) showList() {
	e.stack.Reset()
	e.stack.Push(&listFrame{plugin: e})
}

// cancelInflight aborts the current terraform plan goroutine without
// touching the deferred-apply intent. Used when starting a new plan run on
// top of an old one (the new run is the continuation, not an abort).
func (e *Plugin) cancelInflight() {
	e.run = nil
	if e.cancelFn != nil {
		e.cancelFn()
		e.cancelFn = nil
	}
}

func (e *Plugin) runPlan(reread bool) tea.Cmd {
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn, e.run = cancel, ctx

	svc := e.Svc
	var opts sdk.PlanOptions
	if e.GetCtx != nil {
		opts = e.GetCtx().PlanOptions()
	}
	// Context contributes the TUI pin selection; Input contributes the CLI
	// --target flags. Both are terraform -target values and neither can speak
	// for the other, so the plan covers the union.
	opts.Targets = mergeTargets(opts.Targets, e.input.Targets)
	opts = opts.WithDefaultTargets(e.cfgTargets)
	e.targeted = len(opts.Targets) > 0
	// Locking is a single decision, not a union: an explicit flag replaces the
	// value resolved from config, and its absence leaves that value alone.
	opts.Lock = e.input.Lock.Or(opts.Lock)
	opts.LockTimeout = e.input.LockTimeout.Or(opts.LockTimeout)
	opts.PlanFile = e.allocPlanFile()
	opts.Reread = reread

	if e.input.JSON {
		e.showList()
		return func() tea.Msg {
			data, err := svc.PlanJSON(ctx, opts)
			return planJSONMsg{Data: data, Err: err, run: ctx}
		}
	}

	lw, ch := frames.NewLineWriter()
	sf := frames.NewStreamFrame("terraform plan", ch, cancel).WithElapsed(e.timer.FormatElapsed)
	e.lastStream = sf
	e.streamCh = ch
	e.stack.Clear()
	e.stack.Push(sf)
	opts.Writer = lw

	return func() tea.Msg {
		summary, err := svc.Plan(ctx, opts)
		lw.Close()
		return PlanResultMsg{Summary: summary, Err: err, run: ctx}
	}
}

// mergeTargets appends the CLI targets missing from pinned, preserving the
// pinned order. Returns nil when both are empty so an unscoped plan carries no
// -target flags at all.
func mergeTargets(pinned, cli []string) []string {
	if len(cli) == 0 {
		return pinned
	}
	seen := make(map[string]bool, len(pinned)+len(cli))
	merged := make([]string, 0, len(pinned)+len(cli))
	for _, t := range append(append([]string{}, pinned...), cli...) {
		if seen[t] {
			continue
		}
		seen[t] = true
		merged = append(merged, t)
	}
	return merged
}

// Shutdown implements sdk.Shutdowner: the temp plan file holds variable values
// in plaintext and must not outlive the program (ADR-0020).
func (e *Plugin) Shutdown() {
	e.cancelInflight()
	e.planFile.Cleanup()
}

// allocPlanFile reserves a unique path for the plan artifact and stores it on
// the plugin so PlanCompletedEvent can hand it off to apply. The plan it
// supersedes can no longer be applied, so its temp file is removed.
func (e *Plugin) allocPlanFile() string {
	e.planFile.Cleanup()
	path := filepath.Join(os.TempDir(), fmt.Sprintf("tfui-%d-%d.tfplan", os.Getpid(), time.Now().UnixNano()))
	e.planFile = sdk.NewTempPlanFile(path)
	return path
}

// Update processes messages and returns the updated plugin.
func (e *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg.(type) {
	case frames.StreamLineMsg, frames.StreamDoneMsg:
		// The result can overtake the log and put the list on top, so the stack is no
		// way to the log frame.
		if e.lastStream == nil {
			return e, nil
		}
		_, cmd := e.lastStream.Update(msg)
		return e, cmd
	}

	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return e, e.timer.Tick()

	case planJSONMsg:
		if msg.run != nil && msg.run != e.run {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.clearPendingApply()
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			e.Log.Debug("plan.error", "error", msg.Err.Error())
			e.showList()
			return e, nil
		}
		e.jsonBytes = msg.Data
		e.showList()
		// The document still reaches stdout verbatim, but a count we cannot read
		// is not a clean plan — reporting the failure beats exiting 0 on a guess.
		changes, err := sdk.PlanJSONChangeCount(msg.Data)
		if err != nil {
			e.clearPendingApply()
			e.status = sdk.StatusError
			e.errMsg = err.Error()
			e.Log.Debug("plan.error", "error", err.Error(), "json", true)
			return e, nil
		}
		e.status = sdk.StatusDone
		e.jsonChanges = changes
		e.Log.Debug("plan.complete", "bytes", len(msg.Data), "changes", changes, "json", true)
		return e, nil

	case PlanResultMsg:
		if msg.run != nil && msg.run != e.run {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.clearPendingApply()
			e.status = sdk.StatusError
			// startReplan cleared stale, but no plan file was written: the next
			// apply request must plan again, not hand Apply the missing file.
			e.stale = true
			e.errMsg = msg.Err.Error()
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			e.Log.Debug("plan.error", "error", msg.Err.Error())
			e.showList()
			if e.lockInfo != nil {
				return e, func() tea.Msg { return sdk.LockDetectedEvent{Lock: e.lockInfo} }
			}
			return e, nil
		} else {
			e.status = sdk.StatusDone
			e.summary = msg.Summary
			e.assessment = nil
			e.rows = nil
			if msg.Summary != nil {
				e.targeted = e.targeted && !e.summary.Preseeded
				e.SetFilter(e.filter)
			}
			// Pop the StreamFrame and restore the list frame so the tree is shown.
			e.showList()

			changes := 0
			if msg.Summary != nil {
				changes = len(msg.Summary.Changes)
			}
			e.Log.Debug("plan.complete", "changes", changes)
			cmds := []tea.Cmd{}
			planFilePath := e.planFile.Path()
			assess := e.requestAssessment()
			if msg.Summary != nil {
				// Plan is busy for the whole run, so no Context change lands
				// before its result: the active Context is the one it planned.
				planned := e.GetCtx()
				e.reviewed = e.pending
				run := e.reviewed
				cmds = append(cmds,
					func() tea.Msg {
						return sdk.PlanCompletedEvent{
							Context:       planned,
							Request:       run,
							Summary:       msg.Summary,
							ResourceCount: changes,
							PlanFile:      planFilePath,
						}
					},
				)
			}
			cmds = append(cmds, assess, func() tea.Msg { return sdk.StateRefreshedEvent{} })

			// Fire the deferred apply only when the replan produced changes. If
			// it ended up clean, there is nothing to apply.
			if e.pendingApply && msg.Summary != nil && !msg.Summary.Empty() && planFilePath != "" {
				req := e.applyRequest(planFilePath, false)
				cmds = append(cmds, func() tea.Msg { return req })
			}
			e.clearPendingApply()
			return e, tea.Batch(cmds...)
		}
	}
	return e, nil
}

// --- Navigation ---

// position is the cursor's place among the resource rows and the outputs after them.
func (e *Plugin) position() int {
	if e.outputCursor > 0 {
		return e.tree.VisibleCount() + e.outputCursor - 1
	}
	return e.tree.Cursor()
}

// Move moves the cursor through the resource rows and the outputs after them, or scrolls
// inside a row that wraps taller than the view.
func (e *Plugin) Move(m ui.Move) {
	e.moveTo(e.listPanel.Move(m, e.position(), e.itemCount(), e.blocks))
}

func (e *Plugin) itemCount() int { return e.tree.VisibleCount() + len(e.listedOutputs()) }

// moveTo puts the cursor on the item at pos. While it is on an output, the tree's cursor
// rests on the last resource row.
func (e *Plugin) moveTo(pos int) {
	resources, outputs := e.tree.VisibleCount(), len(e.listedOutputs())
	e.tree.MoveTo(pos)
	e.outputCursor = min(outputs, max(0, pos-resources+1))
}

// scrollDetail moves the detail view; renderDetail stops it at the last full screen.
func (e *Plugin) scrollDetail(m ui.Move) {
	e.detailScroll = e.detailPanel.ScrollText(m, e.detailScroll, strings.Count(e.detail, "\n")+1)
}

func (e *Plugin) navigate(dir int) {
	step := ui.MoveUp
	if dir > 0 {
		step = ui.MoveDown
	}
	e.moveTo(step.Apply(e.position(), e.itemCount(), 1))
}

func (e *Plugin) panListRight() {
	e.listPanel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
}

func (e *Plugin) panListLeft() {
	e.listPanel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
}

func (e *Plugin) panDetailRight() {
	e.detailPanel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
}

func (e *Plugin) panDetailLeft() {
	e.detailPanel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
}

// --- Filter ---

func (e *Plugin) sourceChanges() []sdk.PlanChange {
	if e.summary == nil {
		return nil
	}
	if !e.pinnedOnly {
		return e.summary.Changes
	}
	var result []sdk.PlanChange
	for _, c := range e.summary.Changes {
		if e.IsPinned(c.Resource.Address) {
			result = append(result, c)
		}
	}
	return result
}

// showEveryChange leaves the pinned-only view, drops the filter and expands the
// tree, so no change stays behind a collapsed group. A filter the user is typing
// in stays, over every change.
func (e *Plugin) showEveryChange() {
	e.pinnedOnly = false
	e.dropFilterAndExpand()
}

// dropFilterAndExpand gives every change its own row, or every pinned change in
// the pinned-only view.
func (e *Plugin) dropFilterAndExpand() {
	if !e.Filtering() {
		e.filter = ""
	}
	e.SetFilter(e.filter)
	if e.treeMode {
		e.tree.ExpandAll()
	}
}

// listHidesChanges reports whether the list leaves out a change of the plan. The
// list only ever drops changes, so counting covers every filter, whatever its rule.
func (e *Plugin) listHidesChanges() bool {
	return len(e.filtered) < len(e.summary.Changes)
}

func (e *Plugin) SetFilter(filter string) {
	e.filter = filter
	source := e.sourceChanges()
	if filter == "" {
		e.filtered = source
		e.filterScores = nil
		e.rebuildTree()
		e.Log.Debug("plan.filter", "results", len(source))
		return
	}

	if isActionFilter(filter) {
		e.filtered = changesWithSymbol(source, filter)
		e.filterScores = nil
		e.rebuildTree()
		e.Log.Debug("plan.filter", "results", len(e.filtered))
		return
	}

	e.fuzzy.SetItems(source)
	e.fuzzy.SetQuery(filter)
	if e.treeMode {
		e.filtered = e.fuzzy.OriginalOrder()
	} else {
		e.filtered = e.fuzzy.Results()
	}

	e.filterScores = make(map[string]int)
	ordered := e.fuzzy.OriginalOrder()
	for i, c := range ordered {
		e.filterScores[c.Resource.Address] = e.fuzzy.ScoreAt(i)
	}

	e.rebuildTree()
	e.Log.Debug("plan.filter", "results", len(e.filtered))
}

// isActionFilter reports whether the whole filter text is an action symbol.
// "-/+" keeps both replace variants (delete-then-create and create-then-delete),
// which plainActionSymbol groups under one symbol.
func isActionFilter(filter string) bool {
	switch filter {
	case "+", "~", "-", "-/+", ".", "~.", "+.":
		return true
	}
	return false
}

func changesWithSymbol(changes []sdk.PlanChange, symbol string) []sdk.PlanChange {
	var result []sdk.PlanChange
	for _, c := range changes {
		if plainActionSymbol(c.Action) == symbol {
			result = append(result, c)
		}
	}
	return result
}

// --- Tree ---

func (e *Plugin) rebuildTree() {
	items := make([]tree.Item, len(e.filtered))
	for i, c := range e.filtered {
		items[i] = changeItem{change: c}
	}
	e.listOffset = 0
	e.listPanel.ResetItemScroll()
	if e.treeMode {
		e.tree = tree.New(items)
	} else {
		e.tree = tree.New(items, tree.WithSplitFunc(func(addr string) []string {
			return []string{addr}
		}), tree.WithPreserveOrder())
	}
	if e.treeMode && e.filter != "" {
		e.tree.ExpandAll()
	}
	e.outputCursor = e.firstOutputCursor()
}

// --- Selection ---

func (e *Plugin) SelectedChange() *sdk.PlanChange {
	if e.outputCursor > 0 {
		return nil
	}
	item := e.tree.CursorItem()
	if item != nil {
		c := item.(changeItem).change
		return &c
	}
	return nil
}

func (e *Plugin) CursorNode() *tree.Node {
	if e.outputCursor > 0 {
		return nil
	}
	return e.tree.CursorNode()
}

// --- Pins ---
//
// Pins are owned by the immutable Context. The plugin emits a request to the
// App and the next ContextChangedEvent (with OnlyPinsChanged=true) brings
// back the new pinned set. We do NOT mutate any local pin state in place —
// that's exactly the bug class ADR-0018 closes.

func (e *Plugin) togglePin(addresses ...string) tea.Cmd {
	e.Log.Debug("plan.pin.toggle.request", "addresses", addresses)
	return e.PinFn(addresses...)
}

func (e *Plugin) clearAllPins() tea.Cmd {
	if e.pinnedOnly {
		e.pinnedOnly = false
		e.SetFilter(e.filter)
	}
	e.Log.Debug("plan.pin.clear-all.request")
	return e.ClearPinsFn()
}

// --- Detail ---

func (e *Plugin) inspectSelected() tea.Cmd {
	change := e.SelectedChange()
	if change == nil {
		return nil
	}
	e.detail = e.buildInspectContent(change)
	e.detailAddr, e.detailDeposed = change.Resource.Address, change.Resource.Deposed
	e.detailScroll = 0
	e.detailPanel.ResetScroll()
	if e.Filtering() {
		e.stack.Pop()
	}
	e.stack.Push(&detailFrame{plugin: e})
	return nil
}

func (e *Plugin) buildInspectContent(change *sdk.PlanChange) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Action:   %s %s\n", sdk.ActionSymbol(change.Action), string(change.Action))
	fmt.Fprintf(&b, "Address:  %s\n", change.Resource.Address)
	if change.Resource.Module != "" {
		fmt.Fprintf(&b, "Module:   %s\n", change.Resource.Module)
	}
	fmt.Fprintf(&b, "Type:     %s\n", change.Resource.Type)
	fmt.Fprintf(&b, "Provider: %s\n", change.Resource.ProviderName)
	if change.Action == sdk.ActionForget {
		b.WriteString("Effect:   will no longer be managed by Terraform, but will not be destroyed\n")
	}
	if change.PreviousAddress != "" {
		fmt.Fprintf(&b, "Moved:    from %s\n", change.PreviousAddress)
	}
	if change.ImportID != "" {
		fmt.Fprintf(&b, "Import:   from %s\n", change.ImportID)
	}

	if level, diagnostic := e.riskCell(*change); diagnostic != "" {
		fmt.Fprintf(&b, "risk unavailable: %s\n", diagnostic)
	} else if level != sdk.RiskNone {
		fmt.Fprintf(&b, "Risk:     %s\n", sdk.RiskBadge(level))
	}
	if change.IsPhantom {
		b.WriteString("Phantom:  yes (no real change detected)\n")
	}

	if len(change.AttributeDiffs) > 0 {
		b.WriteString("\nAttributes:\n")
		b.WriteString(sdk.RenderAttributeDiffs(change.AttributeDiffs))
	}

	if e.assessment != nil {
		if row, ok := e.rows[change.Resource.InstanceKey()]; ok {
			for _, reason := range row.Reasons {
				fmt.Fprintf(&b, "\n%s\n", reason.Message)
			}
		}
	}
	return b.String()
}

// --- View ---

// listOnTop reports whether the list, with or without its filter, is the view on
// screen instead of a frame that covers it.
func (e *Plugin) listOnTop() bool {
	top := e.stack.Peek()
	return top == nil || top.ID() == "list" || top.ID() == "filter"
}

func (e *Plugin) View(width, height int) string {
	e.viewWidth = width

	if !e.listOnTop() {
		return e.stack.Peek().View(width, height)
	}

	switch e.status {
	case sdk.StatusIdle:
		return e.openFilterLine(width) + sdk.StyleFaintItalic.Render("Ready to plan.")

	case sdk.StatusLoading:
		return sdk.StyleFaintItalic.Render("Running terraform plan... " + e.timer.FormatElapsed())

	case sdk.StatusError:
		if e.lockInfo != nil {
			actions := []ui.ActionChip{{Key: "u", Label: "force-unlock"}}
			return sdk.FormatLockInfo(e.lockInfo) + ui.RenderActionsBar(actions, width)
		}
		return sdk.StyleError.Render("Error: " + e.errMsg)

	case sdk.StatusDone:
		return ui.ClipHeight(e.renderResults(width, height), height)

	default:
		return ""
	}
}

func (e *Plugin) CursorPosition() (int, int) {
	if e.status != sdk.StatusDone || !e.listOnTop() || e.summary == nil || e.summary.Empty() {
		return 0, 0
	}
	return e.position() + 1, e.itemCount()
}

// listActions are the actions of the list. An open filter has none: it takes their
// keys as text.
func (e *Plugin) listActions() []ui.ActionChip {
	if e.Filtering() {
		return nil
	}
	var chips []ui.ActionChip
	if e.outputCursor == 0 {
		chips = append(chips,
			ui.ActionChip{Key: "e", Label: "edit"},
			ui.ActionChip{Key: "t", Label: "taint"},
			ui.ActionChip{Key: "T", Label: "untaint"},
		)
	}
	chips = append(chips,
		ui.ActionChip{Key: "a", Label: "apply"},
		ui.ActionChip{Key: "A", Label: "auto-apply"},
	)
	if e.PinnedCount() > 0 {
		chips = append(chips, ui.ActionChip{Key: "!", Label: "batch"})
	}
	return chips
}

// openFilterLine renders the filter's input while it takes the keys, else "".
func (e *Plugin) openFilterLine(width int) string {
	if !e.Filtering() {
		return ""
	}
	after := "█"
	if e.pinnedOnly {
		after += " " + sdk.StyleSuccess.Render("[pinned]")
	}
	return ui.FitLine(sdk.StyleKey.Render("/ "), e.filter, after, width) + "\n\n"
}

func (e *Plugin) renderResults(width, height int) string {
	if e.summary == nil || e.summary.Empty() {
		verdict := "No changes. Infrastructure is up-to-date."
		if e.targeted {
			verdict = "No changes to the targeted resources. Other resources may have changes."
		}
		content := sdk.StyleSuccess.Render(verdict)
		if e.assessing || e.assessmentDiagnostic() != "" {
			content += "\n" + e.renderOverallRisk()
		}
		return content
	}

	filterLine := e.openFilterLine(width)
	if !e.Filtering() && (e.filter != "" || e.pinnedOnly) {
		var before, after string
		if e.filter != "" {
			before = sdk.StyleKey.Render("ᗊ: ")
		}
		if e.pinnedOnly {
			after = " " + sdk.StyleSuccess.Render("[pinned]")
		}
		filterLine = strings.TrimPrefix(ui.FitLine(before, e.filter, after, width), " ") + "\n\n"
	}

	if e.noMatches() && len(e.listedOutputs()) == 0 {
		noChanges := sdk.StyleFaintItalic.Render("No matching changes.") + e.targetedLabel()
		if e.assessing || e.assessmentDiagnostic() != "" {
			noChanges += "\n" + e.renderOverallRisk()
		}
		return filterLine + noChanges
	}

	var rows []string
	if e.treeMode {
		rows = e.tree.RenderRows(tree.RenderOpts{
			RenderLeaf: func(node *tree.Node, pinned bool) string {
				return e.formatChange(node.Label, node.Item.(changeItem).change)
			},
			RenderBranch: func(node *tree.Node, pinned bool) string {
				indicator := "▶"
				if node.Expanded {
					indicator = "▼"
				}
				path := sdk.StyleKey.Render(node.Label)
				count := sdk.StyleFaint.Render(fmt.Sprintf(" (%d)", node.Count))
				return fmt.Sprintf("%s %s%s", indicator, path, count)
			},
			PinIndicators: &tree.PinIndicators{
				None:    "[ ] ",
				Full:    sdk.StyleSuccess.Render("[*] "),
				Partial: sdk.StyleUpdate.Render("[-] "),
			},
			Pinned: e.PinnedLookup(),
		})
	} else {
		rows = e.buildFlatRows()
	}

	if e.noMatches() {
		rows = append(rows, sdk.StyleFaintItalic.Render("No matching changes."))
	}
	rows = e.appendOutputRows(rows)
	e.blocks = e.itemBlocks(len(rows))
	cursor := e.blocks[e.position()]

	// The window scrolls only to the cursor's row: bring back what is above it, the first
	// output's heading or, for the first item, the top of the list.
	if e.position() == 0 {
		e.listOffset = 0
	}
	e.listOffset = min(e.listOffset, cursor.Start)

	var header []string
	if filterLine != "" {
		header = []string{strings.TrimRight(filterLine, "\n")}
	}
	footer := wrapFooter(width, e.summary.SummaryLine()+e.targetedLabel(), e.renderOverallRisk())
	layout := layoutPane(height, header, footer, barRows(e.listActions(), width))
	content, offset := e.listPanel.RenderWindow(ui.RenderWindowParams{
		Rows:         rows,
		Width:        width,
		Height:       layout.bodyRows,
		Cursor:       cursor.End - 1,
		ScrollOffset: e.listOffset,
	})
	e.listOffset = offset
	return layout.render(content)
}

// targetedLabel marks a plan that covers only its targets; for any other plan it
// is empty.
func (e *Plugin) targetedLabel() string {
	if !e.targeted {
		return ""
	}
	return " " + sdk.StyleUpdate.Render("[targeted]")
}

func (e *Plugin) buildFlatRows() []string {
	rows := make([]string, 0, len(e.filtered))
	for _, change := range e.filtered {
		pinMark := "[ ] "
		if e.IsPinned(change.Resource.Address) {
			pinMark = sdk.StyleSuccess.Render("[*] ")
		}
		rows = append(rows, e.formatChangeRow(pinMark, change))
	}
	return rows
}

func (e *Plugin) formatChangeRow(pinMark string, change sdk.PlanChange) string {
	return pinMark + e.formatChange(change.Resource.Address, change)
}

// formatChange is a change's row after its pin marker. The note is last because it
// can be wider than the pane, which cuts the end of the row.
func (e *Plugin) formatChange(label string, change sdk.PlanChange) string {
	row := sdk.ActionSymbol(change.Action) + " " + label
	if risk := e.riskBadge(change); risk != "" {
		row += " " + risk
	}
	if change.IsPhantom {
		row += " " + sdk.StylePhantom.Render("(phantom)")
	}
	if note := change.Note(); note != "" {
		row += " " + sdk.StyleFaint.Render("("+note+")")
	}
	return row
}

func (e *Plugin) detailActions() []ui.ActionChip {
	return []ui.ActionChip{
		{Key: "e", Label: "edit"},
	}
}

func (e *Plugin) renderDetail(width, height int) string {
	e.viewWidth = width
	layout := layoutPane(height, []string{e.detailAddr}, nil, barRows(e.detailActions(), width))

	detail, top, last := e.detailPanel.RenderText(strings.Split(e.detail, "\n"), width, layout.bodyRows, e.detailScroll)
	e.detailScroll = top

	indicators := ""
	if e.IsPinned(e.detailAddr) {
		indicators = " " + sdk.StyleSuccess.Render("[pinned]")
	}
	if last > 0 {
		indicators += sdk.StyleFaint.Render(fmt.Sprintf(" [%d/%d]", top+1, last+1))
	}
	layout.header[0] = sdk.StyleKey.Render(ui.FitLine("", e.detailAddr, "", width-ansi.StringWidth(indicators))) + indicators
	return layout.render(detail)
}

func (e *Plugin) renderOverallRisk() string {
	if e.assessing {
		return sdk.StyleFaintItalic.Render("Loading risk assessment...")
	}
	if diagnostic := e.assessmentDiagnostic(); diagnostic != "" {
		return sdk.StyleError.Render("risk unavailable: " + string(diagnostic))
	}
	if e.summary == nil || len(e.summary.Changes) == 0 {
		return ""
	}
	switch e.overallRisk() {
	case sdk.RiskCritical:
		return sdk.StyleRiskCritical.Render("Overall risk: CRITICAL")
	case sdk.RiskHigh:
		return sdk.StyleRiskHigh.Render("Overall risk: HIGH")
	case sdk.RiskMedium:
		return sdk.StyleRiskMedium.Render("Overall risk: medium")
	case sdk.RiskLow:
		return sdk.StyleRiskLow.Render("Overall risk: low")
	default:
		return ""
	}
}

// ApplyRequestMsg signals the app to apply the plan artifact produced by the
// most recent plan run. PlanFile is the path to the saved plan; AutoApprove
// short-circuits the confirmation prompt when true. Lock and LockTimeout are
// the per-run overrides the plan ran with, so the apply locks state the same way.
// Request identifies the plan run as its PlanCompletedEvent did: the App starts
// no Apply once that plan is no longer current, which a pin change other than the
// plan's own unpin, a plan invalidation or a newer plan completion causes.
// Plan, Risk and Targeted are what the confirmation shows of the reviewed plan:
// its summary, its risk as one rendered line and whether it covers only its targets.
type ApplyRequestMsg struct {
	PlanFile    string
	Request     sdk.AssessmentID
	AutoApprove bool
	Lock        sdk.LockMode
	LockTimeout sdk.LockTimeout
	Plan        *sdk.PlanSummary
	Risk        string
	Targeted    bool
}

func (e *Plugin) applyRequest(planFile string, autoApprove bool) ApplyRequestMsg {
	risk := e.renderOverallRisk()
	if e.assessing {
		// The confirmation keeps the risk it opens with, so it must not say one is on its way.
		risk = sdk.StyleFaintItalic.Render("Risk not assessed yet")
	}
	return ApplyRequestMsg{
		PlanFile:    planFile,
		Request:     e.reviewed,
		AutoApprove: autoApprove,
		Lock:        e.input.Lock,
		LockTimeout: e.input.LockTimeout,
		Plan:        e.summary,
		Risk:        risk,
		Targeted:    e.targeted,
	}
}

// Stdout produces stdout content for standalone/CI mode.
//
// JSON mode is a passthrough: returns the raw `terraform show -json`
// bytes captured during the plan run. The schema is terraform's, not
// tfui's. Human-readable mode renders a brief tree summary derived
// from the parsed PlanSummary.
func (e *Plugin) Stdout() ([]byte, error) {
	if e.input.JSON {
		return e.jsonBytes, nil
	}
	if e.summary == nil {
		return nil, nil
	}

	var b strings.Builder
	for _, change := range e.summary.Mutations() {
		sym := plainActionSymbol(change.Action)
		fmt.Fprintf(&b, "%s %s\n", sym, change.Resource.Address)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Plan: %d to add, %d to change, %d to destroy.\n",
		e.summary.ToCreate, e.summary.ToUpdate+e.summary.ToReplace, e.summary.ToDelete)
	if risk := e.overallRisk(); e.assessmentDiagnostic() == "" && risk > sdk.RiskNone {
		fmt.Fprintf(&b, "Risk: %s\n", risk)
	}
	return []byte(b.String()), nil
}

// Stderr reports policy availability separately from successful Plan output;
// Terraform planning failures retain their own diagnostic.
func (e *Plugin) Stderr() []byte {
	if e.status != sdk.StatusError {
		if diagnostic := e.assessmentDiagnostic(); e.status == sdk.StatusDone && !e.input.JSON && diagnostic != "" {
			return []byte("risk unavailable: " + sdk.DiagnosticError{Code: diagnostic, Hint: e.riskHint}.Error() + "\n")
		}
		return nil
	}
	return []byte(e.errMsg + "\n")
}

// ExitCode returns 1 when the plan run failed, 2 when the plan has changes,
// 0 when clean. JSON passthrough mode has no parsed summary and counts changes
// from the document itself, so both output modes answer alike.
func (e *Plugin) ExitCode() int {
	if e.status == sdk.StatusError {
		return 1
	}
	if e.input.JSON {
		if e.jsonChanges > 0 {
			return 2
		}
		return 0
	}
	if e.summary != nil && !e.summary.Empty() {
		return 2
	}
	return 0
}

func plainActionSymbol(action sdk.Action) string {
	switch action {
	case sdk.ActionCreate:
		return "+"
	case sdk.ActionUpdate:
		return "~"
	case sdk.ActionDelete:
		return "-"
	case sdk.ActionDeleteThenCreate, sdk.ActionCreateThenDelete:
		return "-/+"
	case sdk.ActionRead:
		return "<="
	case sdk.ActionForget:
		return "."
	case sdk.ActionMove:
		return "~."
	case sdk.ActionImport:
		return "+."
	default:
		return " "
	}
}

// requestApply emits ApplyRequestMsg directly when the plan artifact is fresh.
// If the plugin is stale (the user changed pins since the last plan, or it was
// invalidated by a state-mutating op), it instead replans first and defers
// the apply until the replan succeeds — Plan owns all planning (CONTEXT.md,
// ADR-0019). requestAutoApply replans the same way but drops the apply, so the
// user reviews the new plan first. Either request on a fresh plan only shows the
// changes the list hides, if any: apply runs all of them, and its confirmation
// lists only those it destroys or replaces, at most 10.
func (e *Plugin) requestApply() tea.Cmd {
	return e.applyOrReplan(false)
}

func (e *Plugin) requestAutoApply() tea.Cmd {
	return e.applyOrReplan(true)
}

// offersApply reports whether the user can ask to apply: the latest run finished
// and its plan has changes.
func (e *Plugin) offersApply() bool {
	return e.status == sdk.StatusDone && e.summary != nil && !e.summary.Empty()
}

// canApplySavedPlan reports whether an apply request runs the saved plan file
// instead of planning again.
func (e *Plugin) canApplySavedPlan() bool {
	return !e.stale && !e.planFile.IsZero()
}

func (e *Plugin) applyOrReplan(autoApprove bool) tea.Cmd {
	if e.canApplySavedPlan() {
		if e.listHidesChanges() {
			e.Log.Debug("plan.apply.show_hidden")
			e.showEveryChange()
			return nil
		}
		path := e.planFile.Path()
		req := e.applyRequest(path, autoApprove)
		return func() tea.Msg { return req }
	}
	if autoApprove {
		// The replan shows a plan the user has not reviewed: auto-approve ends
		// here and a fresh A on the new plan applies it.
		e.Log.Debug("plan.autoapply.replan")
		return e.startReplan(false)
	}
	e.pendingApply = true
	e.Log.Debug("plan.apply.deferred")
	return e.startReplan(false)
}

// startReplan kicks off a fresh terraform plan, mirroring Refresh's reset
// behavior so the StreamFrame appears the same way as an explicit ctrl+r
// replan. Used both by Refresh and by the implicit replan-before-apply path;
// only Refresh sets reread.
func (e *Plugin) startReplan(reread bool) tea.Cmd {
	e.stale, e.outdated = false, false
	e.status = sdk.StatusLoading
	e.assessment = nil
	e.rows = nil
	e.assessing = false
	e.summary = nil
	e.filtered = nil
	e.errMsg = ""
	e.lockInfo = nil
	e.filter = ""
	e.filterScores = nil
	e.tree = tree.New(nil)
	e.listPanel.ResetScroll()
	e.detail = ""
	e.detailAddr = ""
	e.fuzzy.SetItems(nil)
	planCmd := e.runPlan(reread)
	return tea.Batch(planCmd, frames.WaitForLine(e.streamCh), e.timer.Start())
}

// clearPendingApply drops any deferred apply intent. Called whenever the user
// cancels a replan or the plan errors — an aborted replan must never silently
// fire apply later.
func (e *Plugin) clearPendingApply() {
	e.pendingApply = false
}
