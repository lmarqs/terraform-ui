package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func (s *stateActionsApp) resize(width, height int) {
	s.send(tea.WindowSizeMsg{Width: width, Height: height})
}

// question returns the rows of the screen from the question on, without the
// spaces and line breaks that wrapping adds, or "" when it is not whole there.
func (s *stateActionsApp) question(key string, total int) string {
	squash := func(text string) string { return strings.Join(strings.Fields(text), "") }
	for _, action := range batchActions {
		if action.key != key {
			continue
		}
		start := squash(fmt.Sprintf(action.question, total))
		if _, asked, found := strings.Cut(squash(s.screen()), start); found && strings.Contains(asked, "(y/n)") {
			return start + asked
		}
	}
	return ""
}

func assertAsks(t *testing.T, s *stateActionsApp, key string, operands []string, named int) {
	t.Helper()
	question := s.question(key, len(operands))
	if question == "" {
		t.Fatalf("the question is not whole on the screen:\n%s", s.screen())
	}
	for i, address := range operands {
		if strings.Contains(question, address) != (i < named) {
			t.Errorf("%s named = %v:\n%s", address, i >= named, s.screen())
		}
	}
	rest := fmt.Sprintf("and%dmore,markedaspinnedinthelist(y/n)", len(operands)-named)
	if counts := strings.Contains(question, "more,"); counts != (named < len(operands)) || counts && !strings.Contains(question, rest) {
		t.Errorf("want %q after the names: %v:\n%s", rest, named < len(operands), s.screen())
	}
}

func assertPasses(t *testing.T, s *stateActionsApp, want []string) {
	t.Helper()
	s.press("y")
	if !slices.Equal(s.passed, want) {
		t.Errorf("passed to terraform = %q, want %q", s.passed, want)
	}
}

func TestBatchConfirmation_GivenASmallerScreen_ShouldShowTheHiddenOperandsBeforeItAsks(t *testing.T) {
	pad := strings.Repeat("k", 78)
	for _, screen := range []struct {
		name          string
		width, height int
		listed        []string
		named         int
	}{
		{"19 short addresses in 80x16", 80, 16, instances("terraform_data.web", 19), 10},
		{"five addresses of 107 cells in 45x14", 45, 14, instances(`terraform_data.web["`+pad+`"]`, 5), 1},
	} {
		for _, tc := range batchCases() {
			t.Run(screen.name+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, append(slices.Clone(screen.listed), "terraform_data.other"), screen.listed...)
				s.resize(screen.width, screen.height)
				filterList(s, "other")

				s.press("!" + tc.key)
				if view := s.screen(); strings.Contains(view, "(y/n)") {
					t.Fatalf("asked while the list hides operands:\n%s", view)
				}
				s.resize(200, 60)
				if shown := s.pinnedRows(screen.listed); !slices.Equal(shown, screen.listed) {
					t.Fatalf("list shows %q as pinned, want every operand", shown)
				}
				s.resize(screen.width, screen.height)

				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, screen.listed, screen.named)
				assertPasses(t, s, screen.listed)
			})
		}
	}
}

func TestBatchConfirmation_GivenATallScreen_ShouldNameEveryOperandAtOnce(t *testing.T) {
	listed := instances("terraform_data.web", 30)
	for _, tc := range batchCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, append(slices.Clone(listed), "terraform_data.other"), listed...)
			s.resize(80, 50)
			filterList(s, "other")
			s.press("!" + tc.key)
			assertAsks(t, s, tc.key, listed, 30)
			assertPasses(t, s, listed)
		})
	}
}

func TestBatchConfirmation_GivenAScreenTooSmallForTheQuestion_ShouldRefuse(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, tc := range batchCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			s.resize(80, 5)
			s.press("!" + tc.key)
			if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, "the terminal is too small") {
				t.Errorf("want a refusal:\n%s", view)
			}
			assertPasses(t, s, nil)
		})
	}
}

func TestBatchConfirmation_WhenTheScreenIsResized_ShouldFitTheNewSizeOrClose(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	const closed = -1
	for _, change := range []struct {
		name   string
		filter string
		height int
		named  int
	}{
		{"smaller, with every operand in the list", "", 12, 6},
		{"smaller, with a filter that hides operands", "other", 12, closed},
		{"too small for the question", "", 5, closed},
		{"larger, with a filter that hides operands", "other", 50, 19},
	} {
		for _, tc := range batchCases() {
			t.Run(change.name+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, append(slices.Clone(listed), "terraform_data.other"), listed...)
				if change.filter != "" {
					filterList(s, change.filter)
				}
				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, listed, 19)

				s.resize(80, change.height)
				if change.named == closed {
					if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, "nothing changed") {
						t.Errorf("want the question closed:\n%s", view)
					}
					assertPasses(t, s, nil)
					return
				}
				assertAsks(t, s, tc.key, listed, change.named)
				s.resize(80, 24)
				assertAsks(t, s, tc.key, listed, 19)
				assertPasses(t, s, listed)
			})
		}
	}
}

func TestPlanPalette_WhenTheScreenShrinksOverAFailedPlan_ShouldCloseTheQuestion(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, key := range []string{"t", "T"} {
		var planErr error
		s := openPlanListingWithPlanError(t, func() error { return planErr }, listed, listed...)
		planErr = errors.New("refresh refused")
		s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
		s.press("!" + key)
		assertAsks(t, s, key, listed, 19)

		s.resize(80, 12)
		if view := s.screen(); strings.Contains(view, "(y/n)") {
			t.Errorf("%s still asks without a list to point to:\n%s", key, view)
		}
		assertPasses(t, s, nil)
	}
}

// The request for the question travels as a message, so a resize can overtake it.
func TestBatchConfirmation_WhenAResizeOvertakesTheQuestion_ShouldOpenItForTheNewSize(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	s := openStateListing(t, smallScreen, listed, listed...)
	s.press("!")
	model, cmd := s.app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	s.app = model.(App)
	request := cmd().(sdk.RequestInputMsg)

	s.resize(80, 12)
	s.send(request)
	assertAsks(t, s, "d", listed, 6)
	assertPasses(t, s, listed)
}

// Taint's question takes two rows at 40 columns and the others one, which decides
// whether all 11 names fit under it.
func TestBatchConfirmation_ShouldMeasureTheWordingOfItsOwnAction(t *testing.T) {
	listed := instances("r.w", 11)
	named := map[string]int{"d": 11, "t": 8, "T": 11}
	for _, filter := range []string{"", "other"} {
		for _, tc := range batchCases() {
			open := func(t *testing.T) *stateActionsApp {
				s := tc.open(t, append(slices.Clone(listed), "r.other"), listed...)
				if filter != "" {
					filterList(s, filter)
				}
				return s
			}
			hidesFirst := filter != "" && named[tc.key] < len(listed)
			t.Run("opened small/filter="+filter+"/"+tc.name, func(t *testing.T) {
				s := open(t)
				s.resize(40, 16)
				s.press("!" + tc.key)
				if hidesFirst {
					if view := s.screen(); strings.Contains(view, "(y/n)") {
						t.Fatalf("asked while the list hides operands:\n%s", view)
					}
					s.press("!" + tc.key)
				}
				assertAsks(t, s, tc.key, listed, named[tc.key])
				assertPasses(t, s, listed)
			})
			t.Run("resized/filter="+filter+"/"+tc.name, func(t *testing.T) {
				s := open(t)
				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, listed, 11)
				s.resize(40, 16)
				if hidesFirst {
					if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, "nothing changed") {
						t.Errorf("want the question closed:\n%s", view)
					}
					assertPasses(t, s, nil)
					return
				}
				assertAsks(t, s, tc.key, listed, named[tc.key])
				assertPasses(t, s, listed)
			})
		}
	}
}
