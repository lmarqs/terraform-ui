package apply

import (
	"fmt"
	"slices"

	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const (
	destroyedLimit   = 10
	destroyedHeading = "Destroys or replaces:"
)

// destroyedSection names, in rows of width, the instances a plan destroys or
// replaces and counts those it leaves out. It passes over an address that does not
// fit in room, so that a later one can. It is nil when none fits.
func destroyedSection(labels []string, width, room int) []string {
	var named, section []string
	for _, label := range labels {
		if len(named) == destroyedLimit {
			break
		}
		next := append(slices.Clone(named), label)
		if rows := fitDestroyed(next, len(labels)-len(next), width, room); rows != nil {
			named, section = next, rows
		}
	}
	return section
}

// fitDestroyed returns the roomiest wording of named and the count of the rest that
// fits in room, or nil. The heading shares a row before it goes.
func fitDestroyed(named []string, rest, width, room int) []string {
	listed := make([]string, len(named))
	for i, label := range named {
		listed[i] = "  " + label
	}
	headed := append([]string{destroyedHeading}, listed...)
	inline := append([]string{destroyedHeading + " " + named[0]}, listed[1:]...)
	for _, lines := range [][]string{headed, inline, listed} {
		rows := wrapRows(width, lines...)
		if rest > 0 {
			rows = appendCount(rows, fmt.Sprintf("  … and %d more", rest), width, room)
		}
		if len(rows) <= room {
			return rows
		}
	}
	return nil
}

// appendCount puts count on rows of its own, or at the end of the last one when the rows
// already take the whole room.
func appendCount(rows []string, count string, width, room int) []string {
	last := len(rows) - 1
	if joined := rows[last] + count[1:]; len(rows) == room && lipgloss.Width(joined) <= width {
		return append(rows[:last], joined)
	}
	return append(rows, wrapRows(width, count)...)
}

func wrapRows(width int, lines ...string) []string {
	var rows []string
	for _, line := range lines {
		rows = append(rows, ui.WrapStyled(line, width)...)
	}
	return rows
}
