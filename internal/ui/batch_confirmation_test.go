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

func TestBatchConfirmation_ShouldListExactlyThePinnedResources(t *testing.T) {
	listed := instances("terraform_data.web", 50)
	for name, pins := range map[string][]string{
		"first five and last three": slices.Concat(listed[:5], listed[47:]),
		"all but one":               listed,
	} {
		for _, tc := range batchCases() {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, append(slices.Clone(listed), "terraform_data.other"), pins...)
				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, pins)
				assertPasses(t, s, pins)
			})
		}
	}
}

func TestBatchConfirmation_GivenPinsFromAModuleRow_ShouldListEach(t *testing.T) {
	listed := instances("module.app.terraform_data.web", 40)
	for _, action := range batchActions {
		t.Run(action.key, func(t *testing.T) {
			s := openStateListing(t, smallScreen, listed)
			s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
			s.press("g ]")
			s.press("!" + action.key)
			assertAsks(t, s, action.key, listed)
			assertPasses(t, s, listed)
		})
	}
}

func TestBatchConfirmation_GivenLongAddresses_ShouldShowThemWholeOnASmallScreen(t *testing.T) {
	for name, glyph := range map[string]string{
		"unbroken": "k", "hyphens": "a-", "wide": "界", "half lines": strings.Repeat("k", 39) + "-",
	} {
		for _, batch := range []struct{ cells, count int }{{300, 1}, {300, 5}, {300, 30}, {900, 1}, {900, 5}, {3000, 5}} {
			long := fmt.Sprintf(`module.app["%s"].terraform_data.web`, strings.Repeat(glyph, batch.cells/ansi.StringWidth(glyph)))
			listed := instances(long, batch.count)
			for _, action := range batchActions {
				t.Run(fmt.Sprintf("%s/%d cells/%d/%s", name, batch.cells, batch.count, action.key), func(t *testing.T) {
					s := openStateListing(t, smallScreen, listed, listed...)
					s.press("!" + action.key)

					prompt := ansi.Strip(s.app.renderStatusBar(nil))
					for _, line := range strings.Split(s.app.View(), "\n") {
						if width := ansi.StringWidth(line); width > smallScreen.Width {
							t.Errorf("a row takes %d cells:\n%s", width, s.app.View())
						}
					}
					if batch.count > 1 {
						assertAsks(t, s, action.key, listed)
					} else if !strings.Contains(squash(s.screen()), squash(listed[0])) {
						t.Errorf("the question does not name the whole address:\n%s", s.screen())
					}
					if !strings.Contains(prompt, "(y/n)") {
						t.Errorf("prompt lacks (y/n):\n%s", prompt)
					}
					assertPasses(t, s, listed)
				})
			}
		}
	}
}
