package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// scrolledLines are the lines an open question shows in place of the view, wrapped so
// that each shows whole.
type scrolledLines struct {
	rows   []string
	panel  *sdkui.ContentPanel
	offset int
}

func newScrolledLines(rows []string) *scrolledLines {
	panel := sdkui.NewContentPanel()
	panel.MarkWraps = true
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	return &scrolledLines{rows: rows, panel: panel}
}

func (l *scrolledLines) scroll(key tea.KeyMsg) {
	l.offset = l.panel.ScrollText(sdkui.MoveFor(key), l.offset, len(l.rows))
}

func (l *scrolledLines) fit(width, height int) bool {
	return l.panel.TextFits(l.rows, width, height)
}

func (l *scrolledLines) view(width, height int) string {
	content, top, _ := l.panel.RenderText(l.rows, width, height, l.offset)
	l.offset = top
	return content
}
