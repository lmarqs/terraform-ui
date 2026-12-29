package risk

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const longAddress = "aws_instance.a_resource_name_long_enough_to_overflow_the_row_and_end_in_tailmarker"

var (
	keyG     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}}
	keyShift = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}}
	keyRight = tea.KeyMsg{Type: tea.KeyRight}
	keyLeft  = tea.KeyMsg{Type: tea.KeyLeft}
	keyWrap  = tea.KeyMsg{Type: tea.KeyCtrlW}
)

func longRowPlugin(t *testing.T) *Plugin {
	t.Helper()
	return newAnalyzedPlugin(t, &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: longAddress}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
		{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
		{Resource: sdk.Resource{Address: "aws_instance.c"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
	}})
}

func plainView(p *Plugin) string { return ansi.Strip(p.View(40, 18)) }

func TestView_GivenRightAndLeft_ShouldPanTheListAndBack(t *testing.T) {
	p := longRowPlugin(t)
	start := plainView(p)
	if !strings.Contains(start, "aws_instance.a_resource") || strings.Contains(start, "tailmarker") {
		t.Fatalf("unscrolled view should clip the long row:\n%s", start)
	}

	p.Update(keyRight)
	panned := plainView(p)
	if strings.Contains(panned, "aws_instance.a_resource") || !strings.Contains(panned, "source_name") {
		t.Fatalf("right should pan the list left by ten columns:\n%s", panned)
	}

	p.Update(keyLeft)
	if got := plainView(p); got != start {
		t.Fatalf("left should return to the unscrolled view:\n%s\nwant:\n%s", got, start)
	}
}

func TestView_GivenCtrlW_ShouldWrapLongRowsAndToggleBack(t *testing.T) {
	p := longRowPlugin(t)
	start := plainView(p)

	p.Update(keyWrap)
	if wrapped := plainView(p); !strings.Contains(strings.ReplaceAll(wrapped, "\n", ""), "tailmarker") {
		t.Fatalf("wrap on should show the end of the long row:\n%s", wrapped)
	}

	p.Update(keyWrap)
	if got := plainView(p); got != start {
		t.Fatalf("wrap off should restore the clipped view:\n%s\nwant:\n%s", got, start)
	}
}

func TestUpdate_GivenCtrlWAndRightWhileLoading_ShouldChangeNothing(t *testing.T) {
	p := longRowPlugin(t)
	start, loaded := plainView(p), p.outcome.kind
	p.outcome.kind = outcomeLoading

	p.Update(keyRight)
	p.Update(keyWrap)

	p.outcome.kind = loaded
	if got := plainView(p); got != start {
		t.Fatalf("the keys pressed while loading moved the list:\n%s\nwant:\n%s", got, start)
	}
}

func TestHints_GivenNavigableList_ShouldShowWrapWithItsMode(t *testing.T) {
	p := longRowPlugin(t)

	if got, want := p.Hints(), (sdk.HintSetInspect | sdk.HintSetWrap | sdk.HintSetQuit).Hints(); !slices.Equal(got, want) {
		t.Fatalf("Hints() = %v, want %v", got, want)
	}
	p.Update(keyWrap)
	want := (sdk.HintSetInspect | sdk.HintSetWrap | sdk.HintSetQuit).Hints(sdk.HintSetOpts{WrapMode: true})
	if got := p.Hints(); !slices.Equal(got, want) {
		t.Fatalf("Hints() after ctrl+w = %v, want %v", got, want)
	}
}

func TestView_GivenWrapOnAndShiftGInNarrowView_ShouldKeepTheLastMutationVisibleAndInspectIt(t *testing.T) {
	p := longRowPlugin(t)

	p.Update(keyWrap)
	p.Update(keyShift)
	if view := ansi.Strip(p.View(32, 8)); !strings.Contains(view, "aws_instance.c") {
		t.Fatalf("wrap on with the cursor on the third mutation should show it:\n%s", view)
	}

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runLifecycleCmd(p, cmd)
	if p.Stack().Peek().ID() != "inspect" {
		t.Fatal("Enter should open the inspector")
	}
	if view := ansi.Strip(p.View(32, 8)); !strings.Contains(view, "aws_instance.c") || strings.Contains(view, "tailmarker") {
		t.Fatalf("Enter should inspect the third mutation:\n%s", view)
	}
}

func TestMoveKeys_ShouldMoveTheSelection(t *testing.T) {
	typed := func(key string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)} }
	for want, keys := range map[int][]tea.KeyMsg{
		0: {{Type: tea.KeyUp}, {Type: tea.KeyPgUp}, {Type: tea.KeyHome}, typed("k"), typed("g")},
		2: {{Type: tea.KeyDown}, {Type: tea.KeyPgDown}, {Type: tea.KeyEnd}, typed("j"), typed("G")},
	} {
		for _, key := range keys {
			p := newAnalyzedPlugin(t, &sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: "c"}, Action: sdk.ActionCreate},
			}})
			p.View(80, 24)
			p.Update(tea.KeyMsg{Type: tea.KeyDown})

			if p.Update(key); p.Selected() != want {
				t.Errorf("after %s: Selected() = %d, want %d", key, p.Selected(), want)
			}
		}
	}
}

func TestView_GivenTheFirstMutationSelectedAgain_ShouldShowItsGroupHeading(t *testing.T) {
	const count, heading = 20, "--- LOW (20) ---"
	up := tea.KeyMsg{Type: tea.KeyUp}
	for _, tc := range []struct {
		name    string
		key     tea.KeyMsg
		presses int
	}{
		{"g", keyG, 1},
		{"home", tea.KeyMsg{Type: tea.KeyHome}, 1},
		{"repeated up", up, count - 1},
	} {
		for _, wrap := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s wrap=%v", tc.name, wrap), func(t *testing.T) {
				summary := &sdk.PlanSummary{}
				for i := range count {
					summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: fmt.Sprintf("aws_instance.n%02d", i)}, Action: sdk.ActionCreate, Risk: sdk.RiskLow})
				}
				p := newAnalyzedPlugin(t, summary)
				if wrap {
					p.Update(keyWrap)
				}
				plainView(p)
				p.Update(keyShift)
				if view := plainView(p); strings.Contains(view, heading) {
					t.Fatalf("the end of the list should scroll the heading away:\n%s", view)
				}

				for range tc.presses {
					p.Update(tc.key)
					plainView(p)
				}

				if p.selected != 0 {
					t.Fatalf("selected = %d, want 0", p.selected)
				}
				if view := plainView(p); !strings.Contains(view, heading) {
					t.Fatalf("the first mutation should show its group heading:\n%s", view)
				}
			})
		}
	}
}

func TestView_GivenFirstMutationTallerThanTheView_ShouldStillScrollInsideIt(t *testing.T) {
	p := newAnalyzedPlugin(t, &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionUpdate, Risk: sdk.RiskLow, AttributeDiffs: []sdk.AttributeDiff{
			{Key: "first_attr", OldValue: "1", NewValue: "2"},
			{Key: "second_attr", OldValue: "1", NewValue: "2"},
			{Key: "third_attr", OldValue: "1", NewValue: "2"},
		}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
	}})
	view := func() string { return ansi.Strip(p.View(40, 6)) }
	if start := view(); strings.Contains(start, "second_attr") {
		t.Fatalf("the first mutation should be taller than the view:\n%s", start)
	}

	var scrolled string
	for range 2 {
		p.Update(tea.KeyMsg{Type: tea.KeyDown})
		scrolled = view()
	}

	if p.selected != 0 {
		t.Fatalf("selected = %d, want 0", p.selected)
	}
	if !strings.Contains(scrolled, "second_attr") {
		t.Fatalf("Down should scroll inside the first mutation:\n%s", scrolled)
	}
}
