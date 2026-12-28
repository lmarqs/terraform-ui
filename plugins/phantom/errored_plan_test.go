package phantom

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFailed = "Plan failed: terraform hit an error, so changes may be missing."

func TestView_GivenAPlanThatFailed_ShouldSaySoInsteadOfACompleteResult(t *testing.T) {
	realChange := []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate}}
	for _, tc := range []struct {
		name    string
		changes []sdk.PlanChange
		expand  bool
		height  int
		want    []string
	}{
		{"phantoms", summaryOf(numberedPhantoms(2)).Changes, false, 20, []string{"Detected 2 phantom change(s) out of 2", "number01"}},
		{"phantoms, 2 rows", summaryOf(numberedPhantoms(1)).Changes, false, 2, []string{"number00"}},
		{"expanded phantom taller than the list", summaryOf(numberedPhantoms(1)).Changes, true, 7, []string{"+ b"}},
		{"no phantoms", realChange, false, 20, []string{"No phantom changes among the 1 planned."}},
		{"no changes", nil, false, 20, []string{"No phantom changes among the 0 planned."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.changes {
				if tc.changes[i].IsPhantom {
					tc.changes[i].Action = sdk.ActionUpdate
					tc.changes[i].AttributeDiffs = []sdk.AttributeDiff{{Key: "tags", OldValue: "a", NewValue: "b"}}
				}
			}
			p := doneWith(t, nil)
			p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: &sdk.PlanSummary{Changes: tc.changes, Errored: true}})
			if tc.expand {
				p.Update(keyEnter)
			}

			view := ansi.Strip(p.View(100, tc.height))

			if !strings.HasPrefix(view, planFailed) {
				t.Errorf("view should start with %q:\n%s", planFailed, view)
			}
			for _, want := range tc.want {
				if !strings.Contains(view, want) {
					t.Errorf("view should contain %q:\n%s", want, view)
				}
			}
			for _, claim := range []string{"No phantom changes detected", "are real modifications"} {
				if strings.Contains(view, claim) {
					t.Errorf("view claims a complete result with %q:\n%s", claim, view)
				}
			}
		})
	}
}

func TestHandlePlanCompleted_GivenAPlanAfterOneThatFailed_ShouldDropTheNotice(t *testing.T) {
	p := doneWith(t, nil)
	p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: &sdk.PlanSummary{Errored: true}})

	p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: &sdk.PlanSummary{}})

	if view := p.View(100, 20); strings.Contains(view, "Plan failed") {
		t.Fatalf("view kept the earlier plan's notice:\n%s", view)
	}
}
