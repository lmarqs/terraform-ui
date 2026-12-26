package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const minListRows = 3

// HeightBudget returns the rows of a list that starts total rows above the bottom
// of its pane and has deductions rows drawn under it. The list keeps three rows at
// the cost of what is under it, but never more than the pane has: a row past the
// bottom is never drawn, so the cursor would scroll onto it unseen.
func HeightBudget(total int, deductions ...int) int {
	rest := total
	for _, d := range deductions {
		rest -= d
	}
	return max(rest, min(minListRows, total), 0)
}

// FitLine joins before, text and after in one line of at most width cells. When they do not
// fit, an ellipsis takes the place of the start of text, which is plain, so that its end
// stays in view. A line above a list uses it: the frame would wrap a wider one, and push
// rows out of the pane.
func FitLine(before, text, after string, width int) string {
	if over := ansi.StringWidth(before+text+after) - width; over > 0 {
		text = "…" + scrollLeft(text, over+1)
	}
	return ansi.Truncate(before+text+after, max(0, width), "")
}

// ClipHeight returns the first height lines of content. Without it a pane with no
// frame loses its top rows, which the terminal drops.
func ClipHeight(content string, height int) string {
	if height <= 0 {
		return ""
	}
	lines := strings.Split(content, "\n")
	return strings.Join(lines[:min(len(lines), height)], "\n")
}
