package sdk

import "testing"

func TestPrintable_GivenCharactersThatDoNotPrint_ShouldEscapeThem(t *testing.T) {
	for text, want := range map[string]string{
		"i-0abc/é 日本":           "i-0abc/é 日本",
		"first\nsecond\tthird":  `first\nsecond\tthird`,
		"\x1b[31mred":           `\x1b[31mred`,
		"right\u202eleft":       `right\u202eleft`,
		"no\u00a0break":         `no\u00a0break`,
		"zero\u200bwidth":       `zero\u200bwidth`,
		`it's a "quoted" C:\id`: `it's a "quoted" C:\id`,
	} {
		if got := Printable(text); got != want {
			t.Errorf("Printable(%q) = %q, want %q", text, got, want)
		}
	}
}
