package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

const (
	stalePlanNotice  = "Nothing applied yet: review this plan, then press a or A again."
	staleConfirmText = "Are you sure"
)

var staleBySources = map[string]func(d *appDriver){
	"invalidation":           func(d *appDriver) { d.deliver(sdk.PlanInvalidatedEvent{}) },
	"pin the replan unpins":  func(d *appDriver) { d.deliver(sdk.PinToggleRequestMsg{Addresses: []string{web, prunedPin}}) },
	"pin the replan targets": func(d *appDriver) { d.deliver(sdk.PinToggleRequestMsg{Addresses: []string{web}}) },
}

// newStalePlanApp returns an App on a plan with changes that source made stale.
// standalone is the verb's plugin, or empty for a session opened on Home.
func newStalePlanApp(t *testing.T, standalone, source string) (*appDriver, *sdktest.MockService) {
	t.Helper()
	svc := listService()
	d := newRoutedApp(t, svc, standalone)
	if standalone == "" {
		d.visit("plan")
	} else {
		d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{}) }
		d.deliver(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	}
	staleBySources[source](d)
	if len(svc.PlanCalls) != 1 {
		t.Fatalf("setup: plans = %d, want 1:\n%s", len(svc.PlanCalls), d.screen())
	}
	return d, svc
}

// assertStaleReview checks that Plan shows the new plan and that nothing asks to
// apply it or applies it.
func assertStaleReview(t *testing.T, d *appDriver, svc *sdktest.MockService) {
	t.Helper()
	d.expect(t, "plan")
	screen := d.screen()
	if strings.Contains(screen, staleConfirmText) {
		t.Errorf("a confirmation opened on a plan the user has not seen:\n%s", screen)
	}
	summary, notice := strings.Index(screen, "Plan: "), strings.Index(screen, stalePlanNotice)
	if summary < 0 || notice < summary {
		t.Errorf("want the notice under the plan's summary:\n%s", screen)
	}
	if len(svc.ApplyCalls) != 0 {
		t.Errorf("applies = %+v, want none", svc.ApplyCalls)
	}
}

func TestApp_GivenAStalePlan_WhenApplyIsAskedTwice_ShouldShowTheNewPlanThenApplyIt(t *testing.T) {
	layouts := map[string]string{"home session": "", "tfui plan": "plan"}
	for layout, standalone := range layouts {
		for source := range staleBySources {
			for _, key := range []rune{'a', 'A'} {
				t.Run(layout+"/"+source+"/"+string(key), func(t *testing.T) {
					d, svc := newStalePlanApp(t, standalone, source)

					d.drain(d.key(key))

					if len(svc.PlanCalls) != 2 {
						t.Fatalf("plans = %d, want a replan", len(svc.PlanCalls))
					}
					assertStaleReview(t, d, svc)
					if t.Failed() {
						return
					}

					d.drain(d.key(key))
					if key == 'a' {
						if screen := d.screen(); !strings.Contains(screen, staleConfirmText) {
							t.Fatalf("the second a should ask:\n%s", screen)
						}
						d.drain(d.key('y'))
					}

					if len(svc.PlanCalls) != 2 || len(svc.ApplyCalls) != 1 {
						t.Fatalf("plans = %d, applies = %d, want 2 and 1:\n%s", len(svc.PlanCalls), len(svc.ApplyCalls), d.screen())
					}
					if got, want := svc.ApplyCalls[0].PlanFile, svc.PlanCalls[1].PlanFile; got != want || want == "" {
						t.Errorf("applied plan file %q, want the new %q", got, want)
					}
				})
			}
		}
	}
}

func TestApp_GivenAStalePlan_WhenTheUserGoesHomeBeforeTheReplanEnds_ShouldStayHome(t *testing.T) {
	for _, key := range []rune{'a', 'A'} {
		t.Run(string(key), func(t *testing.T) {
			d, svc := newStalePlanApp(t, "", "invalidation")
			replan := d.key(key)
			d.drain(d.key('q'))
			d.drain(d.key('q'))
			d.expect(t, "")

			d.drain(replan)

			if len(svc.PlanCalls) != 2 {
				t.Fatalf("setup: plans = %d, want the replan's result", len(svc.PlanCalls))
			}
			d.expect(t, "")
			if screen := d.screen(); strings.Contains(screen, staleConfirmText) || len(svc.ApplyCalls) != 0 {
				t.Errorf("applies = %+v, screen:\n%s", svc.ApplyCalls, screen)
			}
		})
	}
}

func TestApp_GivenACurrentPlan_WhenTheUserGoesHomeBeforeTheApplyRequestArrives_ShouldOpenNothing(t *testing.T) {
	for _, key := range []rune{'a', 'A'} {
		t.Run(string(key), func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			request := results(d.key(key))
			d.drain(d.key('q'))

			d.deliver(request...)

			d.expect(t, "")
			if len(svc.ApplyCalls) != 0 {
				t.Errorf("applies = %+v, want none", svc.ApplyCalls)
			}
		})
	}
}

func TestApp_GivenTheNewPlanNotice_WhenThePlanChanges_ShouldDropIt(t *testing.T) {
	changesPlan := map[string]func(d *appDriver){
		"ctrl+r":       func(d *appDriver) { d.drain(d.press(tea.KeyCtrlR)) },
		"invalidation": staleBySources["invalidation"],
		"pin":          staleBySources["pin the replan targets"],
	}
	for name, change := range changesPlan {
		t.Run(name, func(t *testing.T) {
			d, _ := newStalePlanApp(t, "", "invalidation")
			d.drain(d.key('A'))
			if screen := d.screen(); !strings.Contains(screen, stalePlanNotice) {
				t.Fatalf("A on a stale plan should show the notice:\n%s", screen)
			}

			change(d)

			d.expect(t, "plan")
			if screen := d.screen(); !strings.Contains(screen, "Plan: ") || strings.Contains(screen, stalePlanNotice) {
				t.Errorf("want the plan without the notice:\n%s", screen)
			}
		})
	}
}

func TestApp_GivenAShortTerminal_WhenAStalePlanIsReplanned_ShouldKeepTheNotice(t *testing.T) {
	d, svc := newStalePlanApp(t, "", "invalidation")
	d.drain(d.send(tea.WindowSizeMsg{Width: 80, Height: 10}))

	d.drain(d.key('a'))

	assertStaleReview(t, d, svc)
}

func TestApp_GivenAStalePlan_WhenTheReplanHasNothingToApply_ShouldShowOnlyItsOutcome(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"no changes", nil, "No changes."},
		{"failure", errors.New("backend unreachable"), "backend unreachable"},
	} {
		for _, key := range []rune{'a', 'A'} {
			t.Run(tc.name+"/"+string(key), func(t *testing.T) {
				d, svc := newStalePlanApp(t, "", "invalidation")
				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					return &sdk.PlanSummary{}, tc.err
				}

				d.drain(d.key(key))

				d.expect(t, "plan")
				screen := d.screen()
				if !strings.Contains(screen, tc.want) || strings.Contains(screen, stalePlanNotice) || strings.Contains(screen, staleConfirmText) {
					t.Errorf("want only %q:\n%s", tc.want, screen)
				}
				if len(svc.ApplyCalls) != 0 {
					t.Errorf("applies = %+v, want none", svc.ApplyCalls)
				}
			})
		}
	}
}

// A failed apply can have changed part of the infrastructure, and Plan keeps the
// plan it was for.
func TestApp_GivenTheNewPlanNotice_WhenItsApplyFails_ShouldNotSayNothingWasApplied(t *testing.T) {
	for _, keys := range []string{"ay", "A"} {
		t.Run(keys, func(t *testing.T) {
			d, svc := newStalePlanApp(t, "", "invalidation")
			svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return errors.New("quota exceeded") }
			d.drain(d.key('a'))
			for _, key := range keys {
				d.drain(d.key(key))
			}
			if screen := d.screen(); !strings.Contains(screen, "quota exceeded") {
				t.Fatalf("setup: want the failed apply:\n%s", screen)
			}

			d.drain(d.press(tea.KeyEsc))

			d.expect(t, "plan")
			if screen := d.screen(); strings.Contains(screen, stalePlanNotice) {
				t.Errorf("the notice says nothing was applied after an apply ran:\n%s", screen)
			}
		})
	}
}
