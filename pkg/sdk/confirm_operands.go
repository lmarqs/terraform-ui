package sdk

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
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

// blankGlyphs draw an empty cell, or nothing, although their Unicode properties are those
// of visible characters: the Braille blank, the Egyptian blanks, the Khitan filler and
// the musical null notehead.
var blankGlyphs = []rune{0x2800, 0x13441, 0x13442, 0x16fe4, 0x1d159}

// drawsNothing reports whether r leaves no mark, or only a space without being one. The
// characters that Unicode lets a font ignore are not printable, or in the two tables.
func drawsNothing(r rune) bool {
	return !unicode.IsPrint(r) ||
		unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) ||
		slices.Contains(blankGlyphs, r)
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
		case drawsNothing(r), strings.HasPrefix(operand[i:], `\x{`):
			fmt.Fprintf(&shown, `\x{%x}`, r)
		default:
			shown.WriteRune(r)
		}
	}
	return shown.String()
}
