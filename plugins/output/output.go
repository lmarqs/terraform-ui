package output

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// OutputResultMsg is sent when the output fetch completes.
type OutputResultMsg struct {
	Outputs map[string]sdk.OutputValue
	Err     error
	// read numbers the load that produced the message.
	read uint64
}

// outputJSONMsg carries raw bytes from terraform output -json.
type outputJSONMsg struct {
	Data []byte
	Err  error
	read uint64
}

// Plugin implements the terraform outputs viewer.
type Plugin struct {
	sdk.PluginBase
	// reads counts loads and resets; a result from before the last one is dropped.
	reads     uint64
	stack     *sdk.Stack
	fuzzy     *ui.FuzzyFilter[sdk.OutputValue]
	panel     *ui.ContentPanel
	offset    int
	blocks    []ui.Block // the rows of each item, as last drawn
	timer     ui.Timer
	status    sdk.Status
	outputs   []sdk.OutputValue
	filtered  []sdk.OutputValue
	filter    string
	filtering bool
	errMsg    string
	selected  int
	input     Input
	jsonBytes []byte
	cancelFn  context.CancelFunc
}

// New creates a new output plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("output", "Outputs", "View terraform outputs"),
		fuzzy:      ui.NewFuzzyFilter(func(o sdk.OutputValue) string { return o.Name }),
		panel:      ui.NewContentPanel(),
	}
	p.panel.SelectedStyle = func(s string, width int) string { return sdk.StyleSelected.Width(width).Render(s) }
	p.Svc = svc
	p.stack = sdk.NewStack()
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (p *Plugin) Ready() bool        { return p.status == sdk.StatusDone }
func (p *Plugin) Status() sdk.Status { return p.status }
func (p *Plugin) Selected() int      { return p.selected }
func (p *Plugin) Filter() string     { return p.filter }
func (p *Plugin) Filtering() bool    { return p.filtering }
func (p *Plugin) OutputCount() int   { return len(p.filtered) }
func (p *Plugin) TotalCount() int    { return len(p.outputs) }
func (p *Plugin) Count() (int, int)  { return len(p.filtered), len(p.outputs) }
func (p *Plugin) CursorPosition() (int, int) {
	if p.status != sdk.StatusDone || len(p.filtered) == 0 {
		return 0, 0
	}
	return p.selected + 1, len(p.filtered)
}
func (p *Plugin) Stack() *sdk.Stack { return p.stack }

// CapturesKeys implements sdk.KeyCapturer.
func (p *Plugin) CapturesKeys() bool { return p.filtering }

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
	if p.filtering {
		// The user is in the list already, so no entry will load the new one.
		return p.Refresh()
	}
	p.reset()
	return nil
}

// reset clears all plugin state to initial values, except a filter the user is
// typing in: closing it would hand the next key to the App.
func (p *Plugin) reset() {
	p.reads++
	p.timer.Stop()
	p.status = sdk.StatusIdle
	p.outputs = nil
	p.filtered = nil
	p.jsonBytes = nil
	if !p.filtering {
		p.filter = ""
	}
	p.errMsg = ""
	p.selected = 0
	p.resetWindow()
	p.fuzzy.SetItems(nil)
}

// resetWindow shows the list from its top left, for a list that replaces the one on screen.
func (p *Plugin) resetWindow() {
	p.offset = 0
	p.panel.ResetScroll()
}

// Activate stores the typed input and returns the initial command.
func (p *Plugin) Activate(input Input) tea.Cmd {
	p.input = input
	if p.status == sdk.StatusIdle || p.status == sdk.StatusError {
		p.status = sdk.StatusLoading
		return tea.Batch(p.loadOutputs(), p.timer.Start())
	}
	return nil
}

// Refresh reloads the outputs.
func (p *Plugin) Refresh() tea.Cmd {
	p.reset()
	p.status = sdk.StatusLoading
	return tea.Batch(p.loadOutputs(), p.timer.Start())
}

// Cancel aborts any in-flight terraform operation. The user left the view, so it
// also drops the result of a load, which may have arrived already, and the next
// entry loads again.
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

func (p *Plugin) loadOutputs() tea.Cmd {
	p.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelFn = cancel
	svc := p.Svc
	p.reads++
	read := p.reads
	if p.input.JSON {
		return func() tea.Msg {
			data, err := svc.OutputJSON(ctx)
			return outputJSONMsg{Data: data, Err: err, read: read}
		}
	}
	return func() tea.Msg {
		outputs, err := svc.Output(ctx)
		return OutputResultMsg{Outputs: outputs, Err: err, read: read}
	}
}

// Update processes messages and returns the updated plugin.
func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return p, p.timer.Tick()

	case outputJSONMsg:
		if msg.read != 0 && msg.read != p.reads {
			return p, nil
		}
		p.timer.Stop()
		if msg.Err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.Err.Error()
			p.Log.Debug("output.load.error", "error", msg.Err.Error(), "json", true)
		} else {
			p.status = sdk.StatusDone
			p.jsonBytes = msg.Data
			p.Log.Debug("output.load.complete", "bytes", len(msg.Data), "json", true)
		}
		return p, nil

	case OutputResultMsg:
		if msg.read != 0 && msg.read != p.reads {
			return p, nil
		}
		p.timer.Stop()
		if msg.Err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.Err.Error()
			p.filtering = false
			p.Log.Debug("output.load.error", "error", msg.Err.Error())
		} else {
			p.status = sdk.StatusDone
			p.outputs = sortedOutputs(msg.Outputs)
			p.SetFilter(p.filter)
			p.Log.Debug("output.load.complete", "outputs", len(p.outputs))
		}
		return p, nil

	}
	return p, nil
}

func sortedOutputs(m map[string]sdk.OutputValue) []sdk.OutputValue {
	if m == nil {
		return nil
	}
	result := make([]sdk.OutputValue, 0, len(m))
	for _, v := range m {
		result = append(result, v)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// Move moves the selection, or scrolls inside a selected item taller than the view.
func (p *Plugin) Move(m ui.Move) {
	p.selected = p.panel.Move(m, p.selected, len(p.filtered), p.blocks)
}

// step moves the selection by one output, without the scroll inside a tall one.
func (p *Plugin) step(m ui.Move) {
	p.selected = m.Apply(p.selected, len(p.filtered), 1)
}

// SetFilter filters outputs using fzf's FuzzyMatchV2 algorithm on the output name.
func (p *Plugin) SetFilter(filter string) {
	p.filter = filter
	p.selected = 0
	p.resetWindow()
	p.fuzzy.SetItems(p.outputs)
	p.fuzzy.SetQuery(filter)
	p.filtered = p.fuzzy.Results()
	p.Log.Debug("output.filter", "results", len(p.filtered))
}

// AppendFilter adds a character to the filter.
func (p *Plugin) AppendFilter(ch string) {
	p.SetFilter(p.filter + ch)
}

// appendText adds the printable ASCII runes to the filter and applies it once.
// "/" opens the filter and is never part of it.
func (p *Plugin) appendText(runes []rune) {
	var kept []rune
	for _, r := range runes {
		if r >= ' ' && r <= '~' && r != '/' {
			kept = append(kept, r)
		}
	}
	if len(kept) > 0 {
		p.AppendFilter(string(kept))
	}
}

// BackspaceFilter removes the last character from the filter.
func (p *Plugin) BackspaceFilter() {
	if len(p.filter) > 0 {
		p.SetFilter(p.filter[:len(p.filter)-1])
	}
}

// controlChars are DEL and C1, which encoding/json leaves raw and ui.VisibleText would replace.
var controlChars = regexp.MustCompile(`[\x7f-\x{9f}]`)

// FormatValue returns the display string for an output value, redacting sensitive values.
func FormatValue(o sdk.OutputValue) string {
	if o.Sensitive {
		return "(sensitive)"
	}
	if s, ok := o.Value.(string); ok {
		return s
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	// The value was decoded from JSON, so encoding it cannot fail.
	_ = enc.Encode(o.Value)
	return controlChars.ReplaceAllStringFunc(strings.TrimSuffix(b.String(), "\n"), func(c string) string {
		return fmt.Sprintf(`\u%04x`, []rune(c)[0])
	})
}

// View renders the output plugin's UI.
func (p *Plugin) View(width, height int) string {
	switch p.status {
	case sdk.StatusIdle:
		return sdk.StyleFaintItalic.Render("Loading outputs...")

	case sdk.StatusLoading:
		return p.openFilterLine(width) + sdk.StyleFaintItalic.Render("Loading terraform outputs... "+p.timer.FormatElapsed())

	case sdk.StatusError:
		return sdk.StyleError.Render("Error: " + p.errMsg)

	case sdk.StatusDone:
		return p.renderOutputs(width, height)

	default:
		return ""
	}
}

// openFilterLine renders the filter's input while it takes the keys, else "".
func (p *Plugin) openFilterLine(width int) string {
	if !p.filtering {
		return ""
	}
	return ui.FitLine(sdk.StyleKey.Render("/ "), p.filter, "█", width) + "\n\n"
}

func (p *Plugin) renderOutputs(width, height int) string {
	filterLine := p.openFilterLine(width)
	if !p.filtering && p.filter != "" {
		filterLine = ui.FitLine(sdk.StyleKey.Render("ᗊ: "), p.filter, "", width) + "\n\n"
	}

	if len(p.filtered) == 0 {
		return filterLine + sdk.StyleFaintItalic.Render("No outputs found.")
	}

	var rows []string
	p.blocks = nil
	for _, o := range p.filtered {
		start := len(rows)
		rows = append(rows, strings.Split(p.renderOutputRow(o), "\n")...)
		p.blocks = append(p.blocks, ui.Block{Start: start, End: len(rows)})
	}
	cursor := p.blocks[p.selected]

	count := sdk.StyleFaint.Render(fmt.Sprintf("%d outputs", len(p.filtered)))
	if len(p.filtered) != len(p.outputs) {
		count = sdk.StyleFaint.Render(fmt.Sprintf("%d/%d outputs", len(p.filtered), len(p.outputs)))
	}

	// The blank line above the count and the count itself take two rows, unless the
	// cursor's value is taller than what is left: it gets them, so its last line shows.
	listHeight, footer := height-strings.Count(filterLine, "\n")-2, "\n\n"+count
	usualHeight := listHeight
	if cursor.End-cursor.Start > listHeight {
		listHeight, footer = listHeight+2, ""
	}
	content, offset := p.panel.RenderWindow(ui.RenderWindowParams{Rows: rows, Width: width, Height: max(1, listHeight), Cursor: cursor.Start, CursorEnd: cursor.End, ScrollOffset: p.offset, PageHeight: max(1, usualHeight)})
	p.offset = offset

	return filterLine + content + footer
}

// Stdout produces stdout content for standalone/CI mode.
//
// JSON mode is a passthrough: returns the raw `terraform output -json`
// bytes captured during the output fetch. The schema is terraform's, not
// tfui's. Human-readable mode renders a key = value list.
func (p *Plugin) Stdout() ([]byte, error) {
	if p.input.JSON {
		return p.jsonBytes, nil
	}

	var b strings.Builder
	sorted := make([]sdk.OutputValue, len(p.outputs))
	copy(sorted, p.outputs)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, o := range sorted {
		fmt.Fprintf(&b, "%s = %s\n", o.Name, FormatValue(o))
	}
	return []byte(b.String()), nil
}

// Stderr surfaces a failed load, which must not pass silently once the TUI is
// gone or in headless mode.
func (p *Plugin) Stderr() []byte {
	if p.status != sdk.StatusError {
		return nil
	}
	return []byte(p.errMsg + "\n")
}

// ExitCode returns 1 if the load failed, 0 otherwise.
func (p *Plugin) ExitCode() int {
	if p.status == sdk.StatusError {
		return 1
	}
	return 0
}

// compactType puts terraform's indented type JSON on one line.
func compactType(t string) string {
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(t)); err != nil {
		return t
	}
	return b.String()
}

func (p *Plugin) renderOutputRow(o sdk.OutputValue) string {
	name := o.Name
	typeStr := sdk.StyleFaint.Render(compactType(o.Type))
	value := ui.VisibleText(FormatValue(o))
	if o.Sensitive {
		value = sdk.StyleFaintItalic.Render(value)
	}
	return fmt.Sprintf(" %s  %s  = %s", name, typeStr, value)
}
