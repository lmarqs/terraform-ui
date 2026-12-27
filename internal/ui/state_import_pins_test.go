package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

const importedAddress = "aws_instance.web"

// openStateWithPinnedRow lists one resource, pins it, and holds back the
// completion of a plan that does not change it, which prunes the pin.
func openStateWithPinnedRow(t *testing.T) (*stateActionsApp, tea.Cmd) {
	t.Helper()
	s := &stateActionsApp{}
	svc := &sdktest.MockService{
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: importedAddress}}, nil
		},
		ImportFn: func(_ context.Context, address, _ string) error {
			s.passed = append(s.passed, address)
			return nil
		},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("import", tfuiimport.New, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: "state"})
	s.press(" ")
	return s, openWithHeldCompletion(t, s, "state")
}

func (s *stateActionsApp) submitImport() {
	s.send(tea.KeyMsg{Type: tea.KeyEnter})
	s.press("i-1")
	s.send(tea.KeyMsg{Type: tea.KeyEnter})
}

const importQuestion = "Import i-1 as " + importedAddress + "?"

func TestImportQuestion_WhenAPlanCompletionPrunesThePin(t *testing.T) {
	t.Run("from the palette, the open question closes", func(t *testing.T) {
		s, completion := openStateWithPinnedRow(t)
		s.press("!n")
		s.submitImport()
		if view := s.screen(); !strings.Contains(view, importQuestion) {
			t.Fatalf("no question on the screen:\n%s", view)
		}

		drainPolicyAppCommand(&s.app, completion)

		assertQuestionClosedByPins(t, s)
	})
	t.Run("from the palette, no question opens after the prompts", func(t *testing.T) {
		s, completion := openStateWithPinnedRow(t)
		s.press("!n")

		drainPolicyAppCommand(&s.app, completion)

		if view := s.screen(); !strings.Contains(view, "Resource address: "+importedAddress) {
			t.Fatalf("the text prompt did not stay open:\n%s", view)
		}
		s.submitImport()
		assertQuestionClosedByPins(t, s)
	})
	t.Run("from the row, the question stays open", func(t *testing.T) {
		s, completion := openStateWithPinnedRow(t)
		s.press("n")
		s.submitImport()

		drainPolicyAppCommand(&s.app, completion)

		if view := s.screen(); !strings.Contains(view, importQuestion) || strings.Contains(view, pinsChangedLine) {
			t.Fatalf("want the question still open:\n%s", view)
		}
		s.press("y")
		if want := []string{importedAddress}; !slices.Equal(s.passed, want) {
			t.Errorf("imported = %q, want %q", s.passed, want)
		}
	})
}
