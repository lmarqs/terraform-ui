package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
)

// Home takes keys before terraform names the selected workspace, so p can plan with
// the settings of the default one. That plan must end when the workspace is known.
func TestStandalone_GivenAPlanStartedBeforeTheWorkspaceIsKnown_ShouldShowOnlyThePlanOfThatWorkspace(t *testing.T) {
	const early, selected = "aws_s3_bucket.default_workspace", "aws_db_instance.database"
	entries := map[string]struct {
		activate func(sdk.Plugin) tea.Cmd
		shows    string
	}{
		"plan": {func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{}) }, selected},
		"risk": {func(p sdk.Plugin) tea.Cmd { return p.(*tfuirisk.Plugin).Activate(tfuirisk.Input{}) }, "Total: 1 changes"},
	}
	// Each order returns what of the early plan is still to arrive.
	orders := map[string]func(t *testing.T, d *appDriver, run tea.Cmd) []tea.Msg{
		"while the plan runs": func(_ *testing.T, _ *appDriver, run tea.Cmd) []tea.Msg { return results(run) },
		"before its completion arrives": func(t *testing.T, d *appDriver, run tea.Cmd) []tea.Msg {
			var next []tea.Msg
			for _, msg := range results(run) {
				next = append(next, results(d.send(msg))...)
			}
			completion, _ := splitCompletion(t, next)
			return []tea.Msg{completion}
		},
	}
	for entry, tc := range entries {
		for order, finish := range orders {
			t.Run(entry+"/"+order, func(t *testing.T) {
				svc := listService()
				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					return reviewedPlanOf("early", early, "aws_s3_bucket.other"), nil
				}
				d := newRoutedApp(t, svc, entry)
				d.app.standalone.Activate = tc.activate
				run := d.key('p')
				d.expect(t, "plan")
				late := finish(t, d, run)

				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					return reviewedPlanOf("selected", selected), nil
				}
				load := d.send(workspaceLoadedMsg{workspace: sdk.NewWorkspace("staging")})
				d.expect(t, entry)
				d.deliver(late...)

				p, _ := d.app.registry.ByID("plan")
				plan := p.(*tfuiplan.Plugin)
				if plan.Summary() != nil {
					t.Errorf("Plan holds the early plan: %v", plan.Summary().Changes)
				}
				if status := statusOf(t, d.app); status != sdk.StatusLoading {
					t.Errorf("status = %v, want the workspace's own plan still loading", status)
				}
				d.drain(load)
				if screen := d.screen(); strings.Contains(screen, early) || !strings.Contains(screen, tc.shows) {
					t.Errorf("want only the selected workspace's plan, with %q:\n%s", tc.shows, screen)
				}
			})
		}
	}
}
