package sdk

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// A confirmation cannot scroll, so all of it has to fit an 80x24 screen: 78 cells
// between the padding of the status bar, and 24 rows less the App's header (3) and
// footer (1).
const (
	confirmWidth = 78
	confirmRows  = 20

	maxSkippedNames = 2
	cutWidth        = 110
)

// fitsScreen wraps text as the status bar does. The width counts too: lipgloss lets
// a long word of wide characters run past it, where the terminal cuts it off.
func fitsScreen(text string) bool {
	width, rows := lipgloss.Size(lipgloss.NewStyle().Width(confirmWidth).Render(text))
	return width <= confirmWidth && rows <= confirmRows
}

// confirmFits measures the confirmation with the longest wording any action gives it.
func confirmFits(skipped, subject string, names []string) bool {
	question := "Taint " + subject + "? (will recreate on next apply)"
	if skipped != "" {
		question = skipped + "\n" + question
	}
	return fitsScreen(strings.Join(append([]string{question}, names...), "\n") + " (y/n) █")
}

// linesThatFit returns all the lines, or as many of the first ones as fit together
// with the line that counts the rest, which more words.
func linesThatFit(lines []string, more string, fits func([]string) bool) []string {
	if fits(lines) {
		return lines
	}
	fitting := []string{fmt.Sprintf(more, len(lines))}
	for n := 1; n < len(lines); n++ {
		next := append(slices.Clone(lines[:n]), fmt.Sprintf(more, len(lines)-n))
		if !fits(next) {
			break
		}
		fitting = next
	}
	return fitting
}

func indented(addresses []string) []string {
	lines := make([]string, len(addresses))
	for i, address := range addresses {
		lines[i] = "  " + address
	}
	return lines
}

func countResources(addresses []string) string {
	return fmt.Sprintf("%d resources", len(addresses))
}

// ConfirmNamesAll reports whether ConfirmOperands names every address whole. When
// it does not, the list the user came from has to show them. skipped is the
// ConfirmSkipped text that the confirmation starts with.
func ConfirmNamesAll(addresses []string, skipped string) bool {
	if len(addresses) == 1 {
		return confirmFits(skipped, addresses[0], nil)
	}
	return confirmFits(skipped, countResources(addresses), indented(addresses))
}

// ConfirmOperands words the operands of a confirmation: subject goes into its
// question ("aws_instance.web", "30 resources"), and names, which goes under the
// question, lists several operands, one indented line each. When they do not all
// fit the screen below skipped, it names as many as do and counts the rest. marked
// holds the leading addresses, which the list the user came from shows as pinned
// rows; the others are named first, because the user can find them nowhere else.
// Without marked ones no list can show the rest, so it names every operand in full.
func ConfirmOperands(addresses, marked []string, skipped string) (subject, names string) {
	if len(addresses) == 1 {
		if len(marked) == 0 || ConfirmNamesAll(addresses, skipped) {
			return addresses[0], ""
		}
		return cutAddress(addresses[0]), ""
	}
	lines := indented(addresses)
	if len(marked) > 0 {
		lines = operandLines(addresses, marked, skipped)
	}
	return countResources(addresses), strings.Join(lines, "\n")
}

func operandLines(addresses, marked []string, skipped string) []string {
	unlistedFirst := slices.Concat(addresses[len(marked):], marked)
	return linesThatFit(indented(unlistedFirst), "  and %d more, marked as pinned in the list", func(lines []string) bool {
		return confirmFits(skipped, countResources(addresses), lines)
	})
}

// RefuseUnlisted answers a batch with an unlisted operand that its confirmation
// would leave out or cut: the user could see that one nowhere in full. It is nil
// for a batch that can go on. changed is what the batch would have done, e.g.
// "untainted"; the other arguments are those of ConfirmOperands.
func RefuseUnlisted(changed string, addresses, marked []string, skipped string) tea.Cmd {
	unlisted := addresses[len(marked):]
	if len(unlisted) == 0 || ConfirmNamesAll(addresses, skipped) {
		return nil
	}
	if len(marked) > 0 && len(operandLines(addresses, marked, skipped)) > len(unlisted) {
		return nil
	}
	pins := fmt.Sprintf("%d pins match", len(unlisted))
	if len(unlisted) == 1 {
		pins = "1 pin matches"
	}
	reason := fmt.Sprintf("Nothing %s: %s nothing in the list, and a confirmation that fits 80x24 cannot name every one in full\n", changed, pins)
	cut := make([]string, len(unlisted))
	for i, address := range unlisted {
		cut[i] = "  " + cutAddress(address)
	}
	reason += strings.Join(linesThatFit(cut, "  and %d more", func(lines []string) bool {
		return fitsScreen(reason + strings.Join(lines, "\n"))
	}), "\n")
	return func() tea.Msg { return ActionRefusedMsg{Reason: reason} }
}

// ConfirmSkipped names the first few pins that the confirmed action leaves out,
// one line each with the reason, and counts the rest. It is empty without pins.
func ConfirmSkipped(reason string, pins []string) string {
	var lines []string
	for _, pin := range pins[:min(len(pins), maxSkippedNames)] {
		lines = append(lines, reason+": "+cutAddress(pin))
	}
	if rest := len(pins) - maxSkippedNames; rest > 0 {
		lines = append(lines, fmt.Sprintf("%s: and %d more", reason, rest))
	}
	return strings.Join(lines, "\n")
}

// cutAddress cuts the middle out of a long address: its end holds the resource
// name and the instance key, which tell it from its siblings.
func cutAddress(address string) string {
	if ansi.StringWidth(address) <= cutWidth {
		return address
	}
	half := (cutWidth - 1) / 2
	runes := []rune(address)
	start := len(runes)
	for width := 0; ; start-- {
		width += ansi.StringWidth(string(runes[start-1]))
		if width > half {
			break
		}
	}
	return ansi.Truncate(address, half, "") + "…" + string(runes[start:])
}
