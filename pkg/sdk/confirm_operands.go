package sdk

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// The limits below keep a whole confirmation, which cannot scroll, on an 80x24
// screen. Two neighbouring lines of wrapped text hold more than the 78 cells of
// one, so a listed name with its label never takes more than three lines: 5 names,
// 2 skipped pins, the line that counts the rest of each and the question take 24.
const (
	maxConfirmedNames = 5
	maxSkippedNames   = 2
	maxListedWidth    = 110
	maxSubjectWidth   = 600
)

// ConfirmNamesAll reports whether ConfirmOperands names every address whole. When
// it does not, the list the user came from has to show them.
func ConfirmNamesAll(addresses []string) bool {
	if len(addresses) == 1 {
		return ansi.StringWidth(addresses[0]) <= maxSubjectWidth
	}
	return len(addresses) <= maxConfirmedNames &&
		!slices.ContainsFunc(addresses, func(a string) bool { return ansi.StringWidth(a) > maxListedWidth })
}

// ConfirmOperands words the operands of a confirmation: subject goes into its
// question ("aws_instance.web", "30 resources"), and names lists the first few
// of several operands, one indented line each, and counts the rest. marked holds
// the operands that the list the user came from shows as pinned rows; the others
// are named first, because the user can find them nowhere else. Without marked
// ones no list can show the rest, so it names every operand in full.
func ConfirmOperands(addresses, marked []string) (subject, names string) {
	if len(marked) == 0 {
		if len(addresses) == 1 {
			return addresses[0], ""
		}
		return fmt.Sprintf("%d resources", len(addresses)), "  " + strings.Join(addresses, "\n  ")
	}
	if len(addresses) == 1 {
		return shortenAddress(addresses[0], maxSubjectWidth), ""
	}
	isMarked := make(map[string]bool, len(marked))
	for _, address := range marked {
		isMarked[address] = true
	}
	var ordered, shown []string
	for _, address := range addresses {
		if isMarked[address] {
			shown = append(shown, address)
		} else {
			ordered = append(ordered, address)
		}
	}
	lines := firstNames(append(ordered, shown...))
	if rest := len(addresses) - maxConfirmedNames; rest > 0 {
		lines = append(lines, fmt.Sprintf("  and %d more, marked as pinned in the list", rest))
	}
	return fmt.Sprintf("%d resources", len(addresses)), strings.Join(lines, "\n")
}

func firstNames(addresses []string) []string {
	var lines []string
	for _, address := range addresses[:min(len(addresses), maxConfirmedNames)] {
		lines = append(lines, "  "+shortenAddress(address, maxListedWidth))
	}
	return lines
}

// RefuseUnlisted answers a batch with an unlisted pin that its confirmation would
// leave out or cut: the user could see that pin nowhere in full. It is nil for a
// batch that can go on. changed is what the batch would have done, e.g.
// "untainted", and operands counts the whole batch, listed ones included.
func RefuseUnlisted(changed string, unlisted []string, operands int) tea.Cmd {
	limit := maxListedWidth
	if operands == 1 {
		limit = maxSubjectWidth
	}
	rest := len(unlisted) - maxConfirmedNames
	if rest <= 0 && !slices.ContainsFunc(unlisted, func(a string) bool { return ansi.StringWidth(a) > limit }) {
		return nil
	}
	pins := fmt.Sprintf("%d pins match", len(unlisted))
	if len(unlisted) == 1 {
		pins = "1 pin matches"
	}
	reason := fmt.Sprintf("Nothing %s: %s nothing in the list, and a confirmation cannot name every one in full\n%s",
		changed, pins, strings.Join(firstNames(unlisted), "\n"))
	if rest > 0 {
		reason += fmt.Sprintf("\n  and %d more", rest)
	}
	return func() tea.Msg { return ActionRefusedMsg{Reason: reason} }
}

// ConfirmSkipped names the first few pins that the confirmed action leaves out,
// one line each with the reason, and counts the rest. It is empty without pins.
func ConfirmSkipped(reason string, pins []string) string {
	var lines []string
	for _, pin := range pins[:min(len(pins), maxSkippedNames)] {
		lines = append(lines, reason+": "+shortenAddress(pin, maxListedWidth))
	}
	if rest := len(pins) - maxSkippedNames; rest > 0 {
		lines = append(lines, fmt.Sprintf("%s: and %d more", reason, rest))
	}
	return strings.Join(lines, "\n")
}

// shortenAddress cuts the middle out of a long address: its end holds the
// resource name and the instance key, which tell it from its siblings.
func shortenAddress(address string, limit int) string {
	if ansi.StringWidth(address) <= limit {
		return address
	}
	half := (limit - 1) / 2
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
