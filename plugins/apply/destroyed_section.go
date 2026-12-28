package apply

import (
	"fmt"
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const (
	destroyedLimit   = 10
	destroyedHeading = "Destroys or replaces:"
)

// destroyedList names, in rows of width, the first instances a plan destroys or
// replaces and counts the rest. whole is false when a character wider than a row is
// missing from them, so that they name something else.
func destroyedList(labels []string, width int) (rows []string, whole bool) {
	lines := []string{destroyedHeading}
	for _, label := range labels[:min(len(labels), destroyedLimit)] {
		lines = append(lines, "  "+label)
	}
	if rest := len(labels) - destroyedLimit; rest > 0 {
		lines = append(lines, fmt.Sprintf("  … and %d more", rest))
	}
	rows = wrapRows(width, lines...)
	return rows, strings.Join(rows, "") == strings.Join(lines, "")
}

func wrapRows(width int, lines ...string) []string {
	var rows []string
	for _, line := range lines {
		rows = append(rows, ui.WrapStyled(line, width)...)
	}
	return rows
}
