package ui

import "strings"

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

// ClipHeight returns the first height lines of content. Without it a pane with no
// frame loses its top rows, which the terminal drops.
func ClipHeight(content string, height int) string {
	if height <= 0 {
		return ""
	}
	lines := strings.Split(content, "\n")
	return strings.Join(lines[:min(len(lines), height)], "\n")
}
