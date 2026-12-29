package sdk_test

import (
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestContextPins_ShouldReadTheContextAndAskTheAppToChangeIt(t *testing.T) {
	h := sdktest.NewDeps(&sdktest.MockService{})
	base := sdk.NewPluginBase("p", "P", "")
	base.InitBase(h.Deps)
	pins := base.ContextPins()
	h.Ctx = h.Ctx.WithPins(sdk.Pins{"a", "b"})

	if got := pins.Pinned(); !slices.Equal(got, sdk.Pins{"a", "b"}) {
		t.Errorf("Pinned() = %v, want the pins of the current Context", got)
	}
	if msg, ok := pins.Toggle("a", "c")().(sdk.PinToggleRequestMsg); !ok || !slices.Equal(msg.Addresses, []string{"a", "c"}) {
		t.Errorf("Toggle() asks for %+v, want a toggle of both", msg)
	}
	if _, ok := pins.Clear()().(sdk.PinClearRequestMsg); !ok {
		t.Error("Clear() does not ask the App to clear the pins")
	}
}

func TestOwnPins_ShouldChangeAtOnceAndSaySo(t *testing.T) {
	var seen []sdk.Pins
	var pins *sdk.OwnPins
	pins = sdk.NewOwnPins(func() { seen = append(seen, pins.Pinned()) })

	for _, cmd := range []tea.Cmd{pins.Toggle("a"), pins.Toggle("a", "b"), pins.Toggle("a"), pins.Clear()} {
		if cmd != nil {
			t.Error("want no command: nobody else has to change these pins")
		}
	}

	want := []sdk.Pins{{"a"}, {"a", "b"}, {"b"}, nil}
	if !slices.EqualFunc(seen, want, func(a, b sdk.Pins) bool { return slices.Equal(a, b) }) {
		t.Errorf("pins after each change = %v, want %v", seen, want)
	}
}
