package plan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/browser"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// Input is the typed input port for the plan plugin, populated from the CLI
// flags. It holds for every plan of the session until the Context switches,
// which ends everything but JSON: the output format belongs to the process.
type Input struct {
	// Targets bind to the cmd-side --target flag. When non-empty, the plugin
	// scopes the plan to these resources via PlanOptions.Targets.
	Targets []string
	// Mode and Replace bind to the cmd-side -destroy, -refresh-only, -refresh and
	// -replace flags.
	Mode    Mode
	Replace []string
	// JSON, when true, returns the raw bytes from `terraform show -json
	// <planfile>` via Stdout. The TUI shows the same plan and does not apply it.
	JSON bool
}

const (
	erroredRefusal = "terraform cannot apply a plan that failed"
)

// PlanResultMsg is sent when the plan operation completes.
type PlanResultMsg struct {
	Summary *sdk.PlanSummary
	Err     error
	// run identifies the plan run, so a late result of a run the plugin
	// cancelled or superseded is dropped.
	run context.Context
}

// planJSONMsg carries the raw bytes captured from terraform show -json and the
// summary parsed from them. Bytes that cannot be parsed come with an Err.
type planJSONMsg struct {
	Summary *sdk.PlanSummary
	Data    []byte
	Err     error
	// run identifies the plan run, as PlanResultMsg.run does.
	run context.Context
}

// Plugin implements the plan review feature.
type Plugin struct {
	sdk.PluginBase
	stack         *sdk.Stack
	timer         ui.Timer
	status        sdk.Status
	summary       *sdk.PlanSummary
	list          *browser.Browser[sdk.PlanChange]
	detail        *browser.Detail
	detailDeposed string
	errMsg        string
	assessment    *sdk.PolicyAssessment
	rows          sdk.AssessmentRows
	assessedRisk  sdk.RiskLevel
	assessing     bool
	riskHint      string
	requestRisk   func(*sdk.PlanSummary) (sdk.AssessmentID, tea.Cmd)
	planCurrent   func(run sdk.AssessmentID) bool
	pending       sdk.AssessmentID
	lockInfo      *sdk.StateLock
	outdated      bool // a PlanInvalidatedEvent came, so the shown changes describe an older configuration or state; Reopen reads it, and Activate in JSON mode
	cancelFn      context.CancelFunc
	run           context.Context     // the plan run whose result the plugin awaits
	lastStream    *frames.StreamFrame // retained for L key re-display after success
	streamCh      <-chan string       // stored so callers can batch WaitForLine separately
	planFile      sdk.PlanFile        // plan artifact produced by the most recent run
	ran           Mode                // the mode of the run that planFile belongs to; the input's is that of the next run
	keyMode       *Mode               // chosen with the key, over the flags' mode in input; nil without a choice
	loaded        bool                // a run in this Context showed a plan loaded with -plan, so a failed one tried to read it
	targeted      bool                // the latest plan is targeted, which the pins may not show
	reviewed      sdk.AssessmentID    // identifies planFile's plan to the App, as PlanCompletedEvent.Request; zero until a run finishes with a summary
	replanned     bool                // the latest run answers an apply request, and no request followed; only reviewNotice reads it
	input         Input               // typed input from cmd/tfui or app.go's typed dispatch
	jsonBytes     []byte              // captured raw bytes from svc.PlanJSON when input.JSON
}

// New creates a new plan plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("plan", "Plan", "Review terraform plan changes"),
		stack:      sdk.NewStack(),
	}
	p.Svc = svc
	p.list = browser.New(browser.Options[sdk.PlanChange]{
		Plugin:   &p.PluginBase,
		Stack:    p.stack,
		Address:  func(c sdk.PlanChange) string { return c.Resource.Address },
		Row:      p.renderRow,
		Inspect:  p.inspectSelected,
		Match:    matchAction,
		Withheld: p.withheldHints,
	})
	p.detail = browser.NewDetail(&p.PluginBase)
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (e *Plugin) Ready() bool        { return e.status == sdk.StatusDone && !e.assessing }
func (e *Plugin) Status() sdk.Status { return e.status }
func (e *Plugin) Busy() bool         { return e.status == sdk.StatusLoading }
func (e *Plugin) Stack() *sdk.Stack  { return e.stack }
func (e *Plugin) Filter() string     { return e.list.Filter() }

// Filtering reports whether the filter takes the keys.
func (e *Plugin) Filtering() bool { return e.list.Filtering() }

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
	return len(e.list.Shown()), len(e.summary.Changes)
}

// Configure accepts no options.
func (e *Plugin) Configure(map[string]interface{}) error { return nil }

// Init wires the plugin to its shared dependencies. Does not auto-run plan —
// the user must explicitly activate the plugin to trigger a plan.
func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	e.InitBase(deps)
	e.requestRisk = deps.RequestAssessment
	e.planCurrent = deps.PlanCurrent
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
// pinned targets changed (same chdir + workspace), UI state is preserved; on chdir
// or workspace changes the plugin fully resets.
func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return e.ReactToContext(ev, func() {
		e.endUntargetedDestroy()
		frames.CloseActions(e.stack)
		if ev.Reason == sdk.ContextPinsPruned {
			// The plan stays current, so A applies all of it. Its changes can lie
			// outside the pins, such as a target's dependency, and the pinned-only
			// view would hide them.
			if e.list.PinnedOnly() {
				e.showEveryChange()
			}
			return
		}
		e.list.PinsChanged()
		// The host drops results requested before a pin toggle.
		e.assessing = false
	}, func() {
		e.list.LeavePinnedOnly()
		e.reset()
		// The flags' addresses mean the Context they were given for.
		e.input = Input{JSON: e.input.JSON}
		e.keyMode, e.loaded = nil, false
	})
}

// HandlePlanInvalidated implements sdk.PlanInvalidatedHandler. It ends the mode chosen
// with the key, so that a destroy the user asked for once is not planned again.
func (e *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	e.keyMode = nil
	frames.CloseActions(e.stack)
	if e.status == sdk.StatusDone {
		// Keep results visible; Activate() will re-plan on next entry. The host
		// drops results requested before the invalidation.
		e.assessing = false
		e.setAssessment(nil)
		e.outdated = true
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
	e.ran = Mode{}
	e.reviewed = 0
	e.status = sdk.StatusIdle
	e.outdated = false
	e.summary = nil
	e.jsonBytes = nil
	e.errMsg = ""
	e.lockInfo = nil
	e.lastStream = nil
	e.streamCh = nil
	e.detail.Close()
	e.list.ResetScroll()
	e.list.Clear()
	if !e.Filtering() {
		e.stack.Clear()
	}
}

// Activate stores the typed input and returns the initial command. The App and
// Reopen re-enter Plan with the zero Input, which carries no command line and so
// keeps the session's.
func (e *Plugin) Activate(input Input) tea.Cmd {
	// IsZero covers the fields Input gains later.
	if !reflect.ValueOf(input).IsZero() {
		e.input = input
	}
	if e.status == sdk.StatusIdle || e.status == sdk.StatusError || e.holdsStalePlan() {
		// Re-entering after an error is a retry: a plan file that failed to
		// read must not give way to the plan cached before it.
		reread := e.status == sdk.StatusError
		e.status = sdk.StatusLoading
		e.Log.Debug("plan.start", "json", e.input.JSON)
		planCmd := e.runPlan(reread)
		if e.input.JSON {
			return tea.Batch(planCmd, e.timer.Start())
		}
		return tea.Batch(planCmd, frames.WaitForLine(e.streamCh), e.timer.Start())
	}
	if e.status == sdk.StatusDone {
		return e.requestAssessment()
	}
	if e.status == sdk.StatusLoading && e.timer.Running() {
		return e.timer.Tick()
	}
	return nil
}

// Refresh re-runs the plan; a plan seeded from a file is read from it again.
func (e *Plugin) Refresh() tea.Cmd {
	return e.startReplan(true)
}

// refreshable reports whether ctrl+r has anything to refresh. A plan seeded
// from stdin is a snapshot that cannot be read again.
func (e *Plugin) refreshable() bool {
	snapshot, ok := e.Svc.(sdk.PlanSnapshotter)
	return !ok || !snapshot.PlanSnapshot()
}

// Cancel aborts any in-flight terraform operation.
func (e *Plugin) Cancel() {
	e.cancelInflight()
	e.assessing = false
	if e.status == sdk.StatusLoading {
		e.timer.Stop()
		e.status = sdk.StatusError
		e.errMsg = "cancelled"
		e.showList()
	}
}

// showList leaves the list frame as the only frame. Stack.Clear keeps the root,
// which is already a list frame, so pushing another would take two q presses to leave Plan.
func (e *Plugin) showList() {
	e.stack.Reset()
	e.stack.Push(&listFrame{plugin: e})
}

// cancelInflight aborts the current terraform plan goroutine and leaves the
// plugin's status alone, unlike Cancel.
func (e *Plugin) cancelInflight() {
	e.run = nil
	if e.cancelFn != nil {
		e.cancelFn()
		e.cancelFn = nil
	}
}

// ShowRun puts the log of the running plan on top, where `q` may have closed it.
func (e *Plugin) ShowRun() {
	if e.stack.Peek() == e.lastStream {
		return
	}
	e.stack.Clear()
	e.stack.Push(e.lastStream)
}

func (e *Plugin) runPlan(reread bool) tea.Cmd {
	e.cancelInflight()
	e.reviewed = 0
	e.jsonBytes = nil
	e.outdated, e.replanned = false, false
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn, e.run = cancel, ctx

	svc := e.Svc
	var opts sdk.PlanOptions
	if e.GetCtx != nil {
		opts = e.GetCtx().PlanOptions()
	}
	mode := e.nextMode()
	opts.Targets = e.targetsIn(mode)
	e.targeted = len(opts.Targets) > 0 && !e.readsLoadedPlan()
	opts.PlanFile = e.allocPlanFile(mode)
	opts.Destroy, opts.Refresh = e.ran.Destroy, e.ran.Refresh
	opts.Replace = e.input.Replace
	opts.Reread = reread

	if e.input.JSON {
		e.showList()
		return func() tea.Msg {
			summary, data, err := svc.PlanJSON(ctx, opts)
			return planJSONMsg{Summary: summary, Data: data, Err: err, run: ctx}
		}
	}

	lw, ch := frames.NewLineWriter()
	sf := frames.NewStreamFrame(e.ran.runTitle(), ch, cancel).WithElapsed(e.timer.FormatElapsed)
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
// supersedes can no longer be applied, so its temp file is removed. The mode of the
// run is set here too, so that it never describes another run's file.
func (e *Plugin) allocPlanFile(mode Mode) string {
	e.planFile.Cleanup()
	path := filepath.Join(os.TempDir(), fmt.Sprintf("tfui-%d-%d.tfplan", os.Getpid(), time.Now().UnixNano()))
	e.planFile = sdk.NewTempPlanFile(path)
	e.ran = mode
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
		// Terraform's document reaches stdout also when it cannot be parsed.
		e.jsonBytes = msg.Data
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			e.Log.Debug("plan.error", "error", msg.Err.Error(), "json", true)
			e.showList()
			return e, nil
		}
		e.showPlan(msg.Summary)
		e.Log.Debug("plan.complete", "bytes", len(msg.Data), "json", true)
		return e, nil

	case PlanResultMsg:
		if msg.run != nil && msg.run != e.run {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			e.Log.Debug("plan.error", "error", msg.Err.Error())
			e.showList()
			if e.lockInfo != nil {
				return e, func() tea.Msg { return sdk.LockDetectedEvent{Lock: e.lockInfo} }
			}
			return e, nil
		} else {
			e.showPlan(msg.Summary)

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

			return e, tea.Batch(cmds...)
		}
	}
	return e, nil
}

// showPlan ends a successful run with the list of its plan on top.
func (e *Plugin) showPlan(summary *sdk.PlanSummary) {
	e.status = sdk.StatusDone
	e.summary = summary
	e.assessment = nil
	e.rows = nil
	if summary != nil {
		// A failed plan is incomplete too, but not because of targets.
		e.targeted = !summary.Errored && (summary.Incomplete || e.targeted && !summary.Preseeded)
		if e.loaded = summary.Preseeded; e.loaded {
			e.ran = Mode{}
		}
		e.list.SetItems(summary.Changes, sectionStops(summary))
	} else {
		e.list.SetItems(nil, 0)
	}
	e.showList()
}

// showEveryChange leaves the pinned-only view, drops the filter and expands the
// tree, so no change stays behind a collapsed group. A filter the user is typing
// in stays, over every change.
func (e *Plugin) showEveryChange() {
	e.list.LeavePinnedOnly()
	e.list.Reveal()
}

// A deposed object shares the current one's address: ShowsAll alone misses a filtered one.
func (e *Plugin) listHidesChanges() bool {
	return len(e.list.Shown()) < len(e.summary.Changes) || !e.list.ShowsAll(changedAddresses(e.summary.Changes))
}

// matchAction selects by action when the whole filter text is an action symbol.
// "-/+" keeps both replace variants (delete-then-create and create-then-delete),
// which plainActionSymbol groups under one symbol.
func matchAction(filter string) func(sdk.PlanChange) bool {
	switch filter {
	case "+", "~", "-", "-/+", ".", "~.", "+.":
		return func(c sdk.PlanChange) bool { return plainActionSymbol(c.Action) == filter }
	}
	return nil
}

// SelectedChange returns nil when the cursor is not on a change.
func (e *Plugin) SelectedChange() *sdk.PlanChange {
	if change, ok := e.list.Selected(); ok {
		return &change
	}
	return nil
}

func (e *Plugin) inspectSelected() tea.Cmd {
	change := e.SelectedChange()
	if change == nil {
		return nil
	}
	e.detail.Open(change.Resource.Address, e.buildInspectContent(change, ""))
	e.detail.SetSensitive(sensitiveKeys(change.AttributeDiffs))
	e.detailDeposed = change.Resource.Deposed
	if e.Filtering() {
		e.stack.Pop()
	}
	e.stack.Push(&detailFrame{plugin: e})
	return nil
}

func sensitiveKeys(diffs []sdk.AttributeDiff) []string {
	var keys []string
	for _, diff := range diffs {
		if diff.Sensitive {
			keys = append(keys, diff.Key)
		}
	}
	return keys
}

func (e *Plugin) revealNext() tea.Cmd {
	moved, refused := e.detail.HandleReveal()
	if !moved {
		return refused
	}
	e.renderOpenDetail()
	if name := e.detail.Revealed(); name != "" {
		e.detail.ScrollToPrefix("  " + sdk.Printable(name) + " (sensitive)")
	}
	return nil
}

// Leave implements sdk.Leaver: a revealed value does not outlast the look at it.
func (e *Plugin) Leave() {
	e.detail.Mask()
	e.renderOpenDetail()
}

// buildInspectContent renders the details of change. Of its sensitive attributes, only
// revealed shows its value.
func (e *Plugin) buildInspectContent(change *sdk.PlanChange, revealed string) string {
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
		b.WriteString(sdk.RenderAttributeDiffs(change.AttributeDiffs, revealed))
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
	if !e.listOnTop() {
		return e.stack.Peek().View(width, height)
	}

	switch e.status {
	case sdk.StatusIdle:
		return e.list.OpenFilterLine(width) + sdk.StyleFaintItalic.Render("Ready to plan.")

	case sdk.StatusLoading:
		return sdk.StyleFaintItalic.Render("Running " + e.ran.runTitle() + "... " + e.timer.FormatElapsed())

	case sdk.StatusError:
		content, actions := sdk.StyleError.Render("Error: "+e.errMsg), e.modeChips()
		if e.lockInfo != nil {
			content = sdk.FormatLockInfo(e.lockInfo)
			actions = append([]ui.ActionChip{{Key: "u", Label: "force-unlock"}}, actions...)
		}
		return e.runHeading() + content + ui.RenderActionsBar(actions, width)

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
	pos, count := e.list.Position()
	return pos + 1, count
}

// listActions are the actions of the list. An open filter has none: it takes their
// keys as text.
func (e *Plugin) listActions() []ui.ActionChip {
	if e.Filtering() {
		return nil
	}
	var chips []ui.ActionChip
	if e.SelectedChange() != nil {
		chips = append(chips,
			ui.ActionChip{Key: "e", Label: "edit"},
			ui.ActionChip{Key: "t", Label: "taint"},
			ui.ActionChip{Key: "T", Label: "untaint"},
		)
	}
	if e.applyRefusal() == "" {
		chips = append(chips, ui.ActionChip{Key: "a", Label: "apply"})
		if !e.ran.Destroy {
			chips = append(chips, ui.ActionChip{Key: "A", Label: "auto-apply"})
		}
	}
	chips = append(chips, e.modeChips()...)
	if e.PinnedCount() > 0 {
		chips = append(chips, ui.ActionChip{Key: "!", Label: "batch"})
	}
	return chips
}

func (e *Plugin) renderResults(width, height int) string {
	if e.summary == nil || e.summary.Empty() {
		content := sdk.StyleSuccess.Render("No changes. Infrastructure is up-to-date.")
		switch {
		case e.errored():
			content = renderErroredNotice()
		case e.targeted && e.ran.Refresh == sdk.RefreshOnly:
			content = sdk.StyleSuccess.Render("No changes outside Terraform to the targeted resources. Other resources may have changed.")
		case e.ran.Refresh == sdk.RefreshOnly:
			content = sdk.StyleSuccess.Render("No changes outside Terraform.")
		case e.targeted:
			content = sdk.StyleSuccess.Render("No changes to the targeted resources. Other resources may have changes.")
		case e.ran.Destroy:
			content = sdk.StyleSuccess.Render("No changes. No objects need to be destroyed.")
		}
		content += e.modeLabel()
		if e.assessing || e.assessmentDiagnostic() != "" {
			content += "\n" + e.renderOverallRisk()
		}
		return content + ui.RenderActionsBar(e.modeChips(), width)
	}

	filterLine := e.list.FilterLine(width)
	header := e.paneHeader(filterLine, width, height)
	noMatches := len(e.list.Shown()) == 0 && len(e.summary.Changes) > 0
	if noMatches && sectionStops(e.summary) == 0 {
		noChanges := sdk.StyleFaintItalic.Render("No matching changes.") + e.targetedLabel() + e.modeLabel()
		if e.errored() {
			return layoutPane(height, header, wrapFooter(width, e.renderOverallRisk()), nil, 0).render(noChanges)
		}
		if e.assessing || e.assessmentDiagnostic() != "" {
			noChanges += "\n" + e.renderOverallRisk()
		}
		return filterLine + noChanges
	}

	rows := e.list.Rows()
	if noMatches {
		rows = append(rows, sdk.StyleFaintItalic.Render("No matching changes."))
	}
	sections := e.sections()
	rows = appendSectionRows(rows, sections)

	// A short pane drops the risk, then the actions bar, then the summary, to keep the notice.
	summary, notice := e.summary.SummaryLine()+e.targetedLabel()+e.modeLabel(), e.reviewNotice()
	footer := wrapFooter(width, summary, notice, e.renderOverallRisk())
	keep := 0
	if notice != "" {
		keep = len(wrapFooter(width, summary, notice))
	}
	layout := layoutPane(height, header, footer, barRows(e.listActions(), width), keep)
	return layout.render(e.list.Window(rows, e.itemBlocks(len(rows), sections), width, layout.bodyRows))
}

// paneHeader is what stays above the list however short the pane is: that the plan
// failed, and the filter. The notice takes one row where the whole of it would leave
// the list none.
func (e *Plugin) paneHeader(filterLine string, width, height int) []string {
	var filter []string
	if filterLine != "" {
		filter = []string{strings.TrimRight(filterLine, "\n")}
	}
	if !e.errored() {
		return filter
	}
	notice := wrapFooter(width, renderErroredNotice())
	if len(notice)+len(filter) >= height {
		notice = []string{ansi.Truncate(renderErroredNotice(), width, "…")}
	}
	return append(notice, filter...)
}

// targetedLabel marks a plan that covers only its targets; for any other plan it
// is empty.
func (e *Plugin) targetedLabel() string {
	if !e.targeted {
		return ""
	}
	return " " + sdk.StyleUpdate.Render("[targeted]")
}

// errored reports whether the finished run shows a plan that failed. Only a loaded
// plan can: a plan that terraform makes for the run fails the run instead.
func (e *Plugin) errored() bool {
	return e.status == sdk.StatusDone && e.summary != nil && e.summary.Errored
}

// renderRow draws a change after its pin marker; label is its address, or the last part
// of it in the tree. The note is last because it can be wider than the pane, which cuts
// the end of the row.
func (e *Plugin) renderRow(change sdk.PlanChange, label string) string {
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

func (e *Plugin) renderDetail(width, height int) string {
	bar := barRows([]ui.ActionChip{{Key: "e", Label: "edit"}}, width)
	layout := layoutPane(height, []string{e.detail.Address()}, nil, bar, 0)
	title, body := e.detail.Render("", width, layout.bodyRows)
	layout.header[0] = title
	return layout.render(body)
}

// reviewNotice tells the user who asked to apply a stale plan that nothing ran. The
// replan can return the same plan, as a macro or dry run does with one loaded with
// -plan.
func (e *Plugin) reviewNotice() string {
	if !e.replanned || !e.canApplySavedPlan() {
		return ""
	}
	return sdk.StyleUpdate.Render("Nothing applied yet: review this plan, then press a or A again.")
}

func renderErroredNotice() string { return sdk.StyleError.Render(sdk.ErroredPlanNotice) }

func renderNotAssessed() string { return sdk.StyleFaintItalic.Render("Risk not assessed yet") }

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
	if e.assessment == nil && e.pending != 0 {
		// The request was cancelled or superseded, and a view that comes back as it was
		// makes no other.
		return renderNotAssessed()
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
// short-circuits the confirmation prompt when true.
// Request identifies the plan run as its PlanCompletedEvent did: the App starts
// no Apply once that plan is no longer current, which a pin change other than the
// plan's own unpin, a plan invalidation or a newer plan completion causes.
// Plan, Risk and Targeted are what the confirmation shows of the reviewed plan:
// its summary, its risk as one rendered line and whether it covers only its targets.
// Destroy and ModeLabel are the mode that PlanFile was planned in, also for the
// confirmation.
type ApplyRequestMsg struct {
	PlanFile    string
	Request     sdk.AssessmentID
	AutoApprove bool
	Plan        *sdk.PlanSummary
	Risk        string
	Targeted    bool
	Destroy     bool
	ModeLabel   string
}

func (e *Plugin) applyRequest(planFile string, autoApprove bool) ApplyRequestMsg {
	risk := e.renderOverallRisk()
	if e.assessing {
		// The confirmation keeps the risk it opens with, so it must not say one is on its way.
		risk = renderNotAssessed()
	}
	return ApplyRequestMsg{
		PlanFile:    planFile,
		Request:     e.reviewed,
		AutoApprove: autoApprove,
		Plan:        e.summary,
		Risk:        risk,
		Targeted:    e.targeted,
		Destroy:     e.ran.Destroy,
		ModeLabel:   e.ran.Label(),
	}
}

// Stdout produces stdout content for standalone/CI mode.
//
// JSON mode is a passthrough: returns the raw `terraform show -json`
// bytes captured during the plan run. The schema is terraform's, not
// tfui's. Human-readable mode renders a brief tree summary derived
// from the parsed PlanSummary, or the drift that a refresh-only plan records.
func (e *Plugin) Stdout() ([]byte, error) {
	if e.input.JSON {
		return e.jsonBytes, nil
	}
	if e.summary == nil {
		return nil, nil
	}

	if len(e.summary.Drift) > 0 || e.ran.Refresh == sdk.RefreshOnly {
		return driftReport(e.summary.Drift), nil
	}

	var b strings.Builder
	for _, change := range e.summary.Mutations() {
		sym := plainActionSymbol(change.Action)
		fmt.Fprintf(&b, "%s %s", sym, change.Resource.Address)
		if change.IsPhantom {
			b.WriteString(" (phantom)")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Plan: %d to add, %d to change, %d to destroy.\n",
		e.summary.ToCreate, e.summary.ToUpdate+e.summary.ToReplace, e.summary.ToDelete)
	if risk := e.overallRisk(); e.assessmentDiagnostic() == "" && risk > sdk.RiskNone {
		fmt.Fprintf(&b, "Risk: %s\n", risk)
	}
	return []byte(b.String()), nil
}

func driftReport(drift []sdk.DriftChange) []byte {
	var b strings.Builder
	if len(drift) > 0 {
		b.WriteString(driftHeading + "\n")
		for _, change := range drift {
			fmt.Fprintf(&b, "%s %s\n", plainActionSymbol(change.Action), sdk.Printable(change.Address))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Refresh only: %s changed outside Terraform.\n", counted(len(drift), "object"))
	return []byte(b.String())
}

// Stderr says that a loaded plan had failed and reports policy availability
// separately from successful Plan output; Terraform planning failures retain
// their own diagnostic.
func (e *Plugin) Stderr() []byte {
	if e.status == sdk.StatusError {
		return []byte(e.errMsg + "\n")
	}
	var out []byte
	if e.errored() {
		out = []byte(sdk.ErroredPlanNotice + "\n")
	}
	if diagnostic := e.assessmentDiagnostic(); e.status == sdk.StatusDone && !e.input.JSON && diagnostic != "" {
		out = append(out, "risk unavailable: "+sdk.DiagnosticError{Code: diagnostic, Hint: e.riskHint}.Error()+"\n"...)
	}
	return out
}

// ExitCode returns 1 when the plan run failed or the loaded plan had, 2 when the
// plan has changes, 0 when clean.
func (e *Plugin) ExitCode() int {
	if e.status == sdk.StatusError || e.errored() {
		return 1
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

// requestApply emits ApplyRequestMsg directly when the reviewed plan is current.
// Otherwise it replans and shows the new plan, which the user has not reviewed; a
// new request on that plan applies it. Plan owns all planning (CONTEXT.md,
// ADR-0019). On a current plan the request only shows the changes the list hides,
// if any: apply runs all of them, and its confirmation lists only those it destroys
// or replaces, at most 10. The confirmation of a destroy plan cannot be skipped. A plan
// that cannot be applied is refused before any of that.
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

// answersApply reports whether a and A do something: a finished plan without changes
// has nothing to apply, but still says when it could not be applied anyway.
func (e *Plugin) answersApply() bool {
	return e.offersApply() || e.status == sdk.StatusDone && e.applyRefusal() != ""
}

// canApplySavedPlan reports whether an apply request runs the saved plan file
// instead of planning again.
func (e *Plugin) canApplySavedPlan() bool {
	return e.reviewed != 0 && e.planCurrent(e.reviewed)
}

// holdsStalePlan reports whether the user reviews a plan that entering Plan
// replaces. It is false while a run replaces that plan. In JSON mode the App does
// not know the plan, so only an invalidation makes it stale.
func (e *Plugin) holdsStalePlan() bool {
	if e.input.JSON {
		return e.outdated
	}
	return e.reviewed != 0 && !e.planCurrent(e.reviewed)
}

// applyRefusal says why the plan on the screen cannot be applied, and is empty when
// it can be.
func (e *Plugin) applyRefusal() string {
	if e.errored() {
		return erroredRefusal
	}
	if reason := sdk.ApplyRefusal(e.Svc); reason != "" {
		return reason
	}
	if e.input.JSON {
		return "plan -json only prints the plan"
	}
	return ""
}

func (e *Plugin) applyOrReplan(autoApprove bool) tea.Cmd {
	if reason := e.applyRefusal(); reason != "" {
		return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: "Nothing applied: " + reason} }
	}
	if e.canApplySavedPlan() {
		if e.listHidesChanges() {
			e.Log.Debug("plan.apply.show_hidden")
			e.showEveryChange()
			return nil
		}
		path := e.planFile.Path()
		req := e.applyRequest(path, autoApprove && !e.ran.Destroy)
		e.replanned = false
		return func() tea.Msg { return req }
	}
	e.Log.Debug("plan.apply.replan", "auto_approve", autoApprove)
	cmd := e.startReplan(false)
	e.replanned = true
	return cmd
}

// startReplan kicks off a fresh terraform plan, mirroring Refresh's reset
// behavior so the StreamFrame appears the same way as an explicit ctrl+r
// replan. Used both by Refresh and by an apply request on a stale plan;
// only Refresh sets reread.
func (e *Plugin) startReplan(reread bool) tea.Cmd {
	e.status = sdk.StatusLoading
	e.assessment = nil
	e.rows = nil
	e.assessing = false
	e.summary = nil
	e.errMsg = ""
	e.lockInfo = nil
	e.detail.Close()
	// The replan drops an open filter too, and Clear would keep its text.
	e.stack.Clear()
	e.list.ResetScroll()
	e.list.Clear()
	planCmd := e.runPlan(reread)
	return tea.Batch(planCmd, frames.WaitForLine(e.streamCh), e.timer.Start())
}
