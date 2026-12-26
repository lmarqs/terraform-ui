package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiuntaint "github.com/lmarqs/terraform-ui/plugins/untaint"
)

// stateActionsApp opens State on a session started with the root -target pins and
// records every address that reaches terraform.
type stateActionsApp struct {
	app    App
	passed []string
	refuse string
}

func openStateWithPins(t *testing.T, pins ...string) *stateActionsApp {
	t.Helper()
	return openStateListing(t, tea.WindowSizeMsg{Width: 120, Height: 40}, []string{
		`module.app["blue"].terraform_data.web[0]`,
		`module.app["blue"].terraform_data.web[1]`,
		"terraform_data.unrelated",
		"terraform_data.other",
	}, pins...)
}

func openStateListing(t *testing.T, size tea.WindowSizeMsg, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	record := func(_ context.Context, address string) error {
		s.passed = append(s.passed, address)
		if address == s.refuse {
			return errors.New("refused by terraform")
		}
		return nil
	}
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			resources := make([]sdk.Resource, len(listed))
			for i, address := range listed {
				resources[i].Address = address
			}
			return resources, nil
		},
		StateRmFn: record,
		TaintFn:   record,
		UntaintFn: record,
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.RegisterFactory("untaint", tfuiuntaint.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: pins}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(size)
	s.send(sdk.NavigateMsg{PluginID: "state"})
	return s
}

func (s *stateActionsApp) send(msg tea.Msg) {
	model, cmd := s.app.Update(msg)
	s.app = model.(App)
	drainPolicyAppCommand(&s.app, cmd)
}

func (s *stateActionsApp) press(keys string) {
	for _, k := range keys {
		s.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
	}
}

func TestStatePalette_GivenAPinWithoutInstanceKey_ShouldActOnExactlyWhatItConfirms(t *testing.T) {
	want := []string{
		`module.app["blue"].terraform_data.web[0]`,
		`module.app["blue"].terraform_data.web[1]`,
		"terraform_data.unrelated",
	}
	for _, tc := range []struct{ key, question string }{
		{"d", "Remove 3 resources from state?"},
		{"t", "Taint 3 resources?"},
		{"T", "Untaint 3 resources?"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			s := openStateWithPins(t, `module.app["blue"].terraform_data.web`, "terraform_data.unrelated")

			for _, line := range strings.Split(s.app.View(), "\n") {
				listed := strings.Contains(line, "terraform_data.")
				if unpinned := strings.Contains(line, "terraform_data.other"); listed && strings.Contains(line, "[*]") == unpinned {
					t.Errorf("row marker does not say what the palette acts on: %q", line)
				}
			}
			s.press("!" + tc.key)

			confirm := s.app.View()
			for _, part := range append([]string{tc.question}, want...) {
				if !strings.Contains(confirm, part) {
					t.Errorf("confirmation lacks %q:\n%s", part, confirm)
				}
			}
			if len(s.passed) != 0 {
				t.Fatalf("passed to terraform before the confirmation: %q", s.passed)
			}
			s.press("y")

			if !slices.Equal(s.passed, want) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, want)
			}
		})
	}
}

// terraform reads each of these operands as a whole resource, so state rm would
// remove instances the confirmation never named.
func TestStatePaletteDelete_GivenAnUnlistedPinThatCanRemoveSeveral_ShouldNeverPassIt(t *testing.T) {
	for _, pin := range []string{
		"terraform_data.gone",
		"terraform_data . other",
		"terraform_data.other #[0]",
		"module.app[0]",
	} {
		t.Run(pin, func(t *testing.T) {
			s := openStateWithPins(t, pin)
			s.press("!d")
			if view := s.app.View(); !strings.Contains(view, "matches no listed resource") || !strings.Contains(view, pin) {
				t.Errorf("view does not say why %q was not removed:\n%s", pin, view)
			}
			s.press("y")
			if len(s.passed) != 0 {
				t.Errorf("passed to terraform = %q, want nothing", s.passed)
			}

			s = openStateWithPins(t, pin, "terraform_data.unrelated")
			s.press("!d")
			view := s.app.View()
			for _, part := range []string{"Remove terraform_data.unrelated from state?", "Not removed, matches no listed resource: " + pin} {
				if !strings.Contains(view, part) {
					t.Errorf("confirmation lacks %q:\n%s", part, view)
				}
			}
			s.press("y")
			if want := []string{"terraform_data.unrelated"}; !slices.Equal(s.passed, want) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, want)
			}
		})
	}
}

// An unlisted single instance cannot remove more than its name, so terraform
// still gets to answer for it.
func TestStatePaletteDelete_GivenAnUnlistedInstance_ShouldPassItToTerraform(t *testing.T) {
	for _, pin := range []string{
		"terraform_data.gone[0]",
		`module.app["a b"].module.x[1].data.aws_ami.gone["say \"hi\""]`,
	} {
		s := openStateWithPins(t, pin)
		s.press("!dy")
		if want := []string{pin}; !slices.Equal(s.passed, want) {
			t.Errorf("passed to terraform = %q, want %q", s.passed, want)
		}
	}
}

func TestStateList_GivenAToggleOnARowAPinWithoutInstanceKeySelects_ShouldDropThatPin(t *testing.T) {
	s := openStateWithPins(t, `module.app["blue"].terraform_data.web`, "terraform_data.unrelated")

	s.press(" ")

	if got, want := s.app.holder.current.Pins, (sdk.Pins{"terraform_data.unrelated"}); !slices.Equal(got, want) {
		t.Errorf("pins after the toggle = %q, want %q", got, want)
	}
}
