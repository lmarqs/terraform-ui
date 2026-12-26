package validate

import (
	"context"
	"fmt"
	"math"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// ValidateResultMsg is sent when the validate operation completes.
type ValidateResultMsg struct {
	Diagnostics []sdk.Diagnostic
	Err         error
	read        uint64 // numbers the run that produced the message
}

// validateJSONMsg carries raw bytes from terraform validate -json.
type validateJSONMsg struct {
	Data []byte
	Err  error
	read uint64 // numbers the run, as in ValidateResultMsg
}

// Plugin implements the terraform validate feature.
type Plugin struct {
	sdk.PluginBase
	// reads counts what supersedes a run's result: a reset, a cancel or a newer run.
	// A result numbered before the last one changes nothing on screen.
	reads       uint64
	expander    *ui.ExpandSet
	panel       *ui.ContentPanel
	offset      int
	timer       ui.Timer
	status      sdk.Status
	diagnostics []sdk.Diagnostic
	errMsg      string
	selected    int
	input       Input
	jsonBytes   []byte // captured raw bytes from svc.ValidateJSON when input.JSON
	cancelFn    context.CancelFunc
}

// New creates a new validate plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("validate", "Validate", "Run terraform validate"),
		expander:   ui.NewExpandSet(),
		panel:      ui.NewContentPanel(),
	}
	p.panel.SelectedStyle = func(s string, width int) string { return sdk.StyleSelected.Width(width).Render(s) }
	p.Svc = svc
	return p
}

func (p *Plugin) Ready() bool        { return p.status == sdk.StatusDone }
func (p *Plugin) Status() sdk.Status { return p.status }
func (p *Plugin) Selected() int      { return p.selected }

func (p *Plugin) Diagnostics() []sdk.Diagnostic {
	return p.diagnostics
}

// Hints returns context-sensitive key hints for the status bar.
func (p *Plugin) Hints() []sdk.KeyHint {
	switch p.status {
	case sdk.StatusIdle:
		return (sdk.HintSetConfirm | sdk.HintSetQuit).Hints()
	case sdk.StatusLoading:
		return (sdk.HintSetQuit).Hints()
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetQuit).Hints()
	case sdk.StatusDone:
		if len(p.diagnostics) == 0 {
			return (sdk.HintSetRefresh | sdk.HintSetQuit).Hints()
		}
		return (sdk.HintSetInspect | sdk.HintSetWrap | sdk.HintSetRefresh | sdk.HintSetQuit).Hints(sdk.HintSetOpts{WrapMode: p.panel.WrapMode()})
	default:
		return (sdk.HintSetQuit).Hints()
	}
}

// Configure applies plugin-specific options from config.
func (p *Plugin) Configure(cfg map[string]interface{}) error {
	return nil
}

// Init wires the plugin to its shared dependencies.
func (p *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	p.InitBase(deps)
	p.reset()
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	if !p.HandleContextChangedDefault(ev) {
		return nil
	}
	p.reset()
	return nil
}

// reset clears all plugin state to initial values.
func (p *Plugin) reset() {
	p.reads++
	p.timer.Stop()
	p.status = sdk.StatusIdle
	p.diagnostics = nil
	p.jsonBytes = nil
	p.errMsg = ""
	p.selected = 0
	p.offset = 0
	p.panel.ResetScroll()
	p.expander.CollapseAll()
}

// Activate stores the typed input and returns the initial command.
func (p *Plugin) Activate(input Input) tea.Cmd {
	p.input = input
	if p.status == sdk.StatusIdle || p.status == sdk.StatusError {
		p.status = sdk.StatusLoading
		p.Log.Debug("validate.start")
		return tea.Batch(p.runValidate(), p.timer.Start())
	}
	return nil
}

// Refresh re-runs terraform validate.
func (p *Plugin) Refresh() tea.Cmd {
	p.reset()
	p.status = sdk.StatusLoading
	return tea.Batch(p.runValidate(), p.timer.Start())
}

// Cancel aborts any in-flight terraform operation. The user left the view, so it
// also drops the result of a run, which may have arrived already, and the next
// entry validates again.
func (p *Plugin) Cancel() {
	p.cancelInflight()
	if p.status == sdk.StatusLoading {
		p.reads++
		p.timer.Stop()
		p.status = sdk.StatusIdle
	}
}

func (p *Plugin) cancelInflight() {
	if p.cancelFn != nil {
		p.cancelFn()
		p.cancelFn = nil
	}
}

func (p *Plugin) runValidate() tea.Cmd {
	p.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelFn = cancel
	svc := p.Svc
	p.reads++
	read := p.reads
	if p.input.JSON {
		// Passthrough: capture terraform validate -json bytes verbatim.
		// Stdout returns the bytes; the parsed diagnostics tree stays empty.
		// ExitCode falls back to 0 because there are no parsed diagnostics.
		return func() tea.Msg {
			data, err := svc.ValidateJSON(ctx)
			return validateJSONMsg{Data: data, Err: err, read: read}
		}
	}
	return func() tea.Msg {
		diags, err := svc.Validate(ctx)
		return ValidateResultMsg{Diagnostics: diags, Err: err, read: read}
	}
}

// Update processes messages and returns the updated plugin.
func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return p, p.timer.Tick()

	case validateJSONMsg:
		if msg.read != 0 && msg.read != p.reads {
			return p, nil
		}
		p.timer.Stop()
		if msg.Err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.Err.Error()
			p.Log.Debug("validate.error", "error", msg.Err.Error(), "json", true)
			return p, nil
		}
		p.status = sdk.StatusDone
		p.jsonBytes = msg.Data
		p.Log.Debug("validate.complete", "bytes", len(msg.Data), "json", true)
		return p, nil

	case ValidateResultMsg:
		if msg.read != 0 && msg.read != p.reads {
			return p, nil
		}
		p.timer.Stop()
		if msg.Err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.Err.Error()
			p.Log.Debug("validate.error", "error", msg.Err.Error())
		} else {
			p.status = sdk.StatusDone
			p.diagnostics = sortDiagnostics(msg.Diagnostics)
			p.Log.Debug("validate.complete", "diagnostics", len(p.diagnostics))
		}
		return p, nil

	case tea.KeyMsg:
		cmd := p.handleKey(msg)
		return p, cmd
	}
	return p, nil
}

func (p *Plugin) handleKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "j", "down":
		if !p.panel.ScrollBlock(1) {
			p.MoveDown()
		}
	case "k", "up":
		if !p.panel.ScrollBlock(-1) {
			p.MoveUp()
		}
	case "enter", "i":
		p.ToggleExpand()
	case "ctrl+r":
		if p.status == sdk.StatusError || p.status == sdk.StatusDone {
			return p.Refresh()
		}
	case "G":
		p.MoveToEnd()
		p.panel.ScrollBlockTo(math.MaxInt)
	case "g":
		p.MoveToStart()
		p.panel.ScrollBlockTo(0)
	case "left", "right", "ctrl+w":
		if len(p.diagnostics) > 0 {
			p.panel.HandleKey(msg)
		}
	}
	return nil
}

// MoveUp moves selection up.
func (p *Plugin) MoveUp() {
	if p.selected > 0 {
		p.selected--
	}
}

// MoveDown moves selection down.
func (p *Plugin) MoveDown() {
	if p.diagnostics != nil && p.selected < len(p.diagnostics)-1 {
		p.selected++
	}
}

// MoveToStart moves selection to the first item.
func (p *Plugin) MoveToStart() {
	p.selected = 0
}

// MoveToEnd moves selection to the last item.
func (p *Plugin) MoveToEnd() {
	if len(p.diagnostics) > 0 {
		p.selected = len(p.diagnostics) - 1
	}
}

// ToggleExpand toggles detail expansion for the selected diagnostic.
func (p *Plugin) ToggleExpand() {
	p.expander.Toggle(p.selected)
}

// IsExpanded returns whether a diagnostic row is expanded.
func (p *Plugin) IsExpanded(idx int) bool {
	return p.expander.IsExpanded(idx)
}

// View renders the validate plugin.
func (p *Plugin) View(width, height int) string {
	switch p.status {
	case sdk.StatusIdle:
		return sdk.StyleFaintItalic.Render("Ready to validate.")

	case sdk.StatusLoading:
		return sdk.StyleFaintItalic.Render("Running terraform validate... " + p.timer.FormatElapsed())

	case sdk.StatusError:
		return sdk.StyleError.Render("Error: " + p.errMsg)

	case sdk.StatusDone:
		return p.renderResults(width, height)

	default:
		return ""
	}
}

func (p *Plugin) renderResults(width, height int) string {
	if len(p.diagnostics) == 0 {
		return sdk.StyleSuccess.Render("✓ Configuration is valid")
	}

	var rows []string
	cursor, cursorEnd := 0, 0
	for i, diag := range p.diagnostics {
		if i == p.selected {
			cursor = len(rows)
		}
		rows = append(rows, p.renderDiagnosticRow(diag))
		if p.expander.IsExpanded(i) && diag.Detail != "" {
			for _, line := range strings.Split(diag.Detail, "\n") {
				rows = append(rows, sdk.StyleFaint.Render("    "+line))
			}
		}
		if i == p.selected {
			cursorEnd = len(rows)
		}
	}

	// The blank line above the summary and the summary take two rows, unless the
	// cursor's diagnostic is taller than what is left: it gets them, so its last line shows.
	listHeight, footer := height-2, "\n\n"+p.renderSummaryLine()
	if cursorEnd-cursor > listHeight {
		listHeight, footer = height, ""
	}
	content, offset := p.panel.RenderWindow(ui.RenderWindowParams{Rows: rows, Width: width, Height: max(1, listHeight), Cursor: cursor, CursorEnd: cursorEnd, ScrollOffset: p.offset})
	p.offset = offset

	return content + footer
}

func (p *Plugin) renderDiagnosticRow(diag sdk.Diagnostic) string {
	var icon string
	if diag.Severity.IsError() {
		icon = sdk.StyleError.Render("✗")
	} else {
		icon = sdk.StyleUpdate.Render("⚠")
	}

	location := ""
	if diag.File != "" {
		if diag.Line > 0 {
			location = sdk.StyleFaint.Render(fmt.Sprintf(" %s:%d", diag.File, diag.Line))
		} else {
			location = sdk.StyleFaint.Render(" " + diag.File)
		}
	}

	return fmt.Sprintf(" %s %s%s", icon, diag.Summary, location)
}

func (p *Plugin) renderSummaryLine() string {
	errors := 0
	warnings := 0
	for _, d := range p.diagnostics {
		if d.Severity.IsError() {
			errors++
		} else {
			warnings++
		}
	}

	parts := []string{}
	if errors > 0 {
		parts = append(parts, sdk.StyleError.Render(fmt.Sprintf("%d error(s)", errors)))
	}
	if warnings > 0 {
		parts = append(parts, sdk.StyleUpdate.Render(fmt.Sprintf("%d warning(s)", warnings)))
	}
	return strings.Join(parts, ", ")
}

// Stdout produces stdout content for standalone/CI mode.
//
// JSON mode is a passthrough: returns the raw `terraform validate -json`
// bytes captured during the validate run. The schema is terraform's, not
// tfui's. Human-readable mode renders the diagnostics list.
func (p *Plugin) Stdout() ([]byte, error) {
	if p.input.JSON {
		return p.jsonBytes, nil
	}
	if p.status == sdk.StatusError {
		return nil, nil
	}

	if len(p.diagnostics) == 0 {
		return []byte("✓ Configuration is valid\n"), nil
	}
	var b strings.Builder
	for _, d := range p.diagnostics {
		icon := "✗"
		if d.Severity.IsWarning() {
			icon = "⚠"
		}
		fmt.Fprintf(&b, "%s %s", icon, d.Summary)
		if d.File != "" {
			fmt.Fprintf(&b, " (%s", d.File)
			if d.Line > 0 {
				fmt.Fprintf(&b, ":%d", d.Line)
			}
			b.WriteString(")")
		}
		b.WriteString("\n")
		if d.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", d.Detail)
		}
	}
	return []byte(b.String()), nil
}

// Stderr surfaces the failure when the validate call itself failed — a
// failed run must not pass silently in headless mode.
func (p *Plugin) Stderr() []byte {
	if p.status != sdk.StatusError {
		return nil
	}
	return []byte(p.errMsg + "\n")
}

// ExitCode returns 1 if the validate call failed or validation has errors,
// 0 otherwise. In JSON passthrough mode there are no parsed diagnostics;
// only the call status decides.
func (p *Plugin) ExitCode() int {
	if p.status == sdk.StatusError {
		return 1
	}
	if p.input.JSON {
		return 0
	}
	for _, d := range p.diagnostics {
		if d.Severity.IsError() {
			return 1
		}
	}
	return 0
}

func sortDiagnostics(diags []sdk.Diagnostic) []sdk.Diagnostic {
	if diags == nil {
		return nil
	}
	sorted := make([]sdk.Diagnostic, 0, len(diags))
	for _, d := range diags {
		if d.Severity.IsError() {
			sorted = append(sorted, d)
		}
	}
	for _, d := range diags {
		if d.Severity != "error" {
			sorted = append(sorted, d)
		}
	}
	return sorted
}
