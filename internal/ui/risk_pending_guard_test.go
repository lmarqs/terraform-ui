package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/riskassess"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiblastradius "github.com/lmarqs/terraform-ui/plugins/blastradius"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// newPendingAssessmentApp opens pluginID with its assessment request issued but
// never answered. retained gives the plugin a reviewed plan first, so the host
// only evaluates policy; without it Risk's request makes the host run terraform plan.
func newPendingAssessmentApp(t *testing.T, pluginID string, retained bool) App {
	t.Helper()
	app, _ := newPendingAssessmentAppWithRequest(t, pluginID, retained)
	return app
}

// newPendingAssessmentAppWithRequest also returns the Cmd that opening pluginID
// produced, which carries its unanswered assessment request.
func newPendingAssessmentAppWithRequest(t *testing.T, pluginID string, retained bool) (App, tea.Cmd) {
	t.Helper()
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("risk", tfuirisk.New, plugin.PluginMeta{})
	registry.RegisterFactory("blastradius", tfuiblastradius.New, plugin.PluginMeta{})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	begin(app)
	if retained {
		model, cmd := app.Update(sdk.PlanCompletedEvent{Context: app.holder.current, Summary: reviewedRiskSummary()})
		app = model.(App)
		drainPolicyAppCommand(&app, cmd)
	}
	model, request := app.Update(sdk.NavigateMsg{PluginID: pluginID})
	app = model.(App)
	if app.ActivePlugin().ID() != pluginID {
		t.Fatalf("setup: active plugin %s, want %s", app.ActivePlugin().ID(), pluginID)
	}
	if ready := app.ActivePlugin().Ready(); ready {
		t.Fatalf("setup: %s is ready, want its assessment request pending", pluginID)
	}
	return app, request
}

// riskResult runs cmd and the Cmds it batches, and returns the assessment
// result among their messages.
func riskResult(t *testing.T, cmd tea.Cmd) riskassess.Result {
	t.Helper()
	if cmd == nil {
		t.Fatal("no assessment request Cmd")
	}
	switch msg := cmd().(type) {
	case riskassess.Result:
		return msg
	case tea.BatchMsg:
		for _, sub := range msg {
			if sub == nil {
				continue
			}
			if result, ok := sub().(riskassess.Result); ok {
				return result
			}
		}
	}
	t.Fatal("Cmd produced no assessment result")
	return riskassess.Result{}
}
