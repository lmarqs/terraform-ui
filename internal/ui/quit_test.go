package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestQuit_GivenAReadThatEndsAfterCtrlC_ShouldStartNothing(t *testing.T) {
	activated := 0
	verb := memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true,
		standalone: &StandaloneConfig{PluginID: "plan", Activate: func(sdk.Plugin) tea.Cmd { activated++; return nil }}}
	for name, run := range map[string]memberRun{"startup of a verb": verb, "startup": startupCases["lone member"].run} {
		t.Run(name, func(t *testing.T) {
			activated = 0
			m, _ := newStartingApp(t, run)
			before := m.app.holder.current
			read := m.app.holder.reading

			if cmd := m.update(tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
				t.Fatal("ctrl+c did not quit")
			}
			if cmd := m.update(workspaceLoadedMsg{read: read, workspace: "staging"}); cmd != nil || activated != 0 || m.app.holder.current != before {
				t.Errorf("the late reply acted: %d activations", activated)
			}
			if cmd := m.update(tea.QuitMsg{}); cmd != nil || activated != 0 {
				t.Errorf("the quit acted: %d activations", activated)
			}
		})
	}
	t.Run("a pick", func(t *testing.T) {
		m := pickApp(t)
		before := m.app.holder.current
		answer := m.update(sdk.ContextSwitchRequestMsg{Chdir: "good", Closes: "chdir"})()

		m.update(tea.KeyMsg{Type: tea.KeyCtrlC})
		if cmd := m.update(answer); cmd != nil || m.app.holder.current != before {
			t.Error("the late reply switched the Context")
		}
		if cmd := m.update(tea.QuitMsg{}); cmd != nil || m.app.holder.current != before {
			t.Error("the quit switched the Context")
		}
	})
	t.Run("any later message", func(t *testing.T) {
		m := pickApp(t)
		m.send(tea.KeyMsg{Type: tea.KeyCtrlC})
		before := m.app.holder.current
		for _, msg := range []tea.Msg{
			sdk.NavigateMsg{PluginID: "state"}, tea.KeyMsg{Type: tea.KeyEnter}, sdk.PlanInvalidatedEvent{},
			sdk.ContextSwitchRequestMsg{Chdir: "good", Closes: "chdir"},
		} {
			if cmd := m.update(msg); cmd != nil || m.app.holder.current != before {
				t.Errorf("%T acted after the quit", msg)
			}
		}
	})
}
