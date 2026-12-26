package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var smallScreen = tea.WindowSizeMsg{Width: 80, Height: 24}

// screen is what a terminal of smallScreen shows: bubbletea drops the lines that
// do not fit from the top of the view.
func (s *stateActionsApp) screen() string {
	lines := strings.Split(ansi.Strip(s.app.View()), "\n")
	return strings.Join(lines[max(0, len(lines)-smallScreen.Height):], "\n")
}

// instances numbers them from 10, so their text order is their numeric order.
func instances(resource string, n int) []string {
	addresses := make([]string, n)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("%s[%d]", resource, 10+i)
	}
	return addresses
}

var batchActions = []struct{ key, question string }{
	{"d", "Remove %d resources from state? (y/n)"},
	{"t", "Taint %d resources? (will recreate on next apply)"},
	{"T", "Untaint %d resources?"},
}

func TestBatchConfirmation_GivenMoreOperandsThanFit_ShouldKeepTheQuestionOnASmallScreen(t *testing.T) {
	for _, source := range []struct {
		name string
		open func(t *testing.T) (*stateActionsApp, []string)
	}{
		{"one pin that selects 30 instances", func(t *testing.T) (*stateActionsApp, []string) {
			listed := instances("terraform_data.web", 30)
			return openStateListing(t, smallScreen, append(listed, "terraform_data.other"), "terraform_data.web"), listed
		}},
		{"40 pins from a module row", func(t *testing.T) (*stateActionsApp, []string) {
			listed := instances("module.app.terraform_data.web", 40)
			s := openStateListing(t, smallScreen, listed)
			s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
			s.press("g ")
			return s, listed
		}},
	} {
		for _, action := range batchActions {
			t.Run(source.name+"/"+action.key, func(t *testing.T) {
				s, want := source.open(t)
				s.press("!" + action.key)

				screen := s.screen()
				for _, part := range []string{
					fmt.Sprintf(action.question, len(want)),
					"(y/n)",
					"  " + want[0],
					"  " + want[4],
					fmt.Sprintf("  and %d more, marked as pinned in the list", len(want)-5),
				} {
					if !strings.Contains(screen, part) {
						t.Errorf("screen lacks %q:\n%s", part, screen)
					}
				}
				if prompt := s.app.renderStatusBar(nil); strings.Contains(prompt, want[5]) {
					t.Errorf("prompt lists more names than the limit:\n%s", prompt)
				}
				s.press("y")

				if !slices.Equal(s.passed, want) {
					t.Errorf("passed %d operands to terraform: %q, want the %d confirmed", len(s.passed), s.passed, len(want))
				}
			})
		}
	}
}

// The rest is marked as pinned only when the user can find every operand marked
// in the list: not a pin the state lacks, nor a row that a filter hides.
func TestBatchConfirmation_GivenAnOperandTheListDoesNotShow_ShouldNotSayItIsMarked(t *testing.T) {
	listed := instances("terraform_data.web", 30)
	for _, action := range batchActions {
		t.Run("unlisted/"+action.key, func(t *testing.T) {
			s := openStateListing(t, smallScreen, listed, "terraform_data.web", "terraform_data.gone[0]")
			s.press("!" + action.key)
			if screen := s.screen(); !strings.Contains(screen, "  and 26 more") || strings.Contains(screen, "marked as pinned") {
				t.Errorf("screen lacks a plain count of the rest:\n%s", screen)
			}
		})
		t.Run("filtered/"+action.key, func(t *testing.T) {
			s := openStateListing(t, smallScreen, listed, "terraform_data.web")
			s.press("/29")
			s.send(tea.KeyMsg{Type: tea.KeyEsc})
			s.press("!" + action.key)
			if screen := s.screen(); !strings.Contains(screen, "  and 25 more") || strings.Contains(screen, "marked as pinned") {
				t.Errorf("screen lacks a plain count of the rest:\n%s", screen)
			}
		})
	}
}

func TestBatchConfirmation_GivenLongAddresses_ShouldFitASmallScreen(t *testing.T) {
	for name, glyph := range map[string]string{
		"unbroken": "k", "hyphens": "a-", "wide": "界", "half lines": strings.Repeat("k", 39) + "-",
	} {
		long := fmt.Sprintf(`module.app["%s"].terraform_data.web`, strings.Repeat(glyph, 900/len(glyph)))
		for _, listed := range [][]string{instances(long, 1), instances(long, 5), instances(long, 30)} {
			for _, action := range batchActions {
				t.Run(fmt.Sprintf("%s/%d/%s", name, len(listed), action.key), func(t *testing.T) {
					pins := []string{long}
					if action.key == "d" {
						for i := range 9 {
							pins = append(pins, fmt.Sprintf("%s_gone%d", long, i))
						}
					}
					s := openStateListing(t, smallScreen, listed, pins...)
					s.press("!" + action.key)

					prompt := ansi.Strip(s.app.renderStatusBar(nil))
					if lines := strings.Count(prompt, "\n") + 1; lines > smallScreen.Height {
						t.Errorf("prompt takes %d lines:\n%s", lines, prompt)
					}
					parts := []string{"web[10]", "(y/n)"}
					if action.key == "d" {
						parts = append(parts, "web_gone0", "web_gone1", "and 7 more")
					}
					joined := strings.Join(strings.Fields(prompt), "")
					for _, part := range parts {
						if !strings.Contains(joined, strings.ReplaceAll(part, " ", "")) {
							t.Errorf("prompt lacks %q:\n%s", part, prompt)
						}
					}
					s.press("y")
					if !slices.Equal(s.passed, listed) {
						t.Errorf("passed to terraform = %d operands, want the %d whole addresses", len(s.passed), len(listed))
					}
				})
			}
		}
	}
}
