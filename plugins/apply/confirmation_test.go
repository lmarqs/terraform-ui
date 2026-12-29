package apply

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const (
	question = "Are you sure you want to apply these changes?"
	answers  = "[y]es / [n]o"
)

func planChange(address string, action sdk.Action) sdk.PlanChange {
	return sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: action}
}

func planDeleting(n int, name string) *sdk.PlanSummary {
	plan := &sdk.PlanSummary{ToDelete: n}
	for i := range n {
		plan.Changes = append(plan.Changes, planChange(fmt.Sprintf("null_resource.%s%02d", name, i), sdk.ActionDelete))
	}
	return plan
}

// confirmationRows returns the rows Apply draws once Plan hands over input.
func confirmationRows(input Input, width, height int) []string {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.ApplyPlan("/tmp/reviewed.tfplan", input)
	return strings.Split(ansi.Strip(p.View(width, height)), "\n")
}

func TestApplyPlan_GivenAReviewedPlan_ShouldConfirmWhatItChanges(t *testing.T) {
	mixed := &sdk.PlanSummary{ToUpdate: 1, ToDelete: 1, ToReplace: 2, Changes: []sdk.PlanChange{
		planChange("aws_sqs_queue.updated", sdk.ActionUpdate),
		planChange("aws_instance.deleted", sdk.ActionDelete),
		planChange("aws_instance.deleted_first", sdk.ActionDeleteThenCreate),
		planChange("aws_instance.created_first", sdk.ActionCreateThenDelete),
	}}
	deposed := planChange("aws_instance.web", sdk.ActionDelete)
	deposed.Resource.Deposed = "abcd1234"
	const risk = "Overall risk: HIGH"
	tests := []struct {
		name  string
		input Input
		want  []string
	}{
		{
			"deletes and replaces", Input{Plan: mixed, Risk: risk},
			[]string{
				question,
				"Plan: 1 to change, 1 to destroy, 2 to replace",
				risk,
				"Destroys or replaces:",
				"  aws_instance.deleted",
				"  aws_instance.deleted_first",
				"  aws_instance.created_first",
				"",
				answers,
			},
		},
		{
			"targeted without a delete or a risk",
			Input{Targeted: true, Plan: &sdk.PlanSummary{ToCreate: 1, ToUpdate: 1, Changes: []sdk.PlanChange{
				planChange("aws_instance.new", sdk.ActionCreate),
				planChange("aws_sqs_queue.updated", sdk.ActionUpdate),
			}}},
			[]string{question, "Plan: 1 to add, 1 to change [targeted]", "", answers},
		},
		{
			"deposed object", Input{Plan: &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{deposed}}},
			[]string{question, "Plan: 1 to destroy", "Destroys or replaces:", "  aws_instance.web (deposed abcd1234)", "", answers},
		},
		{
			"no plan", Input{},
			[]string{question, "This will modify your infrastructure.", "", answers},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := confirmationRows(tt.input, 78, 18); !slices.Equal(got, tt.want) {
				t.Errorf("confirmation =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestApplyPlan_GivenTwelveDeletes_ShouldCountThoseItDoesNotList(t *testing.T) {
	rows := confirmationRows(Input{Plan: planDeleting(12, "r")}, 78, 18)

	if got, want := rows[len(rows)-4:], []string{"  null_resource.r09", "  … and 2 more", "", answers}; !slices.Equal(got, want) {
		t.Errorf("last rows = %q, want %q", got, want)
	}
}

func TestApplyPlan_GivenMoreRowsThanTheView_ShouldKeepTheQuestionCountsAndAnswers(t *testing.T) {
	plan := planDeleting(10, strings.Repeat("n", 150-len("null_resource.00")))
	for _, height := range []int{18, 4} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			rows := confirmationRows(Input{Plan: plan}, 78, height)

			if len(rows) > height {
				t.Errorf("view is %d rows, want at most %d", len(rows), height)
			}
			for _, row := range rows {
				if w := lipgloss.Width(row); w > 78 {
					t.Errorf("row %q is %d cells wide, want at most 78", row, w)
				}
			}
			if rows[0] != question || rows[1] != "Plan: 10 to destroy" || rows[len(rows)-1] != answers {
				t.Errorf("view should keep the question, the counts and the answers:\n%s", strings.Join(rows, "\n"))
			}
		})
	}
}

const destroyQuestion = "This is a destroy plan. Are you sure you want to apply it?"

func TestConfirmation_GivenADestroyPlan_ShouldSaySo(t *testing.T) {
	plan := planDeleting(1, "r")
	for name, tc := range map[string]struct {
		input Input
		want  []string
	}{
		"destroy":           {Input{Plan: plan, Destroy: true, ModeLabel: "destroy"}, []string{destroyQuestion, "Plan: 1 to destroy [destroy]"}},
		"destroy, targeted": {Input{Plan: plan, Targeted: true, Destroy: true, ModeLabel: "destroy"}, []string{destroyQuestion, "Plan: 1 to destroy [targeted] [destroy]"}},
		"refresh-only":      {Input{Plan: plan, ModeLabel: "refresh-only"}, []string{question, "Plan: 1 to destroy [refresh-only]"}},
		"no summary":        {Input{Destroy: true, ModeLabel: "destroy"}, []string{destroyQuestion}},
	} {
		t.Run(name, func(t *testing.T) {
			if rows := confirmationRows(tc.input, 78, 18); !slices.Equal(rows[:len(tc.want)], tc.want) {
				t.Errorf("confirmation =\n%s\nwant it to start with\n%s", strings.Join(rows, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestConfirmation_GivenADestroyPlanInAnyPane_ShouldKeepTheSentence(t *testing.T) {
	input := Input{Plan: planDeleting(12, "r"), Risk: "Overall risk: HIGH", Targeted: true, Destroy: true, ModeLabel: "destroy"}
	for _, width := range []int{78, 20} {
		for height := range 25 {
			text := strings.Join(confirmationRows(input, width, height), "\n")
			// A narrow pane breaks the sentence anywhere.
			if squashed := strings.Join(strings.Fields(text), ""); !strings.HasPrefix(squashed, strings.ReplaceAll(destroyQuestion, " ", "")) {
				t.Errorf("%dx%d: confirmation starts otherwise:\n%s", width, height, text)
			}
		}
	}
}

func TestConfirmation_GivenACancelledRequest_ShouldShowOnlyTheModeOfTheNext(t *testing.T) {
	destroy := Input{Plan: planDeleting(1, "d"), Destroy: true, ModeLabel: "destroy"}
	normal := Input{Plan: planDeleting(1, "n")}
	for name, tc := range map[string]struct {
		first, second Input
		want          string
	}{
		"destroy, then normal": {destroy, normal, question},
		"normal, then destroy": {normal, destroy, destroyQuestion},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.ApplyPlan("/tmp/first.tfplan", tc.first)
			p.Abort()
			if view := ansi.Strip(p.View(78, 18)); strings.Contains(view, "destroy") {
				t.Errorf("the cancelled request still shows:\n%s", view)
			}

			p.ApplyPlan("/tmp/second.tfplan", tc.second)

			view := ansi.Strip(p.View(78, 18))
			if !strings.HasPrefix(view, tc.want+"\n") || strings.Contains(view, "[destroy]") != tc.second.Destroy {
				t.Errorf("confirmation is not that of the second plan:\n%s", view)
			}
		})
	}
}

func TestConfirmation_GivenDrift_ShouldCountItAndDestroyNothing(t *testing.T) {
	plan := &sdk.PlanSummary{Drift: []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}}

	rows := confirmationRows(Input{Plan: plan, ModeLabel: "refresh-only"}, 78, 18)

	if want := []string{question, "Plan: 1 changed outside Terraform [refresh-only]", "", answers}; !slices.Equal(rows, want) {
		t.Errorf("confirmation =\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
}
