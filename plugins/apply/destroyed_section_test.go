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

// fitsAlone reports whether a view of height rows has room for address and the count
// of the rest between the question, a one-row risk and the answer keys.
func fitsAlone(address string, rest, width, height int) bool {
	cells := len("  ") + len(address)
	rows := (cells + width - 1) / width
	if lastRow := cells - (rows-1)*width; rest > 0 && lastRow+len(fmt.Sprintf(" . and %d more", rest)) > width {
		rows++
	}
	return rows <= height-3
}

// Every address is whole on the screen or in the count, however short the view, and
// a number stands alone only when no address fits.
func TestApplyPlan_GivenAnyHeight_ShouldNameAnAddressIfOneFits(t *testing.T) {
	const risk = "Overall risk: CRITICAL"
	for _, lengths := range [][]int{{20}, {75}, {120}, {200, 20}, {400, 90, 20}, {60, 400, 75, 150}, {900}} {
		for count := 1; count <= 12; count++ {
			plan := &sdk.PlanSummary{ToDelete: count}
			for i := range count {
				address := fmt.Sprintf("null_resource.r%02d_", i)
				address += strings.Repeat("n", lengths[i%len(lengths)]-len(address))
				plan.Changes = append(plan.Changes, planChange(address, sdk.ActionDelete))
			}
			for height := 4; height <= 30; height++ {
				rows := confirmationRows(Input{Plan: plan, Risk: risk}, 78, height)
				view := strings.Join(rows, "\n")
				if len(rows) > height || rows[0] != question || !slices.Contains(rows, risk) || rows[len(rows)-1] != answers {
					t.Errorf("%d of %v cells in %d rows: want the question, the risk and the answers:\n%s", count, lengths, height, view)
				}

				shown, named, anyFits := strings.Join(rows, ""), 0, false
				for _, change := range plan.Changes {
					if strings.Contains(shown, change.Resource.Address) {
						named++
					}
					anyFits = anyFits || fitsAlone(change.Resource.Address, count-1, 78, height)
				}
				if (named > 0) != anyFits {
					t.Errorf("%d of %v cells in %d rows: names %d, one fits = %v:\n%s", count, lengths, height, named, anyFits, view)
				}
				counted := strings.Contains(view, fmt.Sprintf("… and %d more", count-named))
				if named == 0 {
					counted = strings.Contains(view, fmt.Sprintf("Destroys or replaces: %d", count))
				}
				if counted == (named == count) {
					t.Errorf("%d of %v cells in %d rows: names %d and counts the rest = %v:\n%s", count, lengths, height, named, counted, view)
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
