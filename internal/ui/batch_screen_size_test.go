package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func (s *stateActionsApp) resize(width, height int) {
	s.send(tea.WindowSizeMsg{Width: width, Height: height})
}

func squash(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, "↵", "")), "")
}

// question returns the rows of the screen from the question on, without the
// spaces, marks and line breaks that wrapping adds, or "" when it is not whole there.
func (s *stateActionsApp) question(key string, total int) string {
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

func assertAsks(t *testing.T, s *stateActionsApp, key string, operands []string) {
	t.Helper()
	if s.question(key, len(operands)) == "" {
		t.Fatalf("the question is not whole on the screen:\n%s", s.screen())
	}
	if lines := s.allLines(); !slices.Equal(lines, indentedRows(operands)) {
		t.Errorf("the question lists %q, want %q:\n%s", lines, operands, s.screen())
	}
}

func assertPasses(t *testing.T, s *stateActionsApp, want []string) {
	t.Helper()
	s.press("y")
	if !slices.Equal(s.passed, want) {
		t.Errorf("passed to terraform = %q, want %q", s.passed, want)
	}
}

func TestBatchConfirmation_WhenTheScreenIsResized_ShouldKeepAskingAboutTheSameResources(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, filter := range []string{"", "other"} {
		for _, tc := range batchCases() {
			t.Run("filter="+filter+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, append(slices.Clone(listed), "terraform_data.other"), listed...)
				if filter != "" {
					filterList(s, filter)
				}
				s.press("!" + tc.key)
				for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 80, Height: 12}, {Width: 40, Height: 16}, {Width: 80, Height: 50}} {
					s.send(size)
					assertAsks(t, s, tc.key, listed)
				}
				assertPasses(t, s, listed)
			})
		}
	}
}

func TestBatchConfirmation_GivenAScreenTooSmallForTheQuestion_ShouldRefuse(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, tc := range batchCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			s.resize(80, 5)
			s.press("!" + tc.key)
			assertRefusedAsTooSmall(t, s)
		})
	}
}

func TestPlanPalette_WhenTheScreenShrinksOverAFailedPlan_ShouldKeepAsking(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, key := range []string{"t", "T"} {
		var planErr error
		s := openPlanListingWithPlanError(t, func() error { return planErr }, listed, listed...)
		planErr = errors.New("refresh refused")
		s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
		s.press("!" + key)

		s.resize(80, 12)
		assertAsks(t, s, key, listed)
		assertPasses(t, s, listed)
	}
}

// The request for the question travels as a message, so a resize can overtake it.
func TestBatchConfirmation_WhenAResizeOvertakesTheQuestion_ShouldOpenItForTheNewSize(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	s := openStateListing(t, smallScreen, listed, listed...)
	s.press("!")
	model, cmd := s.app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	s.app = model.(App)
	request := cmd()

	s.resize(80, 12)
	s.send(request)
	assertAsks(t, s, "d", listed)
	assertPasses(t, s, listed)
}
