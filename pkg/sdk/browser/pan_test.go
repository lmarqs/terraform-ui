package browser

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// panSteps reads the panel, since a wrapped view looks the same at any pan.
var panSteps = []struct {
	name string
	key  tea.KeyType
	want int
}{
	{"left at the start", tea.KeyLeft, 0},
	{"right", tea.KeyRight, 10},
	{"right again", tea.KeyRight, 20},
	{"left", tea.KeyLeft, 10},
	{"wrap", tea.KeyCtrlW, 0},
	{"right while wrapped", tea.KeyRight, 0},
	{"left while wrapped", tea.KeyLeft, 0},
	{"unwrap", tea.KeyCtrlW, 0},
}

func assertPans(t *testing.T, panel *ui.ContentPanel, press func(tea.KeyMsg) (tea.Cmd, bool)) {
	t.Helper()
	for _, step := range panSteps {
		if _, handled := press(tea.KeyMsg{Type: step.key}); !handled {
			t.Errorf("%s: the key is not handled", step.name)
		}
		if got := panel.HScroll(); got != step.want {
			t.Errorf("%s: panned %d columns, want %d", step.name, got, step.want)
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
	d := NewDetail(&sdk.PluginBase{})

	assertPans(t, d.panel, d.HandleKey)
}
