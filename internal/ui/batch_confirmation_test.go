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

// screen is what the terminal shows: bubbletea drops the lines that do not fit from
// the top of the view, and cuts each at the right edge.
func (s *stateActionsApp) screen() string {
	lines := strings.Split(ansi.Strip(s.app.View()), "\n")
	lines = lines[max(0, len(lines)-s.app.height):]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, s.app.width, "")
	}
	return strings.Join(lines, "\n")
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
	{"d", "Remove %d resources from state?"},
	{"t", "Taint %d resources? (will recreate on next apply)"},
	{"T", "Untaint %d resources?"},
}

// The App's header and footer leave the confirmation 20 of the 24 rows, so 19
// one-line names fit under its question.
func TestBatchConfirmation_ShouldNameEveryResourceThatFitsASmallScreen(t *testing.T) {
	question := map[string]string{}
	for _, action := range batchActions {
		question[action.key] = action.question
	}
	listed := instances("terraform_data.web", 50)
	for _, batch := range []struct {
		name  string
		pins  []string
		named int
	}{
		{"first five and last three of 50", append(slices.Clone(listed[:5]), listed[47:]...), 8},
		{"the most that fit", listed[:19], 19},
		{"one more than fits", listed[:20], 18},
		{"all 50", []string{"terraform_data.web"}, 18},
	} {
		for _, tc := range batchCases() {
			t.Run(batch.name+"/"+tc.name, func(t *testing.T) {
				want := batch.pins
				if len(want) == 1 {
					want = listed
				}
				s := tc.open(t, listed, batch.pins...)
				s.press("!" + tc.key)

				screen := s.screen()
				_, asked, found := strings.Cut(screen, fmt.Sprintf(question[tc.key], len(want)))
				if !found || !strings.Contains(asked, "(y/n)") {
					t.Fatalf("the question is not whole on the screen:\n%s", screen)
				}
				for i, address := range want {
					if named := strings.Contains(asked, "  "+address+" "); named != (i < batch.named) {
						t.Errorf("%s named = %v:\n%s", address, named, screen)
					}
				}
				rest := fmt.Sprintf("  and %d more, marked as pinned in the list (y/n)", len(want)-batch.named)
				if counted := strings.Contains(asked, " more"); counted != (batch.named < len(want)) || counted && !strings.Contains(asked, rest) {
					t.Errorf("counts the rest = %v, want %q:\n%s", counted, rest, screen)
				}
				s.press("y")
				if !slices.Equal(s.passed, want) {
					t.Errorf("passed to terraform = %q, want %q", s.passed, want)
				}
			})
		}
	}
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
			s.press("g ]")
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
					"  " + want[0],
					"  " + want[17],
					fmt.Sprintf("  and %d more, marked as pinned in the list (y/n)", len(want)-18),
				} {
					if !strings.Contains(screen, part) {
						t.Errorf("screen lacks %q:\n%s", part, screen)
					}
				}
				if prompt := s.app.renderStatusBar(nil); strings.Contains(prompt, want[18]) {
					t.Errorf("prompt lists more names than it counts:\n%s", prompt)
				}
				s.press("y")

				if !slices.Equal(s.passed, want) {
					t.Errorf("passed %d operands to terraform: %q, want the %d confirmed", len(s.passed), s.passed, len(want))
				}
			})
		}
	}
}

func TestBatchConfirmation_GivenLongAddresses_ShouldFitASmallScreen(t *testing.T) {
	for name, glyph := range map[string]string{
		"unbroken": "k", "hyphens": "a-", "wide": "界", "half lines": strings.Repeat("k", 39) + "-",
	} {
		for _, batch := range []struct{ cells, count int }{{300, 1}, {300, 5}, {300, 30}, {900, 1}, {900, 5}, {3000, 1}, {3000, 5}} {
			long := fmt.Sprintf(`module.app["%s"].terraform_data.web`, strings.Repeat(glyph, batch.cells/ansi.StringWidth(glyph)))
			listed := instances(long, batch.count)
			for _, action := range batchActions {
				t.Run(fmt.Sprintf("%s/%d cells/%d/%s", name, batch.cells, batch.count, action.key), func(t *testing.T) {
					pins := []string{long}
					if action.key == "d" {
						for i := range 9 {
							pins = append(pins, fmt.Sprintf("%s_gone%d", long, i))
						}
					}
					s := openStateListing(t, smallScreen, listed, pins...)
					s.press("!" + action.key)

					prompt := ansi.Strip(s.app.renderStatusBar(nil))
					if lines := strings.Count(prompt, "\n") + 1; lines > 20 {
						t.Errorf("prompt takes %d lines:\n%s", lines, prompt)
					}
					parts := []string{"(y/n)"}
					if batch.count == 1 || batch.cells == 300 && name != "wide" {
						parts = append(parts, "web[10]")
					}
					for _, line := range strings.Split(prompt, "\n") {
						if width := ansi.StringWidth(line); width > smallScreen.Width {
							t.Errorf("a line takes %d cells:\n%s", width, prompt)
						}
					}
					if named := strings.Count(prompt, "web["); batch.count > 1 {
						parts = append(parts, fmt.Sprintf("and %d more, marked as pinned in the list", batch.count-named))
					}
					if batch.count > 1 && strings.Contains(prompt, "…") && action.key != "d" {
						t.Errorf("a listed name is cut:\n%s", prompt)
					}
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
