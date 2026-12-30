package apply

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const (
	question = "Are you sure you want to apply these changes?"
	answers  = "[y]es / [n]o"
)

var (
	keyDown = tea.KeyMsg{Type: tea.KeyDown}
	keyUp   = tea.KeyMsg{Type: tea.KeyUp}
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
	mixed := &sdk.PlanSummary{ToCreate: 2, ToUpdate: 1, ToDelete: 3, Changes: []sdk.PlanChange{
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
				"Plan: 2 to add, 1 to change, 3 to destroy",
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

func TestConfirmation_GivenMoreRowsThanThePane_ShouldScrollEveryAddressBetweenTheQuestionAndTheAnswers(t *testing.T) {
	const width, risk = 78, "Overall risk: CRITICAL"
	long := planDeleting(3, strings.Repeat("n", 200))
	for name, plan := range map[string]*sdk.PlanSummary{"many": planDeleting(50, "r"), "long": long} {
		for _, height := range []int{3, 4, 7, 12} {
			t.Run(fmt.Sprintf("%s in %d rows", name, height), func(t *testing.T) {
				p := New(&sdktest.MockService{}).(*Plugin)
				p.ApplyPlan("/tmp/reviewed.tfplan", Input{Plan: plan, Risk: risk})
				draw := func() []string {
					rows := strings.Split(ansi.Strip(p.View(width, height)), "\n")
					if len(rows) != height || rows[0] != question || rows[height-1] != answers {
						t.Fatalf("want %d rows from the question to the answers:\n%s", height, strings.Join(rows, "\n"))
					}
					if slices.ContainsFunc(rows, func(row string) bool { return ansi.StringWidth(row) > width }) {
						t.Fatalf("a row is wider than %d cells:\n%s", width, strings.Join(rows, "\n"))
					}
					for i, row := range rows {
						rows[i] = strings.TrimRight(row, " ▲┃│▼↵")
					}
					return rows[1 : height-1]
				}

				first := draw()
				seen := strings.Join(first, "")
				for range 100 {
					p.Update(keyDown)
					shown := draw()
					seen += shown[len(shown)-1]
				}

				if first[0] != fmt.Sprintf("Plan: %d to destroy", plan.ToDelete) {
					t.Errorf("first row = %q, want the counts", first[0])
				}
				for _, change := range plan.Changes {
					if !strings.Contains(seen, change.Resource.Address) {
						t.Errorf("never showed %q", change.Resource.Address)
					}
				}
				for range 100 {
					p.Update(keyUp)
				}
				if got := draw(); !slices.Equal(got, first) {
					t.Errorf("after ↑ to the top = %q, want %q", got, first)
				}
			})
		}
	}
}

func TestConfirmation_WhenItOpensAgain_ShouldStartAtTheTop(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	input := Input{Plan: planDeleting(50, "r")}
	p.ApplyPlan("/tmp/reviewed.tfplan", input)
	first := p.View(78, 8)
	p.Update(keyDown)
	if p.View(78, 8) == first {
		t.Fatal("setup: ↓ did not scroll")
	}

	p.ApplyPlan("/tmp/reviewed.tfplan", input)

	if got := p.View(78, 8); got != first {
		t.Errorf("view =\n%s\nwant it from the top:\n%s", got, first)
	}
}

func TestConfirmation_GivenNoRoomForIt_ShouldDrawPastThePane(t *testing.T) {
	wide := "terraform_data.web[\"\u0915" + strings.Repeat("\u093e", 85) + "\"]"
	for name, tc := range map[string]struct {
		plan          *sdk.PlanSummary
		width, height int
	}{
		"no row between the question and the answers": {planDeleting(1, "r"), 78, 2},
		"a pane of one cell":                          {planDeleting(1, "r"), 1, 60},
		"a character wider than a row":                {&sdk.PlanSummary{Changes: []sdk.PlanChange{planChange(wide, sdk.ActionDelete)}}, 78, 30},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.ApplyPlan("/tmp/reviewed.tfplan", Input{Plan: tc.plan})

			width, height := lipgloss.Size(p.View(tc.width, tc.height))

			if width <= tc.width && height <= tc.height {
				t.Errorf("view takes %dx%d, want more than %dx%d", width, height, tc.width, tc.height)
			}
		})
	}
}
