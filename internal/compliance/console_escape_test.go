package compliance

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/console"
)

// The App broadcasts results to every plugin, so a cancelled evaluation's
// result still reaches Console after the user left and came back.
func TestConsole_WhenEscapePressedDuringEvaluation_ShouldCancelLeaveAndDropTheLateResult(t *testing.T) {
	evaluating := make(chan context.Context, 1)
	svc := &sdktest.MockService{ConsoleFn: func(ctx context.Context, expression string) (string, error) {
		if expression == "2" {
			return "second", nil
		}
		evaluating <- ctx
		<-ctx.Done()
		return "late", nil
	}}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("console", console.New, plugin.PluginMeta{Keybinding: "~", MenuVisible: true})
	registry.Build(svc, nil)
	app := ui.NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	macro.NewDriver(app, 100, 24).Init()
	send := func(msg tea.Msg) tea.Cmd {
		model, cmd := app.Update(msg)
		app = model.(ui.App)
		return cmd
	}
	typed := func(text string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)} }
	enter, escape := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEsc}

	send(typed("~"))
	send(typed("1"))
	first := send(enter)
	late := make(chan tea.Msg, 1)
	go func() { late <- first() }()
	ctx := <-evaluating

	leave := send(escape)
	if leave == nil {
		t.Fatal("escape during an evaluation did nothing")
	}
	send(leave())

	if app.ActivePlugin() != nil {
		t.Errorf("active plugin = %q, want home", app.ActivePlugin().ID())
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("escape did not cancel the evaluation")
	}

	send(typed("~"))
	send(typed("2"))
	second := send(enter)
	send(<-late)

	repl := app.ActivePlugin().(*console.Plugin)
	if repl.HistoryLen() != 0 || repl.Status() != console.StatusEvaluating {
		t.Fatalf("history = %v, status = %v; the late result reached the new session", repl.History(), repl.Status())
	}
	send(second())
	if _, result, _ := repl.HistoryEntry(0); repl.HistoryLen() != 1 || result != "second" {
		t.Errorf("history = %v, want only the second evaluation", repl.History())
	}
}
