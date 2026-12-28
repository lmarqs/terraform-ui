package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// keyWithSpaces returns an address with a wide character in its key, after spaces that
// start at column.
func keyWithSpaces(column, spaces int) string {
	const start = `terraform_data.gone["`
	return start + strings.Repeat("a", column-len(start)) + strings.Repeat(" ", spaces) + `界"]`
}

// A wide character that does not fit leaves a cell free, which can pass for a space.
func TestQuestionLines_GivenSpacesWhereARowEnds_ShouldTellTheAddressesApart(t *testing.T) {
	for _, tc := range batchCases()[:3] {
		for column := 68; column <= 80; column++ {
			t.Run(fmt.Sprintf("%s/%d", tc.name, column), func(t *testing.T) {
				pins := []string{keyWithSpaces(column, 1), keyWithSpaces(column, 2)}
				s := tc.open(t, []string{"terraform_data.web"}, pins...)
				s.press("!" + tc.key)

				rows := s.lineRows()
				second := slices.IndexFunc(rows[1:], func(row string) bool { return strings.HasPrefix(row, "  terraform_data.gone") }) + 1
				if second < 1 {
					t.Fatalf("no second address:\n%s", s.screen())
				}
				if one, two := rows[:second], rows[second:]; slices.Equal(one, two[:min(len(one), len(two))]) {
					t.Errorf("both addresses look the same:\n%s", s.screen())
				}
				assertPasses(t, s, pins)
			})
		}
	}
}

func TestSingleQuestion_GivenSpacesWhereARowEnds_ShouldTellTheAddressesApart(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for column := 60; column <= 80; column++ {
			asked := func(spaces int) string {
				screen := terminal(newRowPromptApp(t, standalone, keyWithSpaces(column, spaces), 80, 24).app)
				return screen[strings.Index(screen, "Remove "):]
			}
			if one, two := asked(1), asked(2); one == two {
				t.Errorf("column %d: both questions look the same:\n%s", column, one)
			}
		}
	})
}

func TestQuestion_ShouldMarkOnlyTheRowsThatContinue(t *testing.T) {
	long := `terraform_data.web["` + strings.Repeat("ab  c ", 50) + `"]`
	listed := []string{long, "terraform_data.web"}
	for _, tc := range questionCases() {
		t.Run(tc.name, func(t *testing.T) {
			rows := tc.open(t, listed, listed...).lineRows()
			last := slices.Index(rows, "  terraform_data.web") - 1
			if last < 1 {
				t.Fatalf("want the long address on several rows and the short one after it: %q", rows)
			}
			for i, row := range rows[:last+2] {
				if marked := strings.HasSuffix(row, "↵"); marked != (i < last) || ansi.StringWidth(row) > 80 {
					t.Errorf("row %d of %d is marked = %t: %q", i, last+1, marked, row)
				}
			}
		})
	}
}
