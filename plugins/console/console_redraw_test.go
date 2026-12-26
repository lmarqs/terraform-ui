package console

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func consoleShowing(result string) *Plugin {
	p := newTestPlugin()
	p.Activate()
	p.Update(ReplResultMsg{Expr: "x", Output: result})
	return p
}

// A redraw after a key must not depend on how much output the history holds.
func TestView_WhenRedrawnAfterAKey_ShouldCostTheSameForALargeResult(t *testing.T) {
	keys := map[string][]tea.KeyMsg{
		"typing": {{Type: tea.KeyRunes, Runes: []rune("7")}, {Type: tea.KeyBackspace}},
		"paging": {{Type: tea.KeyPgUp}, {Type: tea.KeyPgDown}},
	}
	for name, pair := range keys {
		t.Run(name, func(t *testing.T) {
			redraws := func(size int) float64 {
				p := consoleShowing(strings.Repeat("a", size))
				p.View(98, 10)
				return testing.AllocsPerRun(5, func() {
					for _, key := range pair {
						p.Update(key)
						p.View(98, 10)
					}
				})
			}

			small, large := redraws(2_500), redraws(25_000)

			if large > small*1.5 {
				t.Errorf("a redraw makes %.0f allocations with 2.5 KB of output and %.0f with 25 KB", small, large)
			}
		})
	}
}

func TestView_WhenTheWidthChanges_ShouldWrapTheHistoryAgain(t *testing.T) {
	p := consoleShowing(strings.Repeat("a", 60) + "END")
	p.View(80, 10)

	view := p.View(30, 10)

	for _, line := range strings.Split(view, "\n") {
		if len([]rune(line)) > 30 {
			t.Errorf("line %q is wider than the screen", line)
		}
	}
	if !strings.Contains(view, "END") {
		t.Errorf("the end of the result is cut off:\n%s", view)
	}
}

func TestView_WhenTheInputIsWiderThanTheScreen_ShouldShowItsEndOnOneRow(t *testing.T) {
	p := newTestPlugin()
	p.Activate()
	p.input = strings.Repeat("a", 60) + "END"

	view := p.View(20, 10)

	if want := "> …" + strings.Repeat("a", 13) + "END█"; view != want {
		t.Errorf("View() = %q, want %q", view, want)
	}
}

func BenchmarkView_LongLine(b *testing.B) {
	result := strings.Repeat("a", 250_000)
	b.Run("first", func(b *testing.B) {
		for b.Loop() {
			consoleShowing(result).View(98, 10)
		}
	})
	b.Run("typing", func(b *testing.B) {
		p := consoleShowing(result)
		p.View(98, 10)
		for b.Loop() {
			p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("7")})
			p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
			p.View(98, 10)
		}
	})
	b.Run("paging", func(b *testing.B) {
		p := consoleShowing(result)
		p.View(98, 10)
		for b.Loop() {
			p.Update(tea.KeyMsg{Type: tea.KeyPgUp})
			p.View(98, 10)
		}
	})
}
