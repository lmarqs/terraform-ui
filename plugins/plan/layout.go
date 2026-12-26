package plan

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// paneLayout is what a pane draws around its body, and the rows left for the body.
type paneLayout struct {
	header, footer, bar []string
	separator           string
	height, bodyRows    int
}

// layoutPane puts a blank line between the header, the body, the footer and the
// action bar. A pane too short for that and a readable body gives up the blank
// lines, then the body down to one row, then the end of the footer. The action bar
// goes only where it would leave the body no row.
func layoutPane(height int, header, footer, bar []string) paneLayout {
	fixed, gaps := 0, 0
	for _, part := range [][]string{header, footer, bar} {
		if len(part) > 0 {
			fixed += len(part)
			gaps++
		}
	}
	rows := ui.HeightBudget(height, fixed, gaps)
	if rows <= height-fixed-gaps {
		return paneLayout{header, footer, bar, "\n\n", height, rows}
	}
	if height <= len(header)+len(bar) {
		bar = nil
	}
	room := max(height-len(header)-len(bar), 0)
	footer = footer[:min(len(footer), max(room-1, 0))]
	return paneLayout{header, footer, bar, "\n", height, room - len(footer)}
}

func (l paneLayout) render(body string) string {
	var parts []string
	for _, part := range []string{strings.Join(l.header, "\n"), body, strings.Join(l.footer, "\n"), strings.Join(l.bar, "\n")} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return ui.ClipHeight(strings.Join(parts, l.separator), l.height)
}

// barRows is the action bar without the blank line above it, which paneLayout draws.
func barRows(actions []ui.ActionChip, width int) []string {
	bar := strings.TrimLeft(ui.RenderActionsBar(actions, width), "\n")
	if bar == "" {
		return nil
	}
	return []string{bar}
}

// wrapFooter breaks each line at its words, as the frame does with a line wider
// than the pane, so that the rows it takes are known.
func wrapFooter(width int, lines ...string) []string {
	var rows []string
	for _, line := range lines {
		if line == "" {
			continue
		}
		if lipgloss.Width(line) > width {
			line = lipgloss.NewStyle().Width(width).Render(line)
		}
		rows = append(rows, strings.Split(line, "\n")...)
	}
	return rows
}
