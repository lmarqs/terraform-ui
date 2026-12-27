package compliance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/console"
)

const (
	consoleLockHeading = "Error: Error acquiring the state lock"
	consoleLockID      = "46e90ede-3c9a-4502-5874-5973a823de59"
	// consoleLockError is what terraform 1.14.9 prints, as the exec service wraps it.
	consoleLockError = `terraform console:
` + consoleLockHeading + `

Error message: resource temporarily unavailable
Lock Info:
  ID:        ` + consoleLockID + `
  Path:      terraform.tfstate
  Operation: OperationTypeInvalid
  Who:       user@host
  Version:   1.14.9
  Created:   2026-01-02 03:04:05.678901234 +0000 UTC
  Info:` + "      " + `


Terraform acquires a state lock to protect the state from being written
by multiple users at the same time. Please resolve the issue above and try
again. For most commands, you can disable locking with the "-lock=false"
flag, but this is not recommended.`
	consoleLockLastLine = "flag, but this is not recommended."
)

func TestConsole_WhenTheStateIsLocked_ShouldShowTheHeadingReachTheRestAndKeepThePrompt(t *testing.T) {
	for _, height := range []int{20, 16} {
		t.Run(fmt.Sprintf("100x%d", height), func(t *testing.T) {
			svc := &sdktest.MockService{ConsoleFn: func(_ context.Context, expression string) (string, error) {
				if expression == "2" {
					return "recovered", nil
				}
				return "", errors.New(consoleLockError)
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
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			show := func(when string, wants ...string) {
				t.Helper()
				view := app.View()
				if rows := strings.Count(view, "\n") + 1; rows > height {
					t.Errorf("%s: %d rows, want at most %d", when, rows, height)
				}
				for _, want := range append(wants, "█", "PgUp/PgDn") {
					if !strings.Contains(view, want) {
						t.Errorf("%s: %q is not on screen:\n%s", when, want, view)
					}
				}
			}
			send(tea.WindowSizeMsg{Width: 100, Height: height})
			send(typed("~"))
			// Earlier output must not push the diagnostic away.
			send(typed("2"))
			send(send(enter)())
			send(typed("1"))
			send(send(enter)())

			show("at once", consoleLockHeading, consoleLockID)

			for range 4 {
				send(tea.KeyMsg{Type: tea.KeyPgDown})
			}
			show("paged to the end", consoleLockLastLine)
			for range 4 {
				send(tea.KeyMsg{Type: tea.KeyPgUp})
			}
			show("paged to the start", "recovered")

			send(typed("2"))
			show("typing", "> 2█")
			send(send(enter)())
			show("next result", "recovered")
			if strings.Contains(app.View(), consoleLockHeading) {
				t.Errorf("the next result did not scroll into view:\n%s", app.View())
			}
		})
	}
}
