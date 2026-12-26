package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

func confirmAddresses(n int, name string) []string {
	addresses := make([]string, n)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("null_resource.%s%02d", name, i)
	}
	return addresses
}

// newPromptApp returns an App of the given size with the addresses pinned in
// State and the confirmation of the batch action open.
func newPromptApp(t *testing.T, standalone bool, action string, addresses []string, width, height int) *appDriver {
	t.Helper()
	list := viewCase{"state", tfuistate.New, tfuistate.StateListMsg{Resources: resources(addresses...)}}
	d, _ := newListApp(t, list, standalone)
	d.send(tea.WindowSizeMsg{Width: width, Height: height})
	d.pin(addresses...)
	d.key('!')
	// Taint needs a second round: the request, then the plugin's prompt.
	for cmd := d.key(rune(action[0])); cmd != nil && !d.app.input.isOpen(); {
		cmd = d.follow(cmd)
	}
	if !d.app.input.isOpen() {
		t.Fatalf("!%s should open a prompt", action)
	}
	return d
}

// assertDrawn checks that the view fits the terminal and holds every text.
// BubbleTea drops the top rows of a taller view.
func assertDrawn(t *testing.T, a App, texts ...string) {
	t.Helper()
	view := ansi.Strip(a.View())
	if got := lipgloss.Height(view); got > a.height {
		t.Errorf("view is %d rows on a terminal of %d:\n%s", got, a.height, view)
	}
	for _, text := range texts {
		if !strings.Contains(view, text) {
			t.Errorf("view should show %q:\n%s", text, view)
		}
	}
}

func forEachLayout(t *testing.T, test func(t *testing.T, standalone bool)) {
	t.Helper()
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) { test(t, standalone) })
	}
}

func TestApp_View_GivenABatchPrompt_ShouldShowTheQuestionAndItsAnswerKeys(t *testing.T) {
	long := confirmAddresses(10, strings.Repeat("long_name_", 8))
	tests := []struct {
		name      string
		action    string
		addresses []string
		height    int
		texts     []string
	}{
		{"remove 50", "d", confirmAddresses(50, "r"), 24, []string{"Remove 50 resources from state?", "null_resource.r09", "… and 40 more", "(y/n)"}},
		{"taint 50", "t", confirmAddresses(50, "r"), 24, []string{"Taint 50 resources? (will recreate on next apply)", "… and 40 more", "(y/n)"}},
		{"remove 50 on a short terminal", "d", confirmAddresses(50, "r"), 12, []string{"Remove 50 resources from state?", "(y/n)"}},
		{"taint 50 on a short terminal", "t", confirmAddresses(50, "r"), 12, []string{"Taint 50 resources?", "(y/n)"}},
		{"long addresses", "d", long, 24, []string{"Remove 10 resources from state?", "(y/n)"}},
		{"long addresses on a short terminal", "d", long, 12, []string{"Remove 10 resources from state?", "(y/n)"}},
	}
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				d := newPromptApp(t, standalone, tt.action, tt.addresses, 80, tt.height)

				assertDrawn(t, d.app, tt.texts...)
			})
		}
	})
}

// The cursor follows "(y/n)" and can wrap onto a row of its own.
func TestApp_View_GivenAnyAddressLength_ShouldShowTheAnswerKeys(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for length := 40; length <= 160; length++ {
			addresses := confirmAddresses(2, strings.Repeat("n", length))
			d := newPromptApp(t, standalone, "d", addresses, 80, 8)

			if view := ansi.Strip(d.app.View()); !strings.Contains(view, "(y/n)") {
				t.Errorf("with %d extra cells the view should show (y/n):\n%s", length, view)
			}
		}
	})
}

// Below the chrome plus three rows the view is taller than the terminal, so the
// prompt has to be its bottom rows.
func TestApp_View_GivenATerminalShorterThanTheChrome_ShouldEndWithThePrompt(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		rows := 3 + 2 + 1 + 3 // header, borders, content, prompt
		if standalone {
			rows = 1 + 2 + 1 + 3 // header, blank rows, content, prompt
		}
		for _, height := range []int{1, 4, 6} {
			d := newPromptApp(t, standalone, "d", confirmAddresses(50, "r"), 80, height)

			lines := strings.Split(ansi.Strip(d.app.View()), "\n")
			if len(lines) != rows {
				t.Errorf("height %d: view is %d rows, want %d:\n%s", height, len(lines), rows, strings.Join(lines, "\n"))
			}
			for i, want := range []string{"Remove 50 resources from state?", "…", "(y/n)"} {
				if got := lines[len(lines)-3+i]; !strings.Contains(got, want) {
					t.Errorf("height %d: bottom row %d = %q, want %q", height, i, got, want)
				}
			}
		}
	})
}

func TestApp_View_GivenAPromptAndACommandError_ShouldShowBoth(t *testing.T) {
	wrapped := "Plan is running — press :q! to force-quit (blocked: " + strings.Repeat("terraform holds the state lock, ", 3) + "end)"
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for _, height := range []int{24, 12} {
			t.Run(fmt.Sprint(height), func(t *testing.T) {
				d := newPromptApp(t, standalone, "d", confirmAddresses(50, "r"), 80, height)
				d.app.commandError = wrapped

				assertDrawn(t, d.app, "Plan is running", "end)", "Remove 50 resources from state?", "(y/n)")
			})
		}
	})
}

// A content height of zero is no limit to lipgloss, so a status bar of several
// rows must not take the content's last one.
func TestApp_View_GivenAWrappedCommandErrorOnAShortTerminal_ShouldKeepTheContentClipped(t *testing.T) {
	const errorRows = 2
	forEachLayout(t, func(t *testing.T, standalone bool) {
		want := 3 + 2 + 1 + errorRows // header, borders, content, error
		if standalone {
			want = 7
		}
		d, _ := newListApp(t, stateView, standalone)
		d.send(tea.WindowSizeMsg{Width: 40, Height: 7})
		d.app.commandError = "Plan is running — press :q! to force-quit (blocked: quit)"

		view := ansi.Strip(d.app.View())

		if got := lipgloss.Height(view); got != want {
			t.Errorf("view is %d rows, want %d:\n%s", got, want, view)
		}
		if !strings.Contains(view, "Plan is running") {
			t.Errorf("view should show the error:\n%s", view)
		}
	})
}

func TestApp_View_GivenAnElidedPrompt_ShouldAlignTheElisionWithTheQuestion(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		d := newPromptApp(t, standalone, "d", confirmAddresses(50, "r"), 80, 12)

		var question, elision string
		for _, line := range strings.Split(ansi.Strip(d.app.View()), "\n") {
			switch {
			case strings.Contains(line, "Remove 50 resources"):
				question = line
			case strings.TrimSpace(line) == "…":
				elision = line
			}
		}

		if got, want := strings.Index(elision, "…"), strings.Index(question, "Remove"); got != want {
			t.Errorf("… is in column %d, want %d as the question", got, want)
		}
		if got := lipgloss.Width(elision); got != 80 {
			t.Errorf("the … row is %d cells wide, want 80 as the other prompt rows", got)
		}
	})
}
