package plan

import (
	"bytes"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// actionFilterChanges gives every address a hyphen, so a fuzzy match on "-"
// would keep all of them: only the action filter keeps just the delete.
func actionFilterChanges() []sdk.PlanChange {
	return []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web-1"}, Action: sdk.ActionCreate},
		{Resource: sdk.Resource{Address: "aws_instance.web-2"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "aws_instance.web-3"}, Action: sdk.ActionDelete},
		{Resource: sdk.Resource{Address: "aws_instance.db-1"}, Action: sdk.ActionDeleteThenCreate},
		{Resource: sdk.Resource{Address: "aws_instance.db-2"}, Action: sdk.ActionCreateThenDelete},
		{Resource: sdk.Resource{Address: "aws_instance.db-3"}, Action: sdk.ActionNoOp},
	}
}

func newActionFilterPlugin() *Plugin {
	p, _ := newActionFilterPluginWithHarness()
	return p
}

func newActionFilterPluginWithHarness() (*Plugin, *sdktest.PluginDepsHarness) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{Changes: actionFilterChanges()}
	p.list.SetItems(p.summary.Changes, 0)
	return p, h
}

func filteredAddresses(p *Plugin) []string {
	var got []string
	for _, c := range p.list.Shown() {
		got = append(got, c.Resource.Address)
	}
	return got
}

func TestPlugin_SetFilter_WhenTextIsAnActionSymbol_ShouldKeepOnlyThatAction(t *testing.T) {
	tests := []struct {
		filter string
		want   []string
	}{
		{"+", []string{"aws_instance.web-1"}},
		{"~", []string{"aws_instance.web-2"}},
		{"-", []string{"aws_instance.web-3"}},
		{"-/+", []string{"aws_instance.db-1", "aws_instance.db-2"}},
	}
	for _, tt := range tests {
		for _, treeMode := range []bool{false, true} {
			p := newActionFilterPlugin()
			if treeMode {
				pressList(p, tea.KeyCtrlT)
			}
			p.list.SetFilter(tt.filter)

			if got := filteredAddresses(p); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SetFilter(%q) treeMode=%v: filtered = %v, want %v", tt.filter, treeMode, got, tt.want)
			}
			if filtered, total := p.Count(); filtered != len(tt.want) || total != 6 {
				t.Errorf("SetFilter(%q) treeMode=%v: Count() = (%d, %d), want (%d, 6)", tt.filter, treeMode, filtered, total, len(tt.want))
			}
			if _, got := p.list.Position(); got < len(tt.want) {
				t.Errorf("SetFilter(%q) treeMode=%v: list has %d cursor stops, want at least %d", tt.filter, treeMode, got, len(tt.want))
			}
			if p.list.Filter() != tt.filter {
				t.Errorf("SetFilter(%q): filter = %q, want the typed text", tt.filter, p.list.Filter())
			}
		}
	}
}

func TestPlugin_SetFilter_WhenTextIsAnActionSymbol_ShouldDropFuzzyScores(t *testing.T) {
	p := newActionFilterPlugin()
	p.list.SetFilter("instance.web")
	if !hasScores(p) {
		t.Fatal("SetFilter(\"instance.web\"): no scores, want fuzzy scores")
	}

	p.list.SetFilter("-")
	if hasScores(p) {
		t.Error("SetFilter(\"-\"): the fuzzy scores are still there")
	}

	p.list.SetFilter("instance.web")
	if !hasScores(p) {
		t.Error("SetFilter(\"instance.web\") after \"-\": no scores, want fuzzy scores again")
	}
	if got := len(p.list.Shown()); got != 3 {
		t.Errorf("SetFilter(\"instance.web\") after \"-\": %d rows, want the 3 web addresses", got)
	}
}

func TestPlugin_SetFilter_WhenTextIsNotExactlyAnActionSymbol_ShouldFuzzyMatchTheAddress(t *testing.T) {
	for _, filter := range []string{"+aws", "~web", "--", "-/", "/+", "+/-", "web-", " -", "- ", "+ ", "+-"} {
		p := newActionFilterPlugin()
		p.list.SetFilter(filter)

		ref := ui.NewFuzzyFilter(func(c sdk.PlanChange) string { return c.Resource.Address })
		ref.SetItems(actionFilterChanges())
		ref.SetQuery(filter)
		var want []string
		for _, c := range ref.Results() {
			want = append(want, c.Resource.Address)
		}
		if got := filteredAddresses(p); !reflect.DeepEqual(got, want) {
			t.Errorf("SetFilter(%q): filtered = %v, want fuzzy result %v", filter, got, want)
		}
		if len(want) > 0 && !hasScores(p) {
			t.Errorf("SetFilter(%q): no scores, want fuzzy scores", filter)
		}
	}
}

func TestPlugin_SetFilter_WhenPinnedOnlyAndActionSymbol_ShouldIntersect(t *testing.T) {
	p, h := newActionFilterPluginWithHarness()
	h.Ctx.Pins = []string{"aws_instance.web-1", "aws_instance.web-3", "aws_instance.db-1"}
	pressList(p, tea.KeyCtrlP)

	p.list.SetFilter("-")
	if got, want := filteredAddresses(p), []string{"aws_instance.web-3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pinned-only SetFilter(\"-\"): filtered = %v, want %v", got, want)
	}

	p.list.SetFilter("-/+")
	if got, want := filteredAddresses(p), []string{"aws_instance.db-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pinned-only SetFilter(\"-/+\"): filtered = %v, want %v", got, want)
	}
}

func TestPlugin_SetFilter_WhenNoChangeHasTheAction_ShouldShowNoMatches(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
	}}
	p.status = sdk.StatusDone
	p.list.SetItems(p.summary.Changes, 0)

	p.list.SetFilter("~")
	if len(p.list.Shown()) != 0 {
		t.Fatalf("SetFilter(\"~\"): filtered = %v, want none", filteredAddresses(p))
	}
	view := p.View(80, 20)
	if !strings.Contains(view, "No matching changes.") || !strings.Contains(view, "~") {
		t.Errorf("View() = %q, want the filter indicator and \"No matching changes.\"", view)
	}
}

func TestPlugin_FilterFrame_WhenTypingActionSymbolKeyByKey_ShouldSwitchBetweenActionAndFuzzy(t *testing.T) {
	p := newActionFilterPlugin()
	p.status = sdk.StatusDone
	key := func(r rune) { p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}) }

	key('/')
	for _, step := range []struct {
		typed rune
		want  []string
	}{
		{'-', []string{"aws_instance.web-3"}},
		{'/', nil},
		{'+', []string{"aws_instance.db-1", "aws_instance.db-2"}},
	} {
		key(step.typed)
		if step.want != nil {
			if got := filteredAddresses(p); !reflect.DeepEqual(got, step.want) {
				t.Fatalf("after typing %q (filter %q): filtered = %v, want %v", step.typed, p.list.Filter(), got, step.want)
			}
			continue
		}
		if p.list.Filter() != "-/" || len(p.list.Shown()) != 0 {
			t.Fatalf("after typing %q: filter = %q, filtered = %v, want \"-/\" matching no address", step.typed, p.list.Filter(), filteredAddresses(p))
		}
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if got := filteredAddresses(p); !reflect.DeepEqual(got, []string{"aws_instance.web-3"}) {
		t.Errorf("after backspacing to %q: filtered = %v, want the delete", p.list.Filter(), got)
	}

	// Esc leaves filter mode and keeps the filter applied, as for a fuzzy filter.
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.Filtering() || p.list.Filter() != "-" || !reflect.DeepEqual(filteredAddresses(p), []string{"aws_instance.web-3"}) {
		t.Errorf("after esc: filtering = %v, filter = %q, filtered = %v, want the delete kept", p.Filtering(), p.list.Filter(), filteredAddresses(p))
	}

	key('/')
	if p.list.Filter() != "" || len(p.list.Shown()) != 6 || hasScores(p) {
		t.Errorf("after reopening the filter: filter = %q, rows = %d, scores = %t, want an empty filter and all 6 rows", p.list.Filter(), len(p.list.Shown()), hasScores(p))
	}
}

func TestPlugin_FilterFrame_WhenTextArrivesAsOneEvent_ShouldApplyTheQueryOnce(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.KeyMsg
		want string
		rows []string
	}{
		{"pasted address", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("aws_instance.db-1"), Paste: true}, "aws_instance.db-1", []string{"aws_instance.db-1"}},
		{"pasted action symbols", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-/+"), Paste: true}, "-/+", []string{"aws_instance.db-1", "aws_instance.db-2"}},
		{"grouped action symbols", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-/+")}, "-/+", []string{"aws_instance.db-1", "aws_instance.db-2"}},
		{"grouped text named like a frame shortcut", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("right")}, "right", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newActionFilterPlugin()
			p.status = sdk.StatusDone
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

			p.stack.Update(tt.msg)

			if p.list.Filter() != tt.want {
				t.Fatalf("filter = %q, want %q", p.list.Filter(), tt.want)
			}
			if got := filteredAddresses(p); tt.rows != nil && !reflect.DeepEqual(got, tt.rows) {
				t.Errorf("filtered = %v, want %v", got, tt.rows)
			}
		})
	}
}

func TestListFrame_Slash_GivenNoDrawnList_ShouldNotOpenFilter(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusIdle, sdk.StatusLoading, sdk.StatusError} {
		p := New(&sdktest.MockService{}).(*Plugin)
		p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
		p.status = status

		p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

		if p.Filtering() || p.CapturesKeys() {
			t.Errorf("status %v: / opened a filter that is not drawn", status)
		}
	}
}

func TestPlugin_CapturesKeys_GivenFilterOpen_ShouldBeTrueUntilEsc(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
	}}})
	if p.CapturesKeys() {
		t.Fatal("the list should not capture keys")
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.CapturesKeys() {
		t.Fatal("an open filter should capture keys")
	}
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if p.Filter() != "q" {
		t.Errorf("Filter() = %q, want %q", p.Filter(), "q")
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.CapturesKeys() {
		t.Error("a closed filter should not capture keys")
	}
}

func TestListFrame_Slash_GivenPlanWithoutChanges_ShouldNotOpenFilter(t *testing.T) {
	for name, summary := range map[string]*sdk.PlanSummary{"no summary": nil, "no changes": {}} {
		p := New(&sdktest.MockService{}).(*Plugin)
		p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
		p.Update(PlanResultMsg{Summary: summary})

		p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

		if p.Filtering() || p.CapturesKeys() {
			t.Errorf("%s: / opened a filter that is not drawn", name)
		}
	}
}

func TestListFrame_RowActions_GivenListNotDrawn_ShouldDoNothing(t *testing.T) {
	for _, key := range []string{"enter", "i", " ", "t", "T", "e"} {
		t.Run(key, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
			}}})
			p.Refresh()
			p.Cancel()

			msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
			if key == "enter" {
				msg = tea.KeyMsg{Type: tea.KeyEnter}
			}
			cmd := p.Stack().Update(msg)

			if p.Status() != sdk.StatusError || cmd != nil || p.Stack().Depth() != 1 {
				t.Errorf("cmd = %v, stack depth = %d, status = %v; want nothing to happen on the error", cmd != nil, p.Stack().Depth(), p.Status())
			}
		})
	}
}

func TestLog_WhenFilterTyped_ShouldLeaveOutTheText(t *testing.T) {
	for _, filter := range []string{"zebra", "-/+"} {
		t.Run(filter, func(t *testing.T) {
			log := &bytes.Buffer{}
			p, h := newActionFilterPluginWithHarness()
			h.Deps.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
			p.InitBase(h.Deps)
			p.status = sdk.StatusDone

			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
			for _, r := range filter {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
			typed := p.Filter()
			p.list.SetFilter("")

			if typed != filter || !strings.Contains(log.String(), "msg=plan.filter results=") {
				t.Errorf("log lacks plan.filter with its results:\n%s", log)
			}
			if strings.Contains(log.String(), "filter=") || strings.Contains(log.String(), filter) {
				t.Errorf("log holds the typed text %q:\n%s", filter, log)
			}
		})
	}
}

func TestPlugin_SetFilter_WhenTextIsAStateOnlySymbol_ShouldKeepOnlyThatAction(t *testing.T) {
	for filter, action := range map[string]sdk.Action{".": sdk.ActionForget, "~.": sdk.ActionMove, "+.": sdk.ActionImport} {
		p := newTestPlugin(&sdktest.MockService{})
		p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{
			// Every address holds the symbols, so a fuzzy match would keep all.
			{Resource: sdk.Resource{Address: `a.forget["~.+."]`}, Action: sdk.ActionForget},
			{Resource: sdk.Resource{Address: `a.move["~.+."]`}, Action: sdk.ActionMove},
			{Resource: sdk.Resource{Address: `a.import["~.+."]`}, Action: sdk.ActionImport},
		}}
		p.list.SetItems(p.summary.Changes, 0)

		p.list.SetFilter(filter)

		if len(p.list.Shown()) != 1 || p.list.Shown()[0].Action != action {
			t.Errorf("SetFilter(%q): filtered = %v, want the %s", filter, filteredAddresses(p), action)
		}
	}
}
