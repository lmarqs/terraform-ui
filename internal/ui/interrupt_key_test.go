package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestHandleKey_GivenSomethingTakesText_WhenCtrlCPressed_ShouldQuit(t *testing.T) {
	answered := func(string) tea.Cmd { t.Error("ctrl+c answered the prompt"); return nil }
	for name, open := range map[string]func(*App){
		"confirmation": func(a *App) { a.input.open(sdk.InputConfirm("Remove?", nil)) },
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
