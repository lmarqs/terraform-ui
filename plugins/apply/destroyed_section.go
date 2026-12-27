package apply

import (
	"fmt"

	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const (
	destroyedLimit   = 10
	destroyedHeading = "Destroys or replaces:"
)

// destroyedList names, in rows of width, the first instances a plan destroys or
// replaces and counts the rest.
func destroyedList(labels []string, width int) []string {
	lines := []string{destroyedHeading}
	for _, label := range labels[:min(len(labels), destroyedLimit)] {
		lines = append(lines, "  "+label)
	}
	if rest := len(labels) - destroyedLimit; rest > 0 {
		lines = append(lines, fmt.Sprintf("  … and %d more", rest))
	}
	return wrapRows(width, lines...)
}

func wrapRows(width int, lines ...string) []string {
	var rows []string
	for _, line := range lines {
		rows = append(rows, ui.WrapStyled(line, width)...)
	}
	return rows
}
