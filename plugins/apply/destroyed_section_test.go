package apply

import (
	"fmt"
	"slices"
	"strings"
	"testing"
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

// Every address is whole on the screen or in the count, however short the view.
func TestApplyPlan_GivenAnyHeight_ShouldNameOrCountEveryInstance(t *testing.T) {
	const risk = "Overall risk: CRITICAL"
	for _, cells := range []int{1, 60, 100} {
		for count := 1; count <= 12; count++ {
			plan := planDeleting(count, strings.Repeat("n", cells))
			for height := 4; height <= 30; height++ {
				rows := confirmationRows(Input{Plan: plan, Risk: risk}, 78, height)
				view := strings.Join(rows, "\n")
				if len(rows) > height || rows[0] != question || !slices.Contains(rows, risk) || rows[len(rows)-1] != answers {
					t.Errorf("%d of %d cells in %d rows: want the question, the risk and the answers:\n%s", count, cells, height, view)
				}

				shown, named := strings.Join(rows, ""), 0
				for _, change := range plan.Changes {
					if strings.Contains(shown, change.Resource.Address) {
						named++
					}
				}
				counted := strings.Contains(view, fmt.Sprintf("… and %d more", count-named))
				if named == 0 {
					counted = strings.Contains(view, fmt.Sprintf("Destroys or replaces: %d", count))
				}
				if counted == (named == count) {
					t.Errorf("%d of %d cells in %d rows: names %d and counts the rest = %v:\n%s", count, cells, height, named, counted, view)
				}
				if cells == 1 && named == 0 {
					t.Errorf("%d in %d rows: names no address:\n%s", count, height, view)
				}
			}
		}
	}
}

func TestApplyPlan_GivenThreeRows_ShouldKeepTheQuestionRiskAndAnswers(t *testing.T) {
	got := confirmationRows(Input{Plan: planDeleting(2, "r"), Risk: "Overall risk: HIGH"}, 78, 3)

	if want := []string{question, "Overall risk: HIGH", answers}; !slices.Equal(got, want) {
		t.Errorf("confirmation = %q, want %q", got, want)
	}
}
