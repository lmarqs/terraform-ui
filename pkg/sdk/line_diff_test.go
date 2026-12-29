package sdk

import (
	"encoding/json"
	"fmt"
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

func TestRenderAttributeDiffs_GivenASensitiveAttributeWithoutAName_ShouldNeverShowIt(t *testing.T) {
	got := RenderAttributeDiffs([]AttributeDiff{{Key: "", OldValue: `"hunter2"`, NewValue: `"hunter3"`, Sensitive: true}}, "")
	if want := "  : (sensitive)\n"; got != want {
		t.Errorf("diff = %q, want %q", got, want)
	}
}

// Many scattered changes make the diff give up on the shortest result, which may mark an
// unchanged line as changed but must not lose or invent one.
func TestLineDiff_GivenManyScatteredEdits_ShouldRebuildBothTexts(t *testing.T) {
	var before, after []string
	for i := range 4000 {
		line := fmt.Sprintf("line %d", i)
		switch i % 14 {
		case 0:
			before, after = append(before, line), append(after, line+" changed")
		case 2:
			before = append(before, line)
		case 4:
			after = append(after, line)
		default:
			before, after = append(before, line), append(after, line)
		}
	}
	quote := func(lines []string) string { b, _ := json.Marshal(strings.Join(lines, "\n")); return string(b) }

	diff, ok := lineDiff(quote(before), quote(after))
	if !ok {
		t.Fatal("lineDiff() refused the texts")
	}

	var rebuiltBefore, rebuiltAfter []string
	skippedTotal := 0
	for _, row := range diff {
		var skipped int
		if n, _ := fmt.Sscanf(row, "  … %d unchanged line", &skipped); n == 1 {
			from := len(rebuiltBefore)
			if from+skipped > len(before) {
				t.Fatalf("%q after line %d goes past the end of the old text", row, from)
			}
			rebuiltBefore = append(rebuiltBefore, before[from:from+skipped]...)
			rebuiltAfter = append(rebuiltAfter, before[from:from+skipped]...)
			skippedTotal += skipped
			continue
		}
		marker, text := row[:2], row[2:]
		if marker != "+ " {
			rebuiltBefore = append(rebuiltBefore, text)
		}
		if marker != "- " {
			rebuiltAfter = append(rebuiltAfter, text)
		}
	}
	if !slices.Equal(rebuiltBefore, before) {
		t.Errorf("the - and unchanged lines rebuild %d lines, want the %d of the old text", len(rebuiltBefore), len(before))
	}
	if !slices.Equal(rebuiltAfter, after) {
		t.Errorf("the + and unchanged lines rebuild %d lines, want the %d of the new text", len(rebuiltAfter), len(after))
	}
	if skippedTotal == 0 {
		t.Error("no line was skipped, so the test counts none")
	}
}

func TestRenderAttributeDiffs_GivenControlCharactersInAName_ShouldEscapeThem(t *testing.T) {
	diffs := []AttributeDiff{
		{Key: "a\x1b[2J", OldValue: "1", NewValue: "2"},
		{Key: "b\n\u009b", OldValue: `"hunter2"`, NewValue: `"hunter3"`, Sensitive: true},
	}
	const plain = "  a\\x1b[2J:\n    - 1\n    + 2\n"
	for revealed, want := range map[string]string{
		"":          plain + "  b\\n\\u009b: (sensitive)\n",
		"b\n\u009b": plain + "  b\\n\\u009b (sensitive):\n    - \"hunter2\"\n    + \"hunter3\"\n",
		`b\n\u009b`: plain + "  b\\n\\u009b: (sensitive)\n", // the shown name is not the name
	} {
		if got := RenderAttributeDiffs(diffs, revealed); got != want {
			t.Errorf("revealed %q: diff = %q, want %q", revealed, got, want)
		}
	}
}

func TestRenderCompactAttributeDiffs_GivenControlCharactersInAName_ShouldEscapeThemBeforeMeasuring(t *testing.T) {
	diffs := []AttributeDiff{
		{Key: "a\x1b[2J", OldValue: `"` + strings.Repeat("o", 40) + `"`, NewValue: `"` + strings.Repeat("n", 40) + `"`},
		{Key: "b\n\u009b", Sensitive: true},
	}
	got := RenderCompactAttributeDiffs(diffs, 40)
	want := []string{
		`    a\x1b[2J: "ooooooooo… → "nnnnnnnnnn…`,
		`    b\n\u009b: (sensitive)`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}

	for _, row := range RenderCompactAttributeDiffs(diffs, 12) {
		if strings.ContainsAny(row, "\x1b\n\u009b") {
			t.Errorf("a control character reaches a wrapped row: %q", row)
		}
	}
}
