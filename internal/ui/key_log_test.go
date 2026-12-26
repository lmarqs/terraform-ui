package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// debugLog turns debug logging on and returns a reader of what it holds.
func debugLog(t *testing.T) func() string {
	t.Helper()
	dir := t.TempDir()
	logging.Init(true, "test", "", "", dir)
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })
	return func() string {
		content, err := os.ReadFile(filepath.Join(dir, "session.log"))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
}

type mockFilteringPlugin struct{ mockPlugin }

func (*mockFilteringPlugin) Filtering() bool { return true }

func TestApp_HandleKey_WhenTheUserEntersText_ShouldKeepItOutOfTheLog(t *testing.T) {
	stackWith := func(frame string) *sdk.Stack {
		stack := sdk.NewStack()
		stack.Push(&mockFrame{id: "list"})
		stack.Push(&mockFrame{id: frame})
		return stack
	}
	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("7")}
	for _, tc := range []struct {
		name  string
		setup func(*App)
		msg   tea.KeyMsg
	}{
		{"overlay", func(a *App) { a.activeOverlay = &mockOverlay{id: "overlay"} }, key},
		{"prompt", func(a *App) { a.input.open(sdk.InputText("ID:", "", nil)) }, key},
		{"command line", func(a *App) { a.commandMode = true }, key},
		{"plugin that captures keys", func(a *App) {
			a.activePlugin = &mockKeyCapturerPlugin{mockPlugin: mockPlugin{id: "console"}, captures: true}
		}, key},
		{"filtering plugin", func(a *App) { a.activePlugin = &mockFilteringPlugin{mockPlugin{id: "output"}} }, key},
		{"filter frame", func(a *App) {
			a.activePlugin = &mockStackablePlugin{mockPlugin: mockPlugin{id: "plan"}, stack: stackWith("filter")}
		}, key},
		{"paste outside any input", func(*App) {}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("7"), Paste: true}},
		{"paste of an old terminal", func(*App) {}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("77")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := debugLog(t)
			app := setupTestApp()
			tc.setup(&app)

			app.Update(tc.msg)

			if strings.Contains(log(), `"key.press"`) {
				t.Errorf("the log holds typed text:\n%s", log())
			}
		})
	}
}

func TestApp_HandleKey_WhenAShortcutIsPressed_ShouldLogIt(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "list"})
	for name, active := range map[string]sdk.Plugin{
		"home":         nil,
		"plugin":       &mockPlugin{id: "plan"},
		"plugin frame": &mockStackablePlugin{mockPlugin: mockPlugin{id: "plan"}, stack: stack},
		"empty stack":  &mockStackablePlugin{mockPlugin: mockPlugin{id: "plan"}, stack: sdk.NewStack()},
	} {
		t.Run(name, func(t *testing.T) {
			log := debugLog(t)
			app := setupTestApp()
			app.activePlugin = active

			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("7")})

			if !strings.Contains(log(), `"msg":"key.press","key":"7"`) {
				t.Errorf("the log misses the shortcut:\n%s", log())
			}
		})
	}
}

// The screen can show what the user typed. A recording holds it as a frame.
func TestApp_HandleKey_WhenCtrlS_ShouldLogTheCaptureWithoutTheScreen(t *testing.T) {
	for name, active := range map[string]sdk.Plugin{
		"plugin":                    &mockPlugin{id: "init", viewOutput: "s3cr3t"},
		"plugin that captures keys": &mockKeyCapturerPlugin{mockPlugin: mockPlugin{id: "init", viewOutput: "s3cr3t"}, captures: true},
	} {
		t.Run(name, func(t *testing.T) {
			log := debugLog(t)
			app := setupTestApp()
			app.width, app.height = 80, 24
			app.activePlugin = active

			app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})

			if !strings.Contains(log(), `"msg":"screen.capture","view":"init"`) || strings.Contains(log(), "s3cr3t") {
				t.Errorf("log = %s, want the capture without the screen", log())
			}
		})
	}
}
