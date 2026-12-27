package chdir

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// selectedMark stands before a line of the selected member. The other lines have an indent
// as wide in its place.
const selectedMark = "▸ "

// selectedTag cannot come from a path: the panel removes control characters from the rows it wraps.
const selectedTag = "\x00"

type listFrame struct {
	plugin *Plugin
	panel  *ui.ContentPanel
	offset int
}

// newListFrame returns the picker. It always wraps, so that a long path shows whole.
func newListFrame(p *Plugin) *listFrame {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, _ int) string { return selectedTag + sdk.StyleSelected.Render(selectedMark+s) }
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	return &listFrame{plugin: p, panel: panel}
}

func (f *listFrame) ID() string { return "list" }

func (f *listFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if move := ui.MoveFor(keyMsg); move != ui.MoveNone {
		f.plugin.cursor.MoveTo(f.panel.Move(move, f.plugin.cursor.Pos(), len(f.plugin.members), nil))
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		return nil, nil
	case "enter":
		return f, f.plugin.selectMember()
	}
	return f, nil
}

func (f *listFrame) View(width, height int) string {
	p := f.plugin
	if len(p.members) == 0 {
		return sdk.StyleFaintItalic.Render("No chdir members configured.")
	}

	content, offset := f.panel.RenderWindow(ui.RenderWindowParams{
		Rows:         p.members,
		Width:        width - ansi.StringWidth(selectedMark),
		Height:       height,
		Cursor:       p.cursor.Pos(),
		ScrollOffset: f.offset,
	})
	f.offset = offset

	lines := strings.Split(content, "\n")
	for i, line := range lines {
		marked, selected := strings.CutPrefix(line, selectedTag)
		if selected {
			lines[i] = marked
			continue
		}
		lines[i] = "  " + line
	}
	return strings.Join(lines, "\n")
}

func (f *listFrame) Hints() []sdk.KeyHint {
	return []sdk.KeyHint{
		{Key: "enter", Description: "select"},
		{Key: "esc", Description: "back"},
	}
}
