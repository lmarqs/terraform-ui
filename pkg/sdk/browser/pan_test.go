package browser

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// panSteps are pressed in turn; want starts the text on screen.
var panSteps = []struct {
	name string
	key  tea.KeyType
	want string
}{
	{"left at the start", tea.KeyLeft, "01234"},
	{"right", tea.KeyRight, "abcde"},
	{"right again", tea.KeyRight, "klmno"},
	{"left", tea.KeyLeft, "abcde"},
	{"wrap", tea.KeyCtrlW, "01234"},
	{"right while wrapped", tea.KeyRight, "01234"},
	{"left while wrapped", tea.KeyLeft, "01234"},
	{"unwrap", tea.KeyCtrlW, "01234"},
}

func assertPans(t *testing.T, panel *ui.ContentPanel, press func(tea.KeyMsg) (tea.Cmd, bool)) {
	t.Helper()
	text := ui.RenderParams{Rows: []string{"0123456789abcdefghijklmnopqrstuvwxyz"}, Width: 10, Height: 1, TotalItems: 1}
	for _, step := range panSteps {
		if _, handled := press(tea.KeyMsg{Type: step.key}); !handled {
			t.Errorf("%s: the key is not handled", step.name)
		}
		if got := panel.Render(text); !strings.HasPrefix(got, step.want) {
			t.Errorf("%s: the screen shows %q, want it to start with %q", step.name, got, step.want)
		}
	}
}

func TestHandleKey_GivenPanKeys_ShouldPanTheListOnlyWhileItDoesNotWrap(t *testing.T) {
	b := New(Options[string]{})

	assertPans(t, b.panel, b.HandleKey)
}

func TestOpenFilter_GivenPanKeys_ShouldPanTheListOnlyWhileItDoesNotWrap(t *testing.T) {
	b := New(Options[string]{Stack: sdk.NewStack()})
	b.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})

	assertPans(t, b.panel, func(key tea.KeyMsg) (tea.Cmd, bool) {
		return b.Stack.Update(key), b.Filtering() && b.Filter() == ""
	})
}

func TestDetailHandleKey_GivenPanKeys_ShouldPanTheTextOnlyWhileItDoesNotWrap(t *testing.T) {
	d := NewDetail(&sdk.PluginBase{}, sdk.NewOwnPins(func() {}))

	assertPans(t, d.panel, d.HandleKey)
}
