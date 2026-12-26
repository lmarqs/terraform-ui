package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const pinsChangedLine = "Question closed, nothing changed: the pinned resources are different now"

// holdPlanCompletion opens Plan and delivers its result, but not the completion
// that prunes the pins, which the returned command carries.
func holdPlanCompletion(t *testing.T, s *stateActionsApp) tea.Cmd {
	t.Helper()
	run, ok := s.start(sdk.NavigateMsg{PluginID: "plan"})().(tea.BatchMsg)
	if !ok {
		t.Fatal("opening Plan did not start a batch")
	}
	return s.start(run[0]())
}

// openWithHeldCompletion shows view while the plan's completion is still to come.
func openWithHeldCompletion(t *testing.T, s *stateActionsApp, view string) tea.Cmd {
	t.Helper()
	completion := holdPlanCompletion(t, s)
	if view != "plan" {
		s.send(sdk.NavigateMsg{PluginID: view})
	}
	return completion
}

func assertQuestionOpen(t *testing.T, s *stateActionsApp) {
	t.Helper()
	if view := s.screen(); !strings.Contains(view, "(y/n)") {
		t.Fatalf("no question on the screen:\n%s", view)
	}
}

func assertQuestionClosedByPins(t *testing.T, s *stateActionsApp) {
	t.Helper()
	if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, pinsChangedLine) {
		t.Errorf("want the question closed with %q:\n%s", pinsChangedLine, view)
	}
	s.press("y")
	if len(s.passed) != 0 {
		t.Errorf("passed to terraform = %q, want nothing", s.passed)
	}
}

var pinQuestions = []struct{ view, key string }{
	{"state", "d"}, {"state", "t"}, {"state", "T"}, {"plan", "t"}, {"plan", "T"},
}

func TestBatchQuestion_WhenAPlanCompletionPrunesAPin_ShouldCloseAndChangeNothing(t *testing.T) {
	for _, tc := range prunedPinCases {
		for _, q := range pinQuestions {
			t.Run(tc.name+"/"+q.view+" "+q.key, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				completion := openWithHeldCompletion(t, s, q.view)
				s.press("!" + q.key)
				assertQuestionOpen(t, s)

				drainPolicyAppCommand(&s.app, completion)

				assertQuestionClosedByPins(t, s)
			})
		}
	}
}

func TestBatchQuestion_WhenAPlanCompletionPrunesNothing_ShouldStayOpen(t *testing.T) {
	pins := []string{keptAddress, prunedAddress}
	for _, q := range pinQuestions {
		t.Run(q.view+" "+q.key, func(t *testing.T) {
			s := newPlannedPinApp(t, pins, pins...)
			completion := openWithHeldCompletion(t, s, q.view)
			s.press("!" + q.key)

			drainPolicyAppCommand(&s.app, completion)

			assertQuestionOpen(t, s)
			s.press("y")
			if !slices.Equal(s.passed, pins) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, pins)
			}
		})
	}
}

// A question about the row under the cursor names its own operand, which the
// pins do not choose.
func TestRowQuestion_WhenAPlanCompletionPrunesAPin_ShouldStayOpen(t *testing.T) {
	move := func(s *stateActionsApp) {
		s.press("m2")
		s.send(tea.KeyMsg{Type: tea.KeyEnter})
	}
	for _, tc := range prunedPinCases {
		for name, ask := range map[string]func(s *stateActionsApp){
			"d": func(s *stateActionsApp) { s.press("d") },
			"t": func(s *stateActionsApp) { s.press("t") },
			"T": func(s *stateActionsApp) { s.press("T") },
			"m": move,
		} {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				completion := openWithHeldCompletion(t, s, "state")
				s.press("j")
				ask(s)
				assertQuestionOpen(t, s)

				drainPolicyAppCommand(&s.app, completion)

				assertQuestionOpen(t, s)
				s.press("y")
				if want := []string{prunedAddress}; !slices.Equal(s.passed, want) {
					t.Errorf("passed to terraform = %q, want %q", s.passed, want)
				}
			})
		}
	}
}

func TestPaletteMove_WhenAPlanCompletionPrunesItsPin_ShouldNotMove(t *testing.T) {
	submit := func(s *stateActionsApp) {
		s.press("2")
		s.send(tea.KeyMsg{Type: tea.KeyEnter})
	}
	t.Run("while the confirmation is open", func(t *testing.T) {
		s := newPrunedPinApp(t, prunedAddress)
		completion := openWithHeldCompletion(t, s, "state")
		s.press("!m")
		submit(s)
		assertQuestionOpen(t, s)

		drainPolicyAppCommand(&s.app, completion)

		assertQuestionClosedByPins(t, s)
	})
	t.Run("while the destination is typed", func(t *testing.T) {
		s := newPrunedPinApp(t, prunedAddress)
		completion := openWithHeldCompletion(t, s, "state")
		s.press("!m")

		drainPolicyAppCommand(&s.app, completion)

		if view := s.screen(); !strings.Contains(view, "Move to: "+prunedAddress) {
			t.Fatalf("the text prompt did not stay open:\n%s", view)
		}
		submit(s)
		assertQuestionClosedByPins(t, s)
	})
}

// The request for the question travels as a message, so a prune can overtake it.
func TestBatchQuestion_WhenAPlanCompletionOvertakesTheRequest_ShouldNotOpen(t *testing.T) {
	for _, tc := range prunedPinCases {
		for _, q := range pinQuestions {
			t.Run(tc.name+"/"+q.view+" "+q.key, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				completion := openWithHeldCompletion(t, s, q.view)
				s.press("!")
				request := s.start(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(q.key)})()

				drainPolicyAppCommand(&s.app, completion)
				s.send(request)

				assertQuestionClosedByPins(t, s)
			})
		}
		for _, q := range pinQuestions {
			if q.key == "d" {
				continue
			}
			t.Run(tc.name+"/after the plugin took it/"+q.view+" "+q.key, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				completion := openWithHeldCompletion(t, s, q.view)
				s.press("!")
				request := s.start(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(q.key)})()
				question := s.start(request)()

				drainPolicyAppCommand(&s.app, completion)
				s.send(question)

				assertQuestionClosedByPins(t, s)
			})
		}
	}
}
