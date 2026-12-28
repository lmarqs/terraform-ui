package apply

import (
	"fmt"
	"slices"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const (
	destroyedLimit   = 10
	destroyedHeading = "Destroys or replaces:"
)

// destroyedList names, in rows of width, the first instances a plan destroys or
// replaces and counts the rest. whole is false when a character wider than a row makes
// one too wide.
func destroyedList(labels []string, width int) (rows []string, whole bool) {
	rows = wrapRows(width, destroyedHeading)
	for _, label := range labels[:min(len(labels), destroyedLimit)] {
		rows = append(rows, ui.WrapMarked("  "+label, width)...)
	}
	if rest := len(labels) - destroyedLimit; rest > 0 {
		rows = append(rows, wrapRows(width, fmt.Sprintf("  … and %d more", rest))...)
	}
	return rows, !slices.ContainsFunc(rows, func(row string) bool { return ansi.StringWidth(row) > width })
}

func wrapRows(width int, lines ...string) []string {
	var rows []string
	for _, line := range lines {
		rows = append(rows, ui.WrapStyled(line, width)...)
	}
	return rows
}
