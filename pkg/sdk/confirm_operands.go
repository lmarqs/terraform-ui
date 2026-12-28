package sdk

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxSkippedNames = 2
	cutWidth        = 110
)

// BatchAction words the messages of an action on several resources.
type BatchAction struct {
	Changed  string // what the action does to them, e.g. "tainted"
	question string
}

var (
	BatchTaint   = BatchAction{Changed: "tainted", question: "Taint %s? (will recreate on next apply)"}
	BatchUntaint = BatchAction{Changed: "untainted", question: "Untaint %s?"}
	BatchRemove  = BatchAction{Changed: "removed", question: "Remove %s from state?"}
)

// Confirm asks to run the action on addresses. The question names a single address,
// or counts several, which its lines list in the order given.
func (a BatchAction) Confirm(addresses []string, onYes func() tea.Cmd) InputRequest {
	shown := make([]string, len(addresses))
	for i, address := range addresses {
		shown[i] = EscapeOperand(address)
	}
	request := InputConfirm(fmt.Sprintf(a.question, NameOrCount(shown)), onYes)
	if len(shown) > 1 {
		request.Lines = indented(shown)
	}
	return request
}

// NameOrCount returns the only address, or how many there are.
func NameOrCount(addresses []string) string {
	if len(addresses) == 1 {
		return addresses[0]
	}
	return fmt.Sprintf("%d resources", len(addresses))
}

// indented sets each address apart from the rows it wraps onto, which start at the edge.
func indented(addresses []string) []string {
	lines := make([]string, len(addresses))
	for i, address := range addresses {
		lines[i] = "  " + address
	}
	return lines
}

// ConfirmSkipped names the first few pins that the confirmed action leaves out,
// one line each with the reason, and counts the rest. It is empty without pins.
func ConfirmSkipped(reason string, pins []string) string {
	var lines []string
	for _, pin := range pins[:min(len(pins), maxSkippedNames)] {
		lines = append(lines, reason+": "+cutAddress(EscapeOperand(pin)))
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

// EscapeOperand returns operand as a confirmation shows it: a character that draws as
// nothing, or as a space without being one, as \x{hex}, and a byte that is not text as
// \x{byte hex}. A backslash before "x{" is escaped too, so no two operands show alike.
// Terraform gets the operand itself.
func EscapeOperand(operand string) string {
	var shown strings.Builder
	for i, r := range operand {
		_, size := utf8.DecodeRuneInString(operand[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&shown, `\x{byte %x}`, operand[i])
		case !unicode.IsPrint(r), strings.HasPrefix(operand[i:], `\x{`):
			fmt.Fprintf(&shown, `\x{%x}`, r)
		default:
			shown.WriteRune(r)
		}
	}
	return shown.String()
}
