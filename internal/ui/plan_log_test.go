package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// newPlanLogApp is a session whose plan writes five log lines before it returns.
func newPlanLogApp(t *testing.T) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
			for i := 1; i <= 5; i++ {
				_, _ = fmt.Fprintf(opts.Writer, "line %d\n", i)
			}
			return &sdk.PlanSummary{ToUpdate: 1, Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "terraform_data.web"}, Action: sdk.ActionUpdate},
			}}, nil
		},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	return s
}

// start sends msg and returns the command it leads to, so a test picks when it runs.
func (s *stateActionsApp) start(msg tea.Msg) tea.Cmd {
	model, cmd := s.app.Update(msg)
	s.app = model.(App)
	return cmd
}

func assertWholePlanLog(t *testing.T, s *stateActionsApp) {
	t.Helper()
	s.press("l")
	log := s.screen()
	for _, part := range []string{"line 1", "line 5", "Esc back"} {
		if !strings.Contains(log, part) {
			t.Errorf("log lacks %q:\n%s", part, log)
		}
	}
	if strings.Contains(log, "^c cancel") {
		t.Errorf("log still looks like a running one:\n%s", log)
	}
	s.send(tea.KeyMsg{Type: tea.KeyEsc})
	if view := s.screen(); !strings.Contains(view, "terraform_data.web") {
		t.Errorf("Esc did not return to the change list:\n%s", view)
	}
}

func TestPlanLog_WhenTheResultArrivesBeforeTheLines_ShouldShowThemAll(t *testing.T) {
	s := newPlanLogApp(t)

	s.send(sdk.NavigateMsg{PluginID: "plan"})

	assertWholePlanLog(t, s)
}

func TestPlanLog_WhenTheUserLeavesBeforeTheLines_ShouldShowThemAll(t *testing.T) {
	t.Run("home while the plan runs", func(t *testing.T) {
		s := newPlanLogApp(t)
		run := s.start(sdk.NavigateMsg{PluginID: "plan"})
		s.press("q")

		drainPolicyAppCommand(&s.app, run)

		s.send(sdk.NavigateMsg{PluginID: "plan"})
		assertWholePlanLog(t, s)
	})

	t.Run("another plugin after the result", func(t *testing.T) {
		s := newPlanLogApp(t)
		run, ok := s.start(sdk.NavigateMsg{PluginID: "plan"})().(tea.BatchMsg)
		if !ok {
			t.Fatal("opening Plan did not start a batch")
		}
		result, ok := run[0]().(tfuiplan.PlanResultMsg)
		if !ok {
			t.Fatal("the batch does not start with the plan run")
		}
		s.send(result)
		s.send(sdk.NavigateMsg{PluginID: "state"})

		for _, cmd := range run[1:] {
			drainPolicyAppCommand(&s.app, cmd)
		}

		s.send(sdk.NavigateMsg{PluginID: "plan"})
		assertWholePlanLog(t, s)
	})
}
