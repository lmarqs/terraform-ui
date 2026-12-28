package sdk_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func addresses(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("aws_x.w[%d]", i)
	}
	return out
}

func TestBatchAction_Confirm(t *testing.T) {
	long := `module.app["` + strings.Repeat("界", 1000) + `"].aws_x.web`
	for _, tc := range []struct {
		name      string
		action    sdk.BatchAction
		addresses []string
		prompt    string
		lines     []string
	}{
		{"one", sdk.BatchTaint, addresses(1), "Taint aws_x.w[0]? (will recreate on next apply) (y/n)", nil},
		{"one long address", sdk.BatchRemove, []string{long}, "Remove " + long + " from state? (y/n)", nil},
		{"several, in the order given", sdk.BatchUntaint, []string{"b.b", long, "a.a"}, "Untaint 3 resources? (y/n)", []string{"  b.b", "  " + long, "  a.a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			request := tc.action.Confirm(tc.addresses, func() tea.Cmd { ran = true; return nil })

			if request.Mode != sdk.InputRequestBool || request.Prompt != tc.prompt || !slices.Equal(request.Lines, tc.lines) {
				t.Errorf("Confirm() = %q with the lines %q, want %q with %q", request.Prompt, request.Lines, tc.prompt, tc.lines)
			}
			if request.Callback("n"); ran {
				t.Error("no runs the action")
			}
			if request.Callback("y"); !ran {
				t.Error("yes does not run the action")
			}
		})
	}
}

func TestConfirmSkipped(t *testing.T) {
	for count, want := range map[int]string{
		0: "",
		2: "Kept: aws_x.w[0]\nKept: aws_x.w[1]",
		5: "Kept: aws_x.w[0]\nKept: aws_x.w[1]\nKept: and 3 more",
	} {
		if got := sdk.ConfirmSkipped("Kept", addresses(count)); got != want {
			t.Errorf("ConfirmSkipped(%d pins) = %q, want %q", count, got, want)
		}
	}
}

func TestConfirmSkipped_GivenALongAddress_ShouldCutItsMiddle(t *testing.T) {
	for _, key := range []string{strings.Repeat("k", 1600), strings.Repeat("界", 800)} {
		got := sdk.ConfirmSkipped("Kept", []string{`module.app["` + key + `"].aws_x.web[7]`})
		if !strings.HasPrefix(got, `Kept: module.app["`) || !strings.HasSuffix(got, `"].aws_x.web[7]`) || !strings.Contains(got, "…") {
			t.Errorf("cut address = %q, want its start and end around …", got)
		}
		if width := ansi.StringWidth(strings.TrimPrefix(got, "Kept: ")); width > 110 {
			t.Errorf("cut address takes %d cells, want at most 110", width)
		}
	}
}

func TestEscapeOperand_ShouldShowWhatDrawsAsNothingOrAsASpace(t *testing.T) {
	for operand, want := range map[string]string{
		`a.b["x \"y\" ↵ 界"]`: `a.b["x \"y\" ↵ 界"]`,
		`a.b["\t\\x"]`:       `a.b["\t\\x"]`,
		"a\tb":               `a\x{9}b`,
		"a\x00\x1b[2J\x7fb":  `a\x{0}\x{1b}[2J\x{7f}b`,
		"a\nb":               `a\x{a}b`,
		"a\u0085b":           `a\x{85}b`,
		"a\x85b":             `a\x{byte 85}b`,
		"a\u00a0b":           `a\x{a0}b`,
		"a\u200b\u202eb":     `a\x{200b}\x{202e}b`,
		`a\x{9}b`:            `a\x{5c}x{9}b`,
		"a\\\tb":             `a\\x{9}b`,
	} {
		if got := sdk.EscapeOperand(operand); got != want {
			t.Errorf("EscapeOperand(%q) = %s, want %s", operand, got, want)
		}
	}
}

func TestEscapeOperand_GivenTwoOperands_ShouldNeverShowThemAlike(t *testing.T) {
	parts := []string{"\\", "x", "{", "9", "}", "\t", "5c", "byte ", "\x85", "\u0085"}
	shown := map[string]string{}
	var visit func(operand string, left int)
	visit = func(operand string, left int) {
		got := sdk.EscapeOperand(operand)
		if other, taken := shown[got]; taken && other != operand {
			t.Fatalf("%q and %q both show as %s", other, operand, got)
		}
		shown[got] = operand
		if left == 0 {
			return
		}
		for _, part := range parts {
			visit(operand+part, left-1)
		}
	}
	visit("", 5)
}

func TestConfirmSkipped_GivenATab_ShouldShowItEscaped(t *testing.T) {
	if got, want := sdk.ConfirmSkipped("Kept", []string{"a\tb"}), `Kept: a\x{9}b`; got != want {
		t.Errorf("ConfirmSkipped = %q, want %q", got, want)
	}
}

// blankGlyphs have a glyph of their own that is empty, which no Unicode property says.
var blankGlyphs = []rune{0x2800, 0x13441, 0x13442, 0x16fe4, 0x1d159}

func TestEscapeOperand_GivenAnyCharacter_ShouldEscapeExactlyWhatDrawsNothingOrBlank(t *testing.T) {
	assigned := []*unicode.RangeTable{unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Zs, unicode.Other_Default_Ignorable_Code_Point}
	invisible := []*unicode.RangeTable{unicode.C, unicode.Z, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		escaped := fmt.Sprintf(`a\x{%x}b`, r)
		want := r != ' ' && (unicode.In(r, invisible...) || !unicode.In(r, assigned...) || slices.Contains(blankGlyphs, r))
		got := sdk.EscapeOperand("a" + string(r) + "b")
		if want && got != escaped || !want && got != "a"+string(r)+"b" {
			t.Errorf("%U shows as %q, want it escaped = %t", r, got, want)
		}
	}
}

func TestEscapeOperand_GivenTheNamedInvisibles_ShouldEscapeEach(t *testing.T) {
	for _, r := range []rune{0x34f, 0x115f, 0x1160, 0x17b4, 0x180b, 0x200d, 0x2800, 0x3164, 0xfe0f, 0xffa0, 0xe0100} {
		if got, want := sdk.EscapeOperand(string(r)), fmt.Sprintf(`\x{%x}`, r); got != want {
			t.Errorf("%U shows as %q, want %q", r, got, want)
		}
	}
}

func TestEscapeOperand_GivenVisibleText_ShouldLeaveItReadable(t *testing.T) {
	for _, operand := range []string{"cafe\u0301", "café", "n\u0303 a\u0308", "ação", "日本語", "हिन्दी", "🚀", "a b  c"} {
		if got := sdk.EscapeOperand(operand); got != operand {
			t.Errorf("EscapeOperand(%q) = %q, want it unchanged", operand, got)
		}
	}
}
