package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// newJSONPlanApp returns the App of `tfui plan -json`, whose nth plan prints nthPlan(n).
func newJSONPlanApp(t *testing.T) (*appDriver, *sdktest.MockService, *tfuiplan.Plugin) {
	t.Helper()
	svc := listService()
	svc.PlanJSONFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
		return changes(web, "aws_s3_bucket.data"), []byte(nthPlan(len(svc.PlanJSONCalls))), nil
	}
	d := newRoutedApp(t, svc, "plan")
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{JSON: true})
	}
	d.deliver(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	plan, _ := d.app.registry.ByID("plan")
	return d, svc, plan.(*tfuiplan.Plugin)
}

func nthPlan(n int) string { return " {\"run\":" + strings.Repeat("1", n) + "}\n" }

func assertJSONPlan(t *testing.T, d *appDriver, svc *sdktest.MockService, plan *tfuiplan.Plugin, runs int) {
	t.Helper()
	d.expect(t, "plan")
	if out, err := plan.Stdout(); err != nil || string(out) != nthPlan(runs) {
		t.Errorf("Stdout() = %q, %v; want the bytes of plan %d %q", out, err, runs, nthPlan(runs))
	}
	if len(svc.PlanJSONCalls) != runs || len(svc.PlanCalls) != 0 {
		t.Errorf("PlanJSON ran %d times and Plan %d, want %d and 0", len(svc.PlanJSONCalls), len(svc.PlanCalls), runs)
	}
	if plan.Assessment() != nil || !plan.Ready() || strings.Contains(d.screen(), "risk") {
		t.Errorf("the plan was assessed, want no assessment:\n%s", d.screen())
	}
	d.drain(d.key('a'))
	const refusal = "Nothing applied: plan -json only prints the plan"
	if screen := d.screen(); !strings.Contains(screen, refusal) || len(svc.PlanCalls) != 0 {
		t.Errorf("a does not show %q:\n%s", refusal, screen)
	}
}

func TestPlanJSON_GivenTheTaintQuestionIsCancelled_ShouldKeepThePlanInJSONMode(t *testing.T) {
	d, svc, plan := newJSONPlanApp(t)
	d.drain(d.key('t'))
	d.expect(t, "taint")

	d.deliver(tea.KeyMsg{Type: tea.KeyEsc})
	d.deliver(tea.KeyMsg{Type: tea.KeyEsc})

	assertJSONPlan(t, d, svc, plan, 1)
}

func TestPlanJSON_GivenATaintThatSucceeded_ShouldPlanAgainInJSONMode(t *testing.T) {
	d, svc, plan := newJSONPlanApp(t)
	d.drain(d.key('t'))
	d.expect(t, "taint")

	d.drain(d.key('y'))
	d.deliver(tea.KeyMsg{Type: tea.KeyEsc})

	if len(svc.TaintCalls) != 1 {
		t.Fatalf("setup: taints = %v, want 1", svc.TaintCalls)
	}
	assertJSONPlan(t, d, svc, plan, 2)
}
