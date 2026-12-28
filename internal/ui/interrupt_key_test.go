package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestHandleKey_GivenSomethingTakesText_WhenCtrlCPressed_ShouldQuit(t *testing.T) {
	answered := func(string) tea.Cmd { t.Error("ctrl+c answered the prompt"); return nil }
	confirmed := func() tea.Cmd { return answered("y") }
	for name, open := range map[string]func(*App){
		"confirmation": func(a *App) { a.input.open(sdk.InputConfirm("Remove?", confirmed)) },
		"text prompt":  func(a *App) { a.input.open(sdk.InputText("ID:", "i-1", answered)) },
		"command bar":  func(a *App) { a.commandMode = true },
		"overlay":      func(a *App) { a.activeOverlay = &mockOverlay{id: "overlay"} },
	} {
		t.Run(name, func(t *testing.T) {
			app := setupTestApp()
			open(&app)

			_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})

			if !quits(cmd) {
				t.Error("ctrl+c did not quit")
			}
		})
	}
}

// launch runs cmd and what it batches in the background, as the program does while
// the test goes on pressing keys.
func launch(cmd tea.Cmd) {
	go func() {
		if batch, ok := cmd().(tea.BatchMsg); ok {
			for _, sub := range batch {
				launch(sub)
			}
		}
	}()
}

var terraformLogs = map[string]func(d *appDriver) tea.Cmd{
	"plan": func(d *appDriver) tea.Cmd { return d.send(sdk.NavigateMsg{PluginID: "plan"}) },
	"apply": func(d *appDriver) tea.Cmd {
		d.visit("plan")
		return d.follow(d.key('A'))
	},
	"init": func(d *appDriver) tea.Cmd {
		d.send(sdk.NavigateMsg{PluginID: "init"})
		return d.press(tea.KeyEnter)
	},
}

// newRunningLog returns an App on the log of a terraform run that lasts until its
// context is cancelled, and that context.
func newRunningLog(t *testing.T, id string) (*appDriver, context.Context) {
	t.Helper()
	started := make(chan context.Context, 1)
	run := func(ctx context.Context) error {
		started <- ctx
		<-ctx.Done()
		return ctx.Err()
	}
	d := newRoutedApp(t, &sdktest.MockService{
		PlanFn: func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			if id == "apply" {
				return changes(web), nil
			}
			return nil, run(ctx)
		},
		ApplyFn: func(ctx context.Context, _ sdk.ApplyOptions) error { return run(ctx) },
		InitFn:  func(ctx context.Context, _ sdk.InitOptions) error { return run(ctx) },
	}, "")
	d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault))
	launch(terraformLogs[id](d))
	return d, <-started
}

const stoppingQuestion = "Terraform is still stopping. Quit tfui?"

func TestHandleKey_GivenARunningLog_WhenCtrlCPressed_ShouldInterruptTerraformThenAsk(t *testing.T) {
	answers := map[string]struct {
		key   tea.KeyMsg
		quits bool
	}{
		"y":      {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}, true},
		"ctrl+c": {tea.KeyMsg{Type: tea.KeyCtrlC}, true},
		"n":      {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")}, false},
	}
	for id := range terraformLogs {
		for name, answer := range answers {
			t.Run(id+"/"+name, func(t *testing.T) {
				d, run := newRunningLog(t, id)
				if run.Err() != nil {
					t.Fatal("the run started cancelled")
				}

				if quits(d.press(tea.KeyCtrlC)) {
					t.Fatal("the first ctrl+c quit")
				}
				if run.Err() == nil {
					t.Fatal("the first ctrl+c did not cancel terraform")
				}
				if screen := d.screen(); !strings.Contains(screen, "^c quit") {
					t.Errorf("want ^c quit offered:\n%s", screen)
				}
				if quits(d.press(tea.KeyCtrlC)) {
					t.Fatal("the second ctrl+c quit without asking")
				}
				for _, line := range []string{stoppingQuestion, "tfui then waits for terraform; Ctrl+C there forces the exit",
					"and may leave infrastructure in a partial state."} {
					if screen := d.screen(); !strings.Contains(screen, line) {
						t.Fatalf("the question lacks %q:\n%s", line, screen)
					}
				}

				if got := quits(d.send(answer.key)); got != answer.quits {
					t.Fatalf("%s quit = %t, want %t", name, got, answer.quits)
				}
				if screen := d.screen(); !answer.quits && (strings.Contains(screen, stoppingQuestion) || !strings.Contains(screen, "terraform "+id+"...")) {
					t.Errorf("want the log back:\n%s", screen)
				}
			})
		}
	}
}

func TestHandleKey_GivenTheCommandBarOverARunningLog_WhenCtrlCPressed_ShouldQuit(t *testing.T) {
	d, run := newRunningLog(t, "plan")
	d.key(':')

	if !quits(d.press(tea.KeyCtrlC)) {
		t.Error("ctrl+c did not quit")
	}
	if run.Err() != nil {
		t.Error("ctrl+c reached the log")
	}
}

func TestHandleKey_GivenAFinishedLogReopened_WhenCtrlCPressed_ShouldQuit(t *testing.T) {
	s := newPlanLogApp(t)
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	s.press("l")

	d := &appDriver{s.app}

	if !quits(d.press(tea.KeyCtrlC)) {
		t.Errorf("ctrl+c did not quit:\n%s", d.screen())
	}
}

func TestRequireIdle_GivenABusyPlugin_WhenRefusing_ShouldNameAKeyThatWorks(t *testing.T) {
	for name, tc := range map[string]struct {
		standalone *StandaloneConfig
		want       string
	}{
		"full TUI":   {nil, "plan is running — press :q! to force-quit (blocked: quit)"},
		"standalone": {&StandaloneConfig{PluginID: "plan"}, "plan is running — press ctrl+c to stop it (blocked: quit)"},
	} {
		t.Run(name, func(t *testing.T) {
			app := setupTestAppWithBusyPlugin(true)
			app.standalone = tc.standalone

			app.requireIdle("quit")

			if app.commandError != tc.want {
				t.Errorf("commandError = %q, want %q", app.commandError, tc.want)
			}
		})
	}
}
