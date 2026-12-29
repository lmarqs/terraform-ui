package sdk

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPlanSummary_SummaryLine_GivenActionCounts_ShouldRenderEachKind(t *testing.T) {
	s := &PlanSummary{ToCreate: 1, ToUpdate: 2, ToDelete: 3}

	line := s.SummaryLine()
	for _, want := range []string{"Plan:", "1 to add", "2 to change", "3 to destroy"} {
		if !strings.Contains(line, want) {
			t.Errorf("SummaryLine() = %q, missing %q", line, want)
		}
	}
}

func TestPlanSummary_SummaryLine_GivenZeroCount_ShouldOmitAction(t *testing.T) {
	s := &PlanSummary{ToCreate: 1}

	line := s.SummaryLine()
	if !strings.Contains(line, "1 to add") {
		t.Errorf("SummaryLine() = %q, want '1 to add'", line)
	}
	for _, omitted := range []string{"to change", "to destroy"} {
		if strings.Contains(line, omitted) {
			t.Errorf("SummaryLine() = %q, should omit %q for a zero count", line, omitted)
		}
	}
}

func TestPlanSummary_SummaryLine_GivenNoChanges_ShouldSayNoChanges(t *testing.T) {
	s := &PlanSummary{}

	if line := s.SummaryLine(); !strings.Contains(line, "no changes") {
		t.Errorf("SummaryLine() = %q, want 'no changes'", line)
	}
}

func TestPlanSummary_SummaryLine_GivenEveryEffect_ShouldRenderInOrder(t *testing.T) {
	s := &PlanSummary{
		ToImport: 1, ToCreate: 2, ToUpdate: 3, ToDelete: 4, ToMove: 5, ToForget: 6,
		Outputs: []OutputChange{{Name: "a", Action: ActionCreate}},
	}

	want := "Plan: 1 to import, 2 to add, 3 to change, 4 to destroy, 5 to move, 6 to forget, 1 output to change"
	if got := ansi.Strip(s.SummaryLine()); got != want {
		t.Errorf("SummaryLine() = %q, want %q", got, want)
	}
}

func TestPlanSummary_SummaryLine_GivenOnlyOutputs_ShouldCountThem(t *testing.T) {
	s := &PlanSummary{Outputs: []OutputChange{{Name: "a", Action: ActionCreate}, {Name: "b", Action: ActionDelete}}}

	if got := ansi.Strip(s.SummaryLine()); got != "Plan: 2 outputs to change" {
		t.Errorf("SummaryLine() = %q, want 'Plan: 2 outputs to change'", got)
	}
}

func TestPlanSummary_SummaryLine_GivenActionInvocations_ShouldCountThemAfterTheOutputs(t *testing.T) {
	output := []OutputChange{{Name: "a", Action: ActionCreate}}
	one := []ActionInvocation{{Address: "action.a.b"}}
	for _, tc := range []struct {
		summary PlanSummary
		want    string
	}{
		{PlanSummary{Invocations: one}, "Plan: 1 action to invoke"},
		{PlanSummary{Invocations: append(one, one...)}, "Plan: 2 actions to invoke"},
		{PlanSummary{Outputs: output, Invocations: one}, "Plan: 1 output to change, 1 action to invoke"},
	} {
		if got := ansi.Strip(tc.summary.SummaryLine()); got != tc.want {
			t.Errorf("SummaryLine() = %q, want %q", got, tc.want)
		}
	}
}

func TestPlanSummary_Marks_ShouldNameWhatIsSpecialAboutThePlan(t *testing.T) {
	for _, tc := range []struct {
		summary  PlanSummary
		targeted bool
		want     string
	}{
		{PlanSummary{}, false, ""},
		{PlanSummary{}, true, " [targeted]"},
		{PlanSummary{Destroy: true}, false, " [destroy]"},
		{PlanSummary{Destroy: true}, true, " [targeted] [destroy]"},
		{PlanSummary{RefreshOnly: true}, true, " [targeted] [refresh-only]"},
	} {
		if got := ansi.Strip(tc.summary.Marks(tc.targeted)); got != tc.want {
			t.Errorf("Marks(%t) of %+v = %q, want %q", tc.targeted, tc.summary, got, tc.want)
		}
	}
}

func TestPlanSummary_PlainSummary_ShouldReadAsTerraforms(t *testing.T) {
	for want, s := range map[string]PlanSummary{
		"Plan: 0 to add, 0 to change, 0 to destroy.": {ToMove: 1},
		"Plan: 1 to import, 2 to add, 3 to change, 4 to destroy. Actions: 1 to invoke.": {
			ToImport: 1, ToCreate: 2, ToUpdate: 3, ToDelete: 4, Invocations: []ActionInvocation{{Address: "action.a.b"}},
		},
	} {
		if got := s.PlainSummary(); got != want {
			t.Errorf("PlainSummary() = %q, want %q", got, want)
		}
	}
}

func TestPlanSummary_GivenARefreshOnlyPlanWithoutDrift_ShouldCountOnlyItsOutputs(t *testing.T) {
	for want, outputs := range map[string][]OutputChange{"Plan: no changes": nil, "Plan: 1 output to change": {{Name: "url"}}} {
		s := &PlanSummary{RefreshOnly: true, Outputs: outputs}
		if got := ansi.Strip(s.SummaryLine()); got != want {
			t.Errorf("SummaryLine() = %q, want %q", got, want)
		}
	}
}

func TestPlanSummary_GivenARefreshOnlyPlan_ShouldCountWhatItRecordsAndMutateNothing(t *testing.T) {
	s := &PlanSummary{RefreshOnly: true, Changes: []PlanChange{{Action: ActionUpdate}, {Action: ActionDelete}},
		Outputs: []OutputChange{{Name: "a", Action: ActionUpdate}}}

	if got, want := ansi.Strip(s.SummaryLine()), "Plan: 2 changed outside terraform, 1 output to change"; got != want {
		t.Errorf("SummaryLine() = %q, want %q", got, want)
	}
	if got, want := s.PlainSummary(), "Plan: 2 changed outside terraform [refresh-only]"; got != want {
		t.Errorf("PlainSummary() = %q, want %q", got, want)
	}
	if got := s.Mutations(); got != nil {
		t.Errorf("Mutations() = %+v, want none", got)
	}
}

func TestPlanSummary_Mutations_GivenEffects_ShouldLeaveOutForgetMoveAndImport(t *testing.T) {
	s := &PlanSummary{}
	for _, action := range []Action{ActionForget, ActionCreate, ActionMove, ActionUpdate, ActionImport, ActionDelete} {
		s.Changes = append(s.Changes, PlanChange{Action: action})
	}

	want := []PlanChange{{Action: ActionCreate}, {Action: ActionUpdate}, {Action: ActionDelete}}
	if got := s.Mutations(); !reflect.DeepEqual(got, want) {
		t.Errorf("Mutations() = %+v, want %+v", got, want)
	}
	if len(s.Changes) != 6 {
		t.Errorf("len(Changes) = %d after Mutations(), want 6", len(s.Changes))
	}
}

func TestPlanSummary_Empty_GivenChangesOrOutputs_ShouldReportThem(t *testing.T) {
	tests := []struct {
		name    string
		summary PlanSummary
		want    bool
	}{
		{"nothing", PlanSummary{ToRead: 1}, true},
		{"a change", PlanSummary{Changes: []PlanChange{{Action: ActionForget}}}, false},
		{"an output", PlanSummary{Outputs: []OutputChange{{Name: "a", Action: ActionCreate}}}, false},
		{"an action invocation", PlanSummary{Invocations: []ActionInvocation{{Address: "action.a.b"}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.summary.Empty(); got != tt.want {
				t.Errorf("Empty() = %v, want %v", got, tt.want)
			}
		})
	}
}
