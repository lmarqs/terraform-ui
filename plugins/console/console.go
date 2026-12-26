package console

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const StatusEvaluating = sdk.Status(10)

// replEntry holds a single expression and its result.
type replEntry struct {
	Expr   string
	Result string
	Error  string
}

// ReplResultMsg is sent when an expression evaluation completes.
type ReplResultMsg struct {
	Expr   string
	Output string
	Err    error

	evaluation int
}

// Plugin implements the terraform console REPL feature.
type Plugin struct {
	sdk.PluginBase
	status     sdk.Status
	history    []replEntry
	input      string
	historyIdx int // -1 means current input, 0+ means recalling from history
	panel      *ui.ContentPanel
	scrollY    int  // the first history line on screen
	showLatest bool // View keeps the latest entry in view, until the user pages
	page       int  // the history rows View last drew
	maxScroll  int  // the scrollY that shows the end of the history
	errMsg     string
	pastInputs []string // previous expressions for up/down recall
	savedInput string   // saved current input when browsing history
	cancelFn   context.CancelFunc
	evaluation int // the evaluation whose result is awaited; Cancel moves past it
}

// New creates a new REPL plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("console", "Console", "Terraform console (REPL)"),
		historyIdx: -1,
		panel:      ui.NewContentPanel(),
	}
	p.Svc = svc
	return p
}

func (p *Plugin) Ready() bool { return p.status == sdk.StatusDone }

// CapturesKeys implements sdk.KeyCapturer.
func (p *Plugin) CapturesKeys() bool {
	return p.status == sdk.StatusDone || p.status == StatusEvaluating
}

// Hints returns context-sensitive key hints for the status bar.
func (p *Plugin) Hints() []sdk.KeyHint {
	switch p.status {
	case sdk.StatusDone, StatusEvaluating:
		return []sdk.KeyHint{
			{Key: "Enter", Description: "evaluate"},
			{Key: "↑↓", Description: "history"},
			{Key: "PgUp/PgDn", Description: "scroll"},
			{Key: "^U", Description: "clear"},
			{Key: "esc", Description: "back"},
		}
	case sdk.StatusError:
		return (sdk.HintSetQuit).Hints()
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
	p.status = sdk.StatusIdle
	p.reset()
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	if !p.HandleContextChangedDefault(ev) {
		return nil
	}
	p.Cancel()
	if p.status == StatusEvaluating {
		p.status = sdk.StatusDone
	}
	p.reset()
	return nil
}

// reset clears repl-specific state.
func (p *Plugin) reset() {
	p.history = nil
	p.input = ""
	p.historyIdx = -1
	p.showLatest = true
	p.errMsg = ""
	p.pastInputs = nil
	p.savedInput = ""
}

// Activate is called when the user navigates to this plugin.
func (p *Plugin) Activate() tea.Cmd {
	p.status = sdk.StatusDone
	return nil
}

// Update processes messages and returns the updated plugin.
func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ReplResultMsg:
		if msg.evaluation != p.evaluation {
			return p, nil
		}
		p.status = sdk.StatusDone
		entry := replEntry{Expr: msg.Expr}
		if msg.Err != nil {
			entry.Error = msg.Err.Error()
		} else {
			entry.Result = strings.TrimSpace(msg.Output)
		}
		p.history = append(p.history, entry)
		p.showLatest = true
		return p, nil

	case tea.KeyMsg:
		cmd := p.handleKey(msg)
		return p, cmd
	}
	return p, nil
}

func (p *Plugin) handleKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return func() tea.Msg { return sdk.DeactivateMsg{} }

	case "q":
		if p.input == "" && p.status != StatusEvaluating {
			return func() tea.Msg { return sdk.DeactivateMsg{} }
		}
		p.input += "q"
		p.historyIdx = -1
		return nil

	case "ctrl+u":
		p.input = ""
		p.historyIdx = -1
		return nil

	case "enter":
		if p.status == StatusEvaluating {
			return nil
		}
		expr := strings.TrimSpace(p.input)
		if expr == "" {
			return nil
		}
		p.pastInputs = append(p.pastInputs, expr)
		p.input = ""
		p.historyIdx = -1
		p.savedInput = ""
		p.status = StatusEvaluating
		return p.evaluate(expr)

	case "pgup":
		p.scrollTo(p.scrollY - p.page)
		return nil

	case "pgdown":
		p.scrollTo(p.scrollY + p.page)
		return nil

	case "up":
		if len(p.pastInputs) == 0 {
			return nil
		}
		if p.historyIdx == -1 {
			// Save current input and start browsing from the end
			p.savedInput = p.input
			p.historyIdx = len(p.pastInputs) - 1
		} else if p.historyIdx > 0 {
			p.historyIdx--
		}
		p.input = p.pastInputs[p.historyIdx]
		return nil

	case "down":
		if p.historyIdx == -1 {
			return nil
		}
		if p.historyIdx < len(p.pastInputs)-1 {
			p.historyIdx++
			p.input = p.pastInputs[p.historyIdx]
		} else {
			// Back to current input
			p.historyIdx = -1
			p.input = p.savedInput
		}
		return nil

	case "backspace", "ctrl+h":
		if len(p.input) > 0 {
			p.input = p.input[:len(p.input)-1]
		}
		return nil

	default:
		if len(msg.String()) == 1 && msg.String() >= " " {
			p.input += msg.String()
			p.historyIdx = -1
		}
		return nil
	}
}

func (p *Plugin) scrollTo(line int) {
	p.showLatest = false
	p.scrollY = max(0, min(line, p.maxScroll))
}

// Cancel aborts any in-flight terraform operation and disowns its result,
// which can still arrive after the user left and reopened Console.
func (p *Plugin) Cancel() {
	if p.cancelFn != nil {
		p.cancelFn()
		p.cancelFn = nil
		p.evaluation++
	}
}

func (p *Plugin) Shutdown() { p.Cancel() }

// evaluate runs the expression through terraform console.
func (p *Plugin) evaluate(expr string) tea.Cmd {
	p.Cancel()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelFn = cancel
	svc, evaluation := p.Svc, p.evaluation
	return func() tea.Msg {
		out, err := svc.Console(ctx, expr)
		return ReplResultMsg{Expr: expr, Output: out, Err: err, evaluation: evaluation}
	}
}

// View renders the REPL plugin UI.
func (p *Plugin) View(width, height int) string {
	switch p.status {
	case sdk.StatusIdle:
		return sdk.StyleFaintItalic.Render("Activating...")

	case sdk.StatusError:
		return sdk.StyleError.Render("Error: " + p.errMsg)

	case sdk.StatusDone, StatusEvaluating:
		return p.renderREPL(width, height)

	default:
		return ""
	}
}

func (p *Plugin) renderREPL(width, height int) string {
	p.page = max(0, height-1) // the input line takes the last row
	lines, latest := p.historyLines(ui.ContentWidth(width, true))
	p.maxScroll = max(0, len(lines)-p.page)
	if p.showLatest {
		p.scrollY = latest
	}
	p.scrollY = min(p.scrollY, p.maxScroll)

	body := p.panel.Render(ui.RenderParams{
		Rows:         lines[p.scrollY:],
		Width:        width,
		Height:       p.page,
		TotalItems:   len(lines),
		ScrollOffset: p.scrollY,
	})
	if body != "" {
		body += "\n"
	}

	inputPrefix := sdk.StyleKey.Render("> ")
	if p.status == StatusEvaluating {
		return body + inputPrefix + sdk.StyleFaintItalic.Render("evaluating...")
	}
	return body + inputPrefix + p.input + "█"
}

// historyLines returns the history wrapped to width, and the line to show first
// for the latest entry: the heading of its error, or the end of its result.
func (p *Plugin) historyLines(width int) (lines []string, latest int) {
	for _, entry := range p.history {
		lines = append(lines, ui.WrapStyled(sdk.StyleKey.Render("> ")+entry.Expr, width)...)
		if entry.Error != "" {
			errorLines := strings.Split("Error: "+entry.Error, "\n")
			heading := headingLine(errorLines)
			for i, line := range errorLines {
				if i == heading {
					latest = len(lines)
				}
				for _, wrapped := range ui.WrapStyled(line, width) {
					lines = append(lines, sdk.StyleError.Render(wrapped))
				}
			}
			lines = append(lines, "")
			continue
		}
		if entry.Result != "" {
			for _, line := range strings.Split(entry.Result, "\n") {
				lines = append(lines, ui.WrapStyled(line, width)...)
			}
		}
		lines = append(lines, "")
		latest = len(lines)
	}
	return lines, latest
}

// headingLine returns the index of terraform's own error heading, which can
// follow tfui's prefix on the first line and terraform's warnings.
func headingLine(errorLines []string) int {
	for i, line := range errorLines[1:] {
		if strings.HasPrefix(strings.TrimPrefix(line, "│ "), "Error: ") {
			return i + 1
		}
	}
	return 0
}

// Exported getters for testing.

func (p *Plugin) Status() sdk.Status   { return p.status }
func (p *Plugin) Input() string        { return p.input }
func (p *Plugin) History() []replEntry { return p.history }
func (p *Plugin) HistoryIdx() int      { return p.historyIdx }
func (p *Plugin) PastInputs() []string { return p.pastInputs }
func (p *Plugin) ErrMsg() string       { return p.errMsg }

// HistoryEntry returns the entry at the given index for testing.
func (p *Plugin) HistoryEntry(i int) (expr, result, errStr string) {
	if i < 0 || i >= len(p.history) {
		return "", "", ""
	}
	e := p.history[i]
	return e.Expr, e.Result, e.Error
}

// HistoryLen returns the number of history entries.
func (p *Plugin) HistoryLen() int {
	return len(p.history)
}

// Evaluate exposes the evaluate method for testing (returns the tea.Cmd).
func (p *Plugin) Evaluate(expr string) tea.Cmd {
	return p.evaluate(expr)
}

// FormatHistoryEntry formats a single history entry for display (exported for tests).
func FormatHistoryEntry(entry replEntry) string {
	prompt := fmt.Sprintf("> %s", entry.Expr)
	if entry.Error != "" {
		return prompt + "\n" + "Error: " + entry.Error
	}
	if entry.Result != "" {
		return prompt + "\n" + entry.Result
	}
	return prompt
}
