package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestQuitQuestion_GivenATerminalTooSmallForIt_WhenYPressed_ShouldAskForALargerOne(t *testing.T) {
	for id := range terraformLogs {
		t.Run(id, func(t *testing.T) {
			d := newAskingAtOneRow(t, id)

			if screen := d.screen(); !strings.Contains(screen, tooSmallForQuestion) {
				t.Errorf("want the request for a larger terminal:\n%s", screen)
			}
			if quits(d.key('y')) {
				t.Fatal("y answered a question that is not on the terminal")
			}

			d.send(tea.WindowSizeMsg{Width: 80, Height: 3})

			for _, line := range []string{stoppingQuestion, "tfui then waits for terraform; Ctrl+C there forces the exit",
				"and may leave infrastructure in a partial state. (y/n)"} {
				if screen := d.screen(); !strings.Contains(screen, line) {
					t.Errorf("the question lacks %q:\n%s", line, screen)
				}
			}
			if !quits(d.key('y')) {
				t.Errorf("y did not quit:\n%s", d.screen())
			}
		})
	}
}

func TestQuitQuestion_GivenATerminalTooSmallForIt_WhenNPressed_ShouldReturnToTheLog(t *testing.T) {
	for id := range terraformLogs {
		t.Run(id, func(t *testing.T) {
			d := newAskingAtOneRow(t, id)

			if quits(d.key('n')) {
				t.Fatal("n quit")
			}
			d.send(tea.WindowSizeMsg{Width: 120, Height: 30})

			if screen := d.screen(); strings.Contains(screen, stoppingQuestion) || !strings.Contains(screen, "terraform "+id+"...") {
				t.Errorf("want the log back:\n%s", screen)
			}
		})
	}
}

// newAskingAtOneRow returns an App that asks about quitting over a running log on
// a terminal of one row.
func newAskingAtOneRow(t *testing.T, id string) *appDriver {
	t.Helper()
	d, _ := newRunningLog(t, id)
	d.press(tea.KeyCtrlC)
	d.press(tea.KeyCtrlC)
	d.send(tea.WindowSizeMsg{Width: 80, Height: 1})
	return d
}
