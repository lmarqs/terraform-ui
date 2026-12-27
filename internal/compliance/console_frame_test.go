package compliance

import (
	"context"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/console"
)

var (
	consoleStyle   = regexp.MustCompile("\x1b\\[[0-9;]*m")
	consoleControl = regexp.MustCompile("[\\x00-\\x1f\\x7f\u0080-\u009f]")
)

// terraform prints a string with a line break as a heredoc, control characters
// included, so any of them can reach the screen.
func TestConsole_WhenOutputCouldBreakTheFrame_ShouldKeepTheFrameTheEndAndThePrompt(t *testing.T) {
	const width, height = 100, 14
	heredoc := func(body string) string { return "<<EOT\n" + body + "TAILMARK\nENDMARK\n\nEOT\n" }
	tests := []struct {
		name       string
		expression string
		output     string
		want       []string
	}{
		{"tabs", "x", heredoc(strings.Repeat("a\t", 300)), []string{"TAILMARK", "ENDMARK", "> █"}},
		{"carriage returns", "x", heredoc(strings.Repeat("one\r", 200)), []string{"TAILMARK", "ENDMARK", "> █"}},
		{"Windows line endings", "x", "<<EOT\r\nTAILMARK\r\nENDMARK\r\nEOT", []string{"TAILMARK ", "ENDMARK ", "> █"}},
		{"cursor movement", "x", heredoc("\x1b[2J\x1b[5A\x1b[31m\x1b]0;title\a"), []string{"␛[2J␛[5A␛[31m␛]0;title␇", "TAILMARK", "ENDMARK", "> █"}},
		{"wide characters", "x", heredoc(strings.Repeat("界", 301)), []string{"TAILMARK", "ENDMARK", "> █"}},
		{"no output", "x", "", []string{"> x", "> █"}},
		{"a long expression", strings.Repeat("a", 150) + "+LAST", "1", []string{"+LAST", "> █"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{ConsoleFn: func(context.Context, string) (string, error) { return tt.output, nil }}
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
			show := func(when string, wants ...string) {
				t.Helper()
				view := consoleStyle.ReplaceAllString(app.View(), "")
				rows := strings.Split(view, "\n")
				if len(rows) != height {
					t.Errorf("%s: %d rows, want %d", when, len(rows), height)
				}
				for _, row := range rows {
					if w := ansi.StringWidth(row); w > width || consoleControl.MatchString(row) {
						t.Errorf("%s: the row %q is %d cells wide, or holds a control character", when, row, w)
					}
				}
				for _, want := range wants {
					if !strings.Contains(view, want) {
						t.Errorf("%s: %q is not on screen:\n%s", when, want, view)
					}
				}
			}
			send(tea.WindowSizeMsg{Width: width, Height: height})
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("~")})
			for _, r := range tt.expression {
				send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
			show("typed", tt.expression[max(0, len(tt.expression)-5):]+"█")

			send(send(tea.KeyMsg{Type: tea.KeyEnter})())
			show("result", tt.want...)
			send(tea.KeyMsg{Type: tea.KeyPgUp})
			show("paged up", "> █")
			for range 150 {
				send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
			}
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Z")})
			show("typed past the edge", "bbbZ█")
		})
	}
}
