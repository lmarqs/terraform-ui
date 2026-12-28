package apply

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestApplyPlan_GivenRoomForAll_ShouldListTenAndCountTheRest(t *testing.T) {
	for count, more := range map[int]string{1: "", 10: "", 11: "  … and 1 more", 50: "  … and 40 more"} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			plan := planDeleting(count, "r")
			want := []string{question, fmt.Sprintf("Plan: %d to destroy", count), "Destroys or replaces:"}
			for _, change := range plan.Changes[:min(count, 10)] {
				want = append(want, "  "+change.Resource.Address)
			}
			if more != "" {
				want = append(want, more)
			}
			want = append(want, "", answers)

			if got := confirmationRows(Input{Plan: plan}, 78, 40); !slices.Equal(got, want) {
				t.Errorf("confirmation =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// However short the view, it lists what is destroyed or says how many, and lists
// only when the whole list fits.
func TestApplyPlan_GivenAnyHeight_ShouldShowTheWholeListOrTheNumber(t *testing.T) {
	const width, risk = 78, "Overall risk: CRITICAL"
	for _, lengths := range [][]int{{20}, {75}, {120}, {200, 20}, {400, 90, 20}, {60, 400, 75, 150}, {900}} {
		for count := 1; count <= 12; count++ {
			plan := &sdk.PlanSummary{ToDelete: count}
			// The question, the counts, the risk, the heading and the answers take one row each.
			listed := 5
			for i := range count {
				address := fmt.Sprintf("null_resource.r%02d_", i)
				address += strings.Repeat("n", lengths[i%len(lengths)]-len(address))
				plan.Changes = append(plan.Changes, planChange(address, sdk.ActionDelete))
				if i < 10 {
					// A row that continues ends in a mark of one cell.
					if cells := len("  ") + len(address); cells > width {
						listed += (cells + width - 2) / (width - 1)
					} else {
						listed++
					}
				}
			}
			if count > 10 {
				listed++
			}
			for height := 4; height <= 30; height++ {
				rows := confirmationRows(Input{Plan: plan, Risk: risk}, width, height)
				view := strings.Join(rows, "\n")
				if len(rows) > height || rows[0] != question || !slices.Contains(rows, risk) || rows[len(rows)-1] != answers {
					t.Errorf("%d of %v cells in %d rows: want the question, the risk and the answers:\n%s", count, lengths, height, view)
				}
				if slices.ContainsFunc(rows, func(row string) bool { return lipgloss.Width(row) > width }) {
					t.Errorf("%d of %v cells in %d rows: a row is wider than %d cells:\n%s", count, lengths, height, width, view)
				}

				if listed > height {
					number := fmt.Sprintf("Destroys or replaces: %d", count)
					if !slices.Contains(rows, number) || strings.Contains(view, "null_resource.") {
						t.Errorf("%d of %v cells in %d rows: want %q and no address:\n%s", count, lengths, height, number, view)
					}
					continue
				}
				shown := strings.ReplaceAll(strings.Join(rows, ""), "↵", "")
				for i, change := range plan.Changes {
					if strings.Contains(shown, change.Resource.Address) != (i < 10) {
						t.Errorf("%d of %v cells in %d rows: want the first 10 addresses whole, address %d is not as expected:\n%s", count, lengths, height, i, view)
					}
				}
				if more := fmt.Sprintf("… and %d more", count-10); strings.Contains(view, "… and ") != (count > 10) || count > 10 && !strings.Contains(view, more) {
					t.Errorf("%d of %v cells in %d rows: want the rest counted:\n%s", count, lengths, height, view)
				}
			}
		}
	}
}

func TestApplyPlan_GivenLessRoom_ShouldDropTheBlankThenTheListThenTheCounts(t *testing.T) {
	const risk, counts, number = "Overall risk: HIGH", "Plan: 3 to destroy", "Destroys or replaces: 3"
	list := []string{question, counts, risk, "Destroys or replaces:", "  null_resource.r00", "  null_resource.r01", "  null_resource.r02"}
	for height, want := range map[int][]string{
		9: append(slices.Clone(list), "", answers),
		8: append(slices.Clone(list), answers),
		7: {question, counts, risk, number, "", answers},
		6: {question, counts, risk, number, "", answers},
		5: {question, counts, risk, number, answers},
		4: {question, risk, number, answers},
		3: {question, risk, answers},
	} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			got := confirmationRows(Input{Plan: planDeleting(3, "r"), Risk: risk}, 78, height)

			if !slices.Equal(got, want) {
				t.Errorf("confirmation =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestApplyPlan_GivenThreeRows_ShouldKeepTheQuestionRiskAndAnswers(t *testing.T) {
	got := confirmationRows(Input{Plan: planDeleting(2, "r"), Risk: "Overall risk: HIGH"}, 78, 3)

	if want := []string{question, "Overall risk: HIGH", answers}; !slices.Equal(got, want) {
		t.Errorf("confirmation = %q, want %q", got, want)
	}
}

func TestApplyPlan_GivenANarrowPane_ShouldWrapTheCountAndKeepTheAnswers(t *testing.T) {
	const width = 12
	input := Input{Plan: planDeleting(12, "r"), Risk: "Overall risk: HIGH"}
	for height := 8; height <= 40; height++ {
		rows := confirmationRows(input, width, height)
		view := strings.Join(rows, "\n")
		if slices.ContainsFunc(rows, func(row string) bool { return lipgloss.Width(row) > width }) {
			t.Errorf("height %d: a row is wider than %d cells:\n%s", height, width, view)
		}
		if len(rows) > height || rows[len(rows)-1] != answers {
			t.Errorf("height %d: %d rows, want at most %d ending in the answers:\n%s", height, len(rows), height, view)
		}
	}

	if shown := strings.Join(confirmationRows(input, width, 40), ""); !strings.Contains(shown, "… and 2 more") {
		t.Errorf("confirmation should count the 2 left out, got %q", shown)
	}
}

func TestConfirmation_GivenAnAddressWithACharacterWiderThanARow_ShouldNumberTheListInstead(t *testing.T) {
	address := "terraform_data.web[\"\u0915" + strings.Repeat("\u093e", 85) + "\"]"
	plan := &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{planChange(address, sdk.ActionDelete)}}
	for width, listed := range map[int]bool{80: false, 120: true} {
		view := strings.Join(confirmationRows(Input{Plan: plan}, width, 30), "\n")
		if strings.Contains(view, address) != listed || strings.Contains(view, "Destroys or replaces: 1") == listed {
			t.Errorf("width %d: want the address listed = %t:\n%s", width, listed, view)
		}
	}
}
