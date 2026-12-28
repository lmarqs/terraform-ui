package sdk

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestLineDiff(t *testing.T) {
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	for name, tc := range map[string]struct {
		old, new string
		want     []string // nil: the two-line form
	}{
		"one line of many": {quote("a\nb\nc\nd\ne\nf\ng\nh"), quote("a\nb\nc\nd\ne\nF\ng\nh"),
			[]string{"  … 3 unchanged lines", "  d", "  e", "- f", "+ F", "  g", "  h"}},
		"created":                 {"null", quote("a\nb"), []string{"+ a", "+ b"}},
		"deleted":                 {quote("a\nb"), "null", []string{"- a", "- b"}},
		"JSON document":           {quote(`{"a":1,"b":2}`), quote(`{"a":1,"b":3}`), []string{"  {", `    "a": 1,`, `-   "b": 2`, `+   "b": 3`, "  }"}},
		"only a final newline":    {quote("a\nb"), quote("a\nb\n"), []string{"  a", "  b", "+ "}},
		"escape sequence":         {quote("a\nb"), quote("a\n\x1b[2J"), []string{"  a", "- b", `+ \x1b[2J`}},
		"JSON formatting only":    {quote(`{"a":1}`), quote(`{ "a": 1 }`), nil},
		"single lines":            {quote("a"), quote("b"), nil},
		"numbers":                 {"1", "2", nil},
		"unknown after apply":     {quote("a\nb"), "(known after apply)", nil},
		"string that is a number": {quote("1"), quote("2"), nil},

		"JSON final newline only": {quote("{\n  \"a\": 1\n}"), quote("{\"a\":1}\n"), nil},
		"JSON number text":        {"null", quote(`[1.0,12345678901234567890]`), []string{"+ [", "+   1.0,", "+   12345678901234567890", "+ ]"}},
		"JSON on one side only":   {quote(`{"a":1}`), quote("a\nb"), []string{`- {"a":1}`, "+ a", "+ b"}},
		"tab, DEL and C1 control": {"null", quote("\ta\x7f\n\u009b2J"), []string{`+     a\x7f`, `+ \u009b2J`}},
		"unchanged lines between and after hunks": {quote("a\nb\nc\nd\ne\nf\ng\nh\ni\nj"), quote("A\nb\nc\nd\ne\nf\nG\nh\ni\nj"),
			[]string{"- a", "+ A", "  b", "  c", "  … 1 unchanged line", "  e", "  f", "- g", "+ G", "  h", "  i", "  … 1 unchanged line"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := lineDiff(tc.old, tc.new)
			if ok != (tc.want != nil) || !slices.Equal(got, tc.want) {
				t.Errorf("lineDiff() = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
}

func TestRenderAttributeDiffs_GivenAMultiLineValue_ShouldShowTheChangedLines(t *testing.T) {
	got := RenderAttributeDiffs([]AttributeDiff{
		{Key: "user_data", OldValue: `"a\nb"`, NewValue: `"a\nc"`, ForcesNew: true},
		{Key: "policy", OldValue: "null", NewValue: `"x\ny"`},
	}, "")
	want := strings.Join([]string{
		"  user_data (forces new):", "      a", "    - b", "    + c",
		"  policy:", "    + x", "    + y", "",
	}, "\n")
	if got != want {
		t.Errorf("diff = %q, want %q", got, want)
	}
}

func TestRenderAttributeDiffs_GivenASensitiveMultiLineValue_ShouldShowNoLineOfIt(t *testing.T) {
	got := RenderAttributeDiffs([]AttributeDiff{{Key: "user_data", OldValue: `"a\nhunter2"`, NewValue: `"a\nhunter3"`, Sensitive: true}}, "")
	if want := "  user_data: (sensitive)\n"; got != want {
		t.Errorf("diff = %q, want %q", got, want)
	}
}
