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

const (
	normalQuestion  = "Are you sure you want to apply these changes?"
	destroyQuestion = "This is a destroy plan. Are you sure you want to apply it?"
)

// assertConfirms checks that the open confirmation speaks of a destroy plan, or of
// a normal one.
func assertConfirms(t *testing.T, d *appDriver, destroy bool) {
	t.Helper()
	d.expect(t, "apply")
	want, other := normalQuestion, destroyQuestion
	if destroy {
		want, other = other, want
	}
	screen := d.screen()
	if !strings.Contains(screen, want) || strings.Contains(screen, other) || strings.Contains(screen, "[destroy]") != destroy {
		t.Errorf("confirmation should ask %q:\n%s", want, screen)
	}
}

// The second request follows a cancelled one, so neither may take over the other's mode.
func TestApplyConfirmation_GivenPlansInTwoModes_ShouldNameTheModeOfThePlanItApplies(t *testing.T) {
	destroy := tfuiplan.Input{Mode: tfuiplan.Mode{Destroy: true}}
	normal := tfuiplan.Input{Mode: tfuiplan.Mode{Refresh: sdk.RefreshEnabled}}
	for name, inputs := range map[string][2]tfuiplan.Input{
		"destroy, then normal": {destroy, normal},
		"normal, then destroy": {normal, destroy},
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "plan")
			d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(inputs[0]) }
			d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
			d.drain(d.key('a'))
			assertConfirms(t, d, inputs[0].Mode.Destroy)
			d.drain(d.key('n'))

			d.deliver(sdk.PlanInvalidatedEvent{})
			plan, _ := d.app.registry.ByID("plan")
			d.drain(plan.(*tfuiplan.Plugin).Activate(inputs[1]))
			d.drain(d.key('a'))

			assertConfirms(t, d, inputs[1].Mode.Destroy)
			d.drain(d.key('y'))
			assertAppliedPlan(t, svc, inputs[1].Mode.Destroy)
		})
	}
}

// assertAppliedPlan checks that the only apply ran the file of the latest plan, made
// in the mode that the confirmation named.
func assertAppliedPlan(t *testing.T, svc *sdktest.MockService, destroy bool) {
	t.Helper()
	latest := svc.PlanCalls[len(svc.PlanCalls)-1]
	if len(svc.ApplyCalls) != 1 || svc.ApplyCalls[0].PlanFile != latest.PlanFile || latest.Destroy != destroy {
		t.Errorf("applies = %+v, want the file of the latest plan %+v with destroy %t", svc.ApplyCalls, latest, destroy)
	}
}

func TestApplyConfirmation_GivenARefreshOnlyPlanWithDrift_ShouldApplyItAndNameNothingDestroyed(t *testing.T) {
	svc := listService()
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return &sdk.PlanSummary{Drift: []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}}, nil
	}
	d := newRoutedApp(t, svc, "plan")
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{Mode: tfuiplan.Mode{Refresh: sdk.RefreshOnly}})
	}
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))

	d.drain(d.key('a'))

	assertConfirms(t, d, false)
	screen := d.screen()
	if !strings.Contains(screen, "Plan: 1 changed outside Terraform [refresh-only]") || strings.Contains(screen, "Destroys or replaces:") {
		t.Errorf("want the drift counted and nothing destroyed:\n%s", screen)
	}
	d.drain(d.key('y'))
	assertAppliedPlan(t, svc, false)
}
