package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/terraform"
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

// driftDocument is the plan of a file deleted outside terraform, as terraform shows it
// for a refresh-only run and for a normal one that covers no resource.
const driftDocument = `{"format_version":"1.2","applyable":true,"resource_drift":[{"address":"local_file.a","mode":"managed","type":"local_file","name":"a","change":{"actions":["delete"],"before":{"content":"s3cr3t-attr"},"after":null,"after_unknown":{}}}]}`

// openDriftPlan opens a standalone Plan on driftDocument, run with input and pins.
func openDriftPlan(t *testing.T, input tfuiplan.Input, pins ...string) (*appDriver, *sdktest.MockService, *tfuiplan.Plugin) {
	t.Helper()
	svc := listService()
	svc.PlanFn = func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return terraform.LoadRunPlan([]byte(driftDocument), opts.Refresh)
	}
	svc.PlanJSONFn = func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
		summary, err := terraform.LoadRunPlan([]byte(driftDocument), opts.Refresh)
		return summary, []byte(driftDocument), err
	}
	d := newRoutedApp(t, svc, "plan")
	d.app.startupPins = pins
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(input) }
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
	plan, _ := d.app.registry.ByID("plan")
	return d, svc, plan.(*tfuiplan.Plugin)
}

func TestPlan_GivenARefreshOnlyRunWithDrift_ShouldShowAndApplyIt(t *testing.T) {
	for _, keys := range []string{"ay", "A"} {
		t.Run(keys, func(t *testing.T) {
			d, svc, _ := openDriftPlan(t, tfuiplan.Input{Mode: tfuiplan.Mode{Refresh: sdk.RefreshOnly}})

			screen := d.screen()
			for _, want := range []string{"Changed outside Terraform:", "- local_file.a", "1 changed outside Terraform [refresh-only]"} {
				if !strings.Contains(screen, want) {
					t.Errorf("screen is missing %q:\n%s", want, screen)
				}
			}
			if strings.Contains(screen, "No changes") || strings.Contains(screen, "s3cr3t") {
				t.Errorf("the plan is reported as empty or shows a value:\n%s", screen)
			}

			d.drain(d.key(rune(keys[0])))
			if keys == "ay" {
				assertConfirms(t, d, false)
				screen := d.screen()
				if !strings.Contains(screen, "Plan: 1 changed outside Terraform [refresh-only]") || strings.Contains(screen, "Destroys or replaces:") {
					t.Errorf("want the drift counted and nothing destroyed:\n%s", screen)
				}
				d.drain(d.key('y'))
			}

			assertAppliedPlan(t, svc, false)
		})
	}
}

func TestPlan_GivenANormalRunWithDriftAndNoResource_ShouldReportNoChanges(t *testing.T) {
	const drifted = "local_file.a"
	for name, tc := range map[string]struct {
		json   bool
		stdout string
	}{
		"human": {false, "\nPlan: 0 to add, 0 to change, 0 to destroy.\n"},
		"json":  {true, driftDocument},
	} {
		t.Run(name, func(t *testing.T) {
			d, _, plan := openDriftPlan(t, tfuiplan.Input{JSON: tc.json}, drifted)

			if screen := d.screen(); !strings.Contains(screen, "No changes to the targeted resources.") || strings.Contains(screen, "outside Terraform") {
				t.Errorf("want no changes and no drift:\n%s", screen)
			}
			if out, err := plan.Stdout(); err != nil || string(out) != tc.stdout {
				t.Errorf("Stdout() = %q, %v; want %q", out, err, tc.stdout)
			}
			if code := plan.ExitCode(); code != 0 {
				t.Errorf("ExitCode() = %d, want 0", code)
			}
			// Plan reports only a human run as completed, which is what prunes the pins.
			if kept := d.app.holder.current.Pins.Contains(drifted); kept != tc.json {
				t.Errorf("%s stays pinned = %v, want %v", drifted, kept, tc.json)
			}
		})
	}
}
