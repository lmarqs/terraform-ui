package sdk

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// RenderAttributeDiffs renders every attribute for mutation inspection. A sensitive one
// shows its values only when revealed names it; "" reveals none, not even an attribute without a name.
func RenderAttributeDiffs(diffs []AttributeDiff, revealed string) string {
	var b strings.Builder
	for _, diff := range diffs {
		label := Printable(diff.Key)
		if diff.Sensitive && (revealed == "" || diff.Key != revealed) {
			fmt.Fprintf(&b, "  %s: (sensitive)\n", label)
			continue
		}
		if diff.Sensitive {
			label += " (sensitive)"
		}
		if diff.ForcesNew {
			label += " (forces new)"
		}
		fmt.Fprintf(&b, "  %s:\n", label)
		if lines, ok := lineDiff(diff.OldValue, diff.NewValue); ok {
			for _, line := range lines {
				fmt.Fprintf(&b, "    %s\n", line)
			}
			continue
		}
		fmt.Fprintf(&b, "    - %s\n", Printable(diff.OldValue))
		fmt.Fprintf(&b, "    + %s\n", Printable(diff.NewValue))
	}
	return b.String()
}

// compactRowFixedWidth is the width of a compact row outside its key, values and suffix:
// a four-space indent, ": " after the key and " → " between the values.
const compactRowFixedWidth = 9

// RenderCompactAttributeDiffs renders two paths and an overflow count for a resource row.
func RenderCompactAttributeDiffs(diffs []AttributeDiff, width int) []string {
	if width <= 0 {
		return nil
	}
	var rows []string
	for _, diff := range diffs[:min(2, len(diffs))] {
		key, suffix := Printable(diff.Key), ""
		if diff.ForcesNew {
			suffix = " (forces new)"
		}
		value := "(sensitive)"
		if !diff.Sensitive {
			oldValue := Printable(strings.ReplaceAll(diff.OldValue, "\n", " "))
			newValue := Printable(strings.ReplaceAll(diff.NewValue, "\n", " "))
			budget := max(0, width-ansi.StringWidth(key)-compactRowFixedWidth-len(suffix))
			oldWidth := min(ansi.StringWidth(oldValue), budget/2)
			newWidth := max(0, budget-oldWidth)
			if oldValue == "(known after apply)" {
				oldWidth = len(oldValue)
			}
			if newValue == "(known after apply)" {
				newWidth = len(newValue)
			}
			value = ansi.Truncate(oldValue, oldWidth, "…") + " → " + ansi.Truncate(newValue, newWidth, "…")
		}
		value += suffix
		line := "    " + key + ": " + value
		if ansi.StringWidth(line) > width {
			rows = append(rows, strings.Split(ansi.Hardwrap("    "+key+suffix+":", width, false), "\n")...)
			rows = append(rows, strings.Split(ansi.Hardwrap("    "+strings.TrimSuffix(value, suffix), width, false), "\n")...)
		} else {
			rows = append(rows, line)
		}

	}

	if len(diffs) > 2 {
		rows = append(rows, ansi.Truncate(fmt.Sprintf("    +%d more", len(diffs)-2), max(0, width), ""))
	}
	return rows
}
