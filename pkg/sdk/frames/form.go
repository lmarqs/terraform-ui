package frames

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// FormField represents a single field in a form.
//
// Enter and Space are independent keys. Space operates the focused field
// (toggle a checkbox, open a value editor) via OnSpace. Enter confirms — it
// runs the field's OnSelect if set, otherwise the form-level OnSubmit. A field
// binds whichever it responds to.
type FormField struct {
	// Label is the field name displayed on the left.
	Label string
	// Value returns the current display value for the field.
	Value func() string
	// Selectable indicates whether the cursor can land on this field.
	Selectable bool
	// IsAction renders the field as a distinct submit button rather than a data field.
	IsAction bool
	// OnSelect is called when Enter is pressed on this field (per-field activate,
	// e.g. opening a picker). When nil, Enter falls back to FormOpts.OnSubmit.
	OnSelect func() tea.Cmd
	// OnSpace is called when Space is pressed on this field (operate the field).
	OnSpace func() tea.Cmd
	// SpaceHint labels the Space action in the hint bar (e.g. "toggle", "edit").
	SpaceHint string
}

// FormOpts configures a FormFrame.
type FormOpts struct {
	Fields []FormField
	// OnSubmit confirms the whole form. Enter triggers it from any field whose
	// OnSelect is nil, so a settings form runs without navigating to a button.
	OnSubmit func() tea.Cmd
	// SubmitHint labels the Enter action in the hint bar when OnSubmit is set
	// (e.g. "run"). Defaults to "confirm".
	SubmitHint string
}

// FormFrame is a reusable frame that renders labeled fields with cursor navigation.
// Navigate with j/k; Space operates the focused field, Enter confirms the form.
// A form taller than its pane scrolls to the focused field.
type FormFrame struct {
	fields     []FormField
	cursor     int
	onSubmit   func() tea.Cmd
	submitHint string
	panel      *ui.ContentPanel
	offset     int
}

// NewFormFrame creates a form frame with the given options.
func NewFormFrame(opts FormOpts) *FormFrame {
	f := &FormFrame{
		fields:     opts.Fields,
		cursor:     -1,
		onSubmit:   opts.OnSubmit,
		submitHint: opts.SubmitHint,
		panel:      ui.NewContentPanel(),
	}
	// renderField has already styled the focused field.
	f.panel.SelectedStyle = func(s string, _ int) string { return s }
	// Start cursor at first selectable field
	for i, field := range f.fields {
		if field.Selectable {
			f.cursor = i
			break
		}
	}
	return f
}

func (f *FormFrame) ID() string { return "form" }

func (f *FormFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	switch keyMsg.String() {
	case "j", "down":
		f.moveDown()
	case "k", "up":
		f.moveUp()
	case "enter":
		// Enter confirms: the field's own action if it has one, else the form.
		if field, ok := f.focused(); ok && field.OnSelect != nil {
			return f, field.OnSelect()
		}
		if f.onSubmit != nil {
			return f, f.onSubmit()
		}
	case " ":
		// Space operates the focused field.
		if field, ok := f.focused(); ok && field.OnSpace != nil {
			return f, field.OnSpace()
		}
	case "esc":
		return nil, nil
	}
	return f, nil
}

// focused returns the field under the cursor, if any.
func (f *FormFrame) focused() (FormField, bool) {
	if f.cursor >= 0 && f.cursor < len(f.fields) {
		return f.fields[f.cursor], true
	}
	return FormField{}, false
}

func (f *FormFrame) moveDown() {
	for i := f.cursor + 1; i < len(f.fields); i++ {
		if f.fields[i].Selectable {
			f.cursor = i
			return
		}
	}
}

func (f *FormFrame) moveUp() {
	for i := f.cursor - 1; i >= 0; i-- {
		if f.fields[i].Selectable {
			f.cursor = i
			return
		}
	}
}

func (f *FormFrame) View(width, height int) string {
	// The App draws the view's first line in a terminal with no room for its frame.
	height = max(1, height)
	rows, first, last := f.rows(width)
	if len(rows) > height {
		rows, first, last = f.rows(ui.ContentWidth(width, true))
	}

	offset := f.offset
	// Fields above the first selectable one show only if the window returns to the top.
	if f.cursor == slices.IndexFunc(f.fields, func(field FormField) bool { return field.Selectable }) {
		offset = 0
	}

	var content string
	content, f.offset = f.panel.RenderWindow(ui.RenderWindowParams{
		Rows:         rows,
		Width:        width,
		Height:       height,
		Cursor:       first,
		CursorEnd:    last,
		ScrollOffset: offset,
	})
	return content
}

// rows returns the form's lines wrapped to width, and the span [first, last) of the
// focused field's, with first -1 when no field has the cursor.
func (f *FormFrame) rows(width int) (rows []string, first, last int) {
	first = -1
	for i, field := range f.fields {
		if field.IsAction && i > 0 && !f.fields[i-1].IsAction {
			rows = append(rows, "")
		}
		selected := i == f.cursor
		if selected {
			first = len(rows)
		}
		rows = append(rows, ui.WrapStyled(f.renderField(field, selected, width), width)...)
		if selected {
			last = len(rows)
		}
	}
	return rows, first, last
}

const (
	labelColumn = 16
	// valueRoom is what a narrow pane keeps beside the labels: the cursor, a short
	// value such as a checkbox, and the mark after it.
	valueRoom = 11
)

func (f *FormFrame) renderField(field FormField, selected bool, width int) string {
	if field.IsAction {
		return f.renderAction(field, selected)
	}

	cursor := "  "
	if selected {
		cursor = sdk.StyleKey.Render("▸ ")
	}

	column := max(0, min(labelColumn, width-valueRoom))
	label := sdk.StyleFaint.Render(fmt.Sprintf("%-*s", column, field.Label+" "))

	value := field.Value()
	if selected {
		value = sdk.StyleKey.Render(value)
	}

	suffix := ""
	if field.Selectable {
		suffix = "  " + sdk.StyleFaint.Render("▸")
	}

	return cursor + label + value + suffix
}

func (f *FormFrame) renderAction(field FormField, selected bool) string {
	label := field.Value()
	if selected {
		return sdk.StyleKey.Render("▸ " + label)
	}
	return "  " + sdk.StyleFaint.Render(label)
}

func (f *FormFrame) Hints() []sdk.KeyHint {
	hints := []sdk.KeyHint{{Key: "↑↓", Description: "navigate"}}
	if field, ok := f.focused(); ok && field.OnSpace != nil {
		desc := field.SpaceHint
		if desc == "" {
			desc = "select"
		}
		hints = append(hints, sdk.KeyHint{Key: "Space", Description: desc})
	}
	// Enter confirms: a form-level submit ("run"), else per-field select.
	if f.onSubmit != nil {
		desc := f.submitHint
		if desc == "" {
			desc = "confirm"
		}
		hints = append(hints, sdk.KeyHint{Key: "Enter", Description: desc})
	} else {
		hints = append(hints, sdk.HintSelect)
	}
	return append(hints, sdk.HintCancel)
}
