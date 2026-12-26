package chdir

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

type listFrame struct {
	plugin *Plugin
	panel  *ui.ContentPanel
	offset int
}

// newListFrame returns the picker. It always wraps, so that a long path shows whole.
func newListFrame(p *Plugin) *listFrame {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, _ int) string { return sdk.StyleSelected.Render(s) }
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

	rows := make([]string, len(p.members))
	for i, member := range p.members {
		rows[i] = "  " + member
	}
	rows[p.cursor.Pos()] = "▸ " + p.members[p.cursor.Pos()]

	content, offset := f.panel.RenderWindow(ui.RenderWindowParams{
		Rows:         rows,
		Width:        width,
		Height:       height,
		Cursor:       p.cursor.Pos(),
		ScrollOffset: f.offset,
	})
	f.offset = offset
	return content
}

func (f *listFrame) Hints() []sdk.KeyHint {
	return []sdk.KeyHint{
		{Key: "enter", Description: "select"},
		{Key: "esc", Description: "back"},
	}
}
