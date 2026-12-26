package sdk

import (
	"fmt"
	"strings"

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

// ConfirmOperands words the operands of a confirmation: subject goes into its
// question ("aws_instance.web", "30 resources"), and names lists the first few
// of several operands, one indented line each, and counts the rest. marked says
// that the list the user came from marks every operand as pinned.
func ConfirmOperands(addresses []string, marked bool) (subject, names string) {
	if len(addresses) == 1 {
		return shortenAddress(addresses[0], maxSubjectWidth), ""
	}
	var lines []string
	for _, address := range addresses[:min(len(addresses), maxConfirmedNames)] {
		lines = append(lines, "  "+shortenAddress(address, maxListedWidth))
	}
	if rest := len(addresses) - maxConfirmedNames; rest > 0 {
		more := fmt.Sprintf("  and %d more", rest)
		if marked {
			more += ", marked as pinned in the list"
		}
		lines = append(lines, more)
	}
	return fmt.Sprintf("%d resources", len(addresses)), strings.Join(lines, "\n")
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
