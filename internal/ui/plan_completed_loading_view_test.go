package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiblastradius "github.com/lmarqs/terraform-ui/plugins/blastradius"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
)

// newReassessmentApp opens pluginID on a reviewed plan that changes prunedPin,
// which is pinned, and returns the App and the view's unanswered policy-only request.
func newReassessmentApp(t *testing.T, pluginID string) (App, tea.Cmd) {
	t.Helper()
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("risk", tfuirisk.New, plugin.PluginMeta{})
	registry.RegisterFactory("blastradius", tfuiblastradius.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	app.Init()
	deliver(&app, sdk.PinToggleRequestMsg{Addresses: []string{prunedPin}})
	// On home the completion would clear the pin.
	active, _ := registry.ByID(pluginID)
	app.show(active)
	deliver(&app, sdk.PlanCompletedEvent{Context: app.holder.current, Request: issueRun(&app), Summary: reviewedPlanOf("earlier-plan", prunedPin, "aws_db_instance.database")})
	model, request := app.Update(sdk.NavigateMsg{PluginID: pluginID})
	app = model.(App)
	if !app.holder.current.Pins.Contains(prunedPin) {
		t.Fatal("setup: the reviewed plan unpinned an address it changes")
	}
	if busy := app.ActivePlugin().(sdk.Busy).Busy(); statusOf(t, app) != sdk.StatusLoading || busy {
		t.Fatalf("setup: status=%v busy=%v, want a pending policy-only assessment", statusOf(t, app), busy)
	}
	return app, request
}

func reviewedPlanOf(planID string, addresses ...string) *sdk.PlanSummary {
	summary := reviewedRiskSummary()
	summary.PolicyEvidence.PlanID = planID
	for _, address := range addresses {
		summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionDelete})
	}
	return summary
}

// The completed plan's own unpin resets the views before the completion reaches
// them, so a view that was loading must not be left on its idle prompt.
func TestPlanCompletedEvent_GivenLoadingViewAndPrunedPin_ShouldAssessTheCompletedPlan(t *testing.T) {
	for _, tc := range []struct{ pluginID, want string }{
		{"risk", "Total: 1 changes"},
		{"blastradius", "1 total change(s)"},
	} {
		t.Run(tc.pluginID, func(t *testing.T) {
			app, earlier := newReassessmentApp(t, tc.pluginID)

			model, completed := app.Update(sdk.PlanCompletedEvent{Context: app.holder.current, Request: issueRun(&app), Summary: reviewedPlanOf("completed-plan", "aws_db_instance.database")})
			app = model.(App)

			if app.holder.current.Pins.HasAny() {
				t.Fatalf("pins = %v, want the address the plan no longer changes unpinned", app.holder.current.Pins)
			}
			view := func() string { return ansi.Strip(app.ActivePlugin().View(120, 40)) }
			if busy := app.ActivePlugin().(sdk.Busy).Busy(); statusOf(t, app) != sdk.StatusLoading || busy {
				t.Fatalf("status=%v busy=%v view=%q; want a policy-only assessment of the completed plan", statusOf(t, app), busy, view())
			}
			deliver(&app, riskResult(t, earlier))
			if statusOf(t, app) != sdk.StatusLoading {
				t.Fatalf("the earlier plan's late result settled the view: %q", view())
			}
			drainPolicyAppCommand(&app, completed)
			if statusOf(t, app) != sdk.StatusDone || !strings.Contains(view(), tc.want) {
				t.Fatalf("status=%v view=%q; want the completed plan's assessment with %q", statusOf(t, app), view(), tc.want)
			}
		})
	}
}

func TestPinToggle_GivenLoadingView_ShouldResetItToIdle(t *testing.T) {
	for _, pluginID := range []string{"risk", "blastradius"} {
		t.Run(pluginID, func(t *testing.T) {
			app, _ := newReassessmentApp(t, pluginID)

			deliver(&app, sdk.PinToggleRequestMsg{Addresses: []string{prunedPin}})

			if statusOf(t, app) != sdk.StatusIdle {
				t.Fatalf("status = %v, want idle after the user's own pin change", statusOf(t, app))
			}
		})
	}
}
