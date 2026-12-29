package sdk

import (
	"strconv"
	"strings"
	"unicode"
)

// Printable escapes the characters of text that do not print, such as a line
// break, so that it stays on one row and cannot drive the terminal.
func Printable(text string) string {
	var b strings.Builder
	for _, r := range text {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
	}
	return b.String()
}
