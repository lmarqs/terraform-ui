package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

const (
	stalePlanNotice  = "Nothing applied yet: review this plan, then press a or A again."
	staleConfirmText = "Are you sure"
)

var staleBySources = map[string]func(d *appDriver){
	"invalidation":           func(d *appDriver) { d.deliver(sdk.PlanInvalidatedEvent{}) },
	"unchanged pin":          func(d *appDriver) { d.deliver(sdk.PinToggleRequestMsg{Addresses: []string{web, unchangedPin}}) },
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
		d.deliver(workspaceLoaded(d.app, sdk.WorkspaceDefault))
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

func TestApp_GivenAStalePlan_WhenTheReplanFails_ShouldShowOnlyTheError(t *testing.T) {
	for _, key := range []rune{'a', 'A'} {
		t.Run(string(key), func(t *testing.T) {
			d, svc := newStalePlanApp(t, "", "invalidation")
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
				return nil, errors.New("backend unreachable")
			}

			d.drain(d.key(key))

			d.expect(t, "plan")
			screen := d.screen()
			if !strings.Contains(screen, "backend unreachable") || strings.Contains(screen, stalePlanNotice) || strings.Contains(screen, staleConfirmText) {
				t.Errorf("want only the error:\n%s", screen)
			}
			if len(svc.ApplyCalls) != 0 {
				t.Errorf("applies = %+v, want none", svc.ApplyCalls)
			}
		})
	}
}

func TestApp_GivenAStalePlan_WhenTheReplanHasNoChanges_ShouldOfferToApplyItLikeAnyOther(t *testing.T) {
	for key, applies := range map[rune]int{'a': 0, 'A': 1} {
		t.Run(string(key), func(t *testing.T) {
			d, svc := newStalePlanApp(t, "", "invalidation")
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return &sdk.PlanSummary{}, nil }

			d.drain(d.key(key))

			d.expect(t, "plan")
			screen := d.screen()
			for _, want := range []string{noChangesVerdict, stalePlanNotice, "a apply A auto-apply"} {
				if !strings.Contains(screen, want) {
					t.Errorf("screen is missing %q:\n%s", want, screen)
				}
			}
			if len(svc.ApplyCalls) != 0 {
				t.Fatalf("applies = %+v, want none", svc.ApplyCalls)
			}

			d.drain(d.key(key))

			if asks := strings.Contains(d.screen(), staleConfirmText); asks != (key == 'a') || len(svc.ApplyCalls) != applies {
				t.Errorf("the second %c asks: %t, applies %d times, want %d:\n%s", key, asks, len(svc.ApplyCalls), applies, d.screen())
			}
		})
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

// failingApplyEnds are the ways an apply ends without succeeding. No key leaves a
// cancelled one on screen, so a cancelled run is the error terraform returns for it.
var failingApplyEnds = map[string]error{
	"error":     errors.New("quota exceeded"),
	"cancelled": context.Canceled,
}

// newFailingApplyApp returns an App on a plan with changes whose apply ends with err.
func newFailingApplyApp(t *testing.T, err error, pins []string) (*appDriver, *sdktest.MockService) {
	t.Helper()
	svc := listService()
	svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return err }
	d := newRoutedApp(t, svc, "")
	if len(pins) > 0 {
		d.deliver(sdk.PinToggleRequestMsg{Addresses: pins})
	}
	d.visit("plan")
	return d, svc
}

func TestApp_GivenAFailedApply_WhenTheUserReturnsToPlan_ShouldOnlyReplanWhenAsked(t *testing.T) {
	pinned := map[string][]string{"no pins": nil, "pinned": {web}}
	for end, err := range failingApplyEnds {
		for pins, addresses := range pinned {
			for _, keys := range []string{"ay", "A"} {
				t.Run(end+"/"+pins+"/"+keys, func(t *testing.T) {
					d, svc := newFailingApplyApp(t, err, addresses)

					for _, key := range keys {
						d.drain(d.key(key))
					}

					d.expect(t, "apply")
					if screen := d.screen(); !strings.Contains(screen, err.Error()) {
						t.Fatalf("want the failure on screen:\n%s", screen)
					}
					if len(svc.PlanCalls) != 1 || len(svc.ApplyCalls) != 1 {
						t.Fatalf("plans = %d, applies = %d, want 1 and 1", len(svc.PlanCalls), len(svc.ApplyCalls))
					}

					d.drain(d.press(tea.KeyEsc))

					d.expect(t, "plan")
					screen := d.screen()
					for _, want := range []string{"│ stale", web, "aws_s3_bucket.data"} {
						if !strings.Contains(screen, want) {
							t.Errorf("want %q on the stale plan:\n%s", want, screen)
						}
					}
					if len(svc.PlanCalls) != 1 {
						t.Fatalf("plans = %d, want Esc to run nothing", len(svc.PlanCalls))
					}

					d.drain(d.key(rune(keys[0])))

					d.expect(t, "plan")
					screen = d.screen()
					if !strings.Contains(screen, stalePlanNotice) || strings.Contains(screen, staleConfirmText) {
						t.Errorf("want the new plan under the notice:\n%s", screen)
					}
					if len(svc.PlanCalls) != 2 || len(svc.ApplyCalls) != 1 {
						t.Fatalf("plans = %d, applies = %d, want 2 and 1", len(svc.PlanCalls), len(svc.ApplyCalls))
					}

					d.drain(d.key('a'))
					if screen := d.screen(); !strings.Contains(screen, staleConfirmText) {
						t.Fatalf("the next a should ask:\n%s", screen)
					}
					d.drain(d.key('y'))

					if len(svc.ApplyCalls) != 2 {
						t.Fatalf("applies = %d, want 2", len(svc.ApplyCalls))
					}
					used, got := svc.ApplyCalls[0].PlanFile, svc.ApplyCalls[1].PlanFile
					if got != svc.PlanCalls[1].PlanFile || got == used {
						t.Errorf("applied plan file %q, want the new %q, not the used %q", got, svc.PlanCalls[1].PlanFile, used)
					}
				})
			}
		}
	}
}

func TestApp_GivenAFailedApply_WhenTheUserGoesHome_ShouldPlanAgain(t *testing.T) {
	leave := map[string]func(d *appDriver){
		"from the failure": func(d *appDriver) {
			d.drain(d.key('y'))
			d.drain(d.key('q'))
		},
		"while it runs": func(d *appDriver) {
			run := d.key('y')
			d.drain(d.key('q'))
			d.drain(run)
		},
	}
	for end, err := range failingApplyEnds {
		for name, goHome := range leave {
			t.Run(end+"/"+name, func(t *testing.T) {
				d, svc := newFailingApplyApp(t, err, nil)
				d.drain(d.key('a'))
				goHome(d)
				d.expect(t, "")
				if len(svc.ApplyCalls) != 1 {
					t.Fatalf("setup: applies = %d, want 1", len(svc.ApplyCalls))
				}

				d.drain(d.key('p'))

				d.expect(t, "plan")
				if len(svc.PlanCalls) != 2 || len(svc.ApplyCalls) != 1 {
					t.Errorf("plans = %d, applies = %d, want 2 and 1:\n%s", len(svc.PlanCalls), len(svc.ApplyCalls), d.screen())
				}
			})
		}
	}
}

func TestApp_GivenAnApplyThatHitTheStateLock_WhenTheReplanDoesToo_ShouldOfferForceUnlock(t *testing.T) {
	lockErr := errors.New(`Error acquiring the state lock

Lock Info:
  ID:        17481e0a-f9c6-c65b-ee64-00c83eab930f
  Path:      bucket/terraform.tfstate
  Operation: OperationTypeApply
  Who:       someone@host
  Version:   1.14.9
  Created:   2026-05-09 05:59:28.382300067 +0000 UTC`)
	d, svc := newFailingApplyApp(t, lockErr, nil)
	d.drain(d.key('a'))
	d.drain(d.key('y'))
	d.drain(d.press(tea.KeyEsc))
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return nil, lockErr }

	d.drain(d.key('a'))

	d.expect(t, "plan")
	if screen := d.screen(); !strings.Contains(screen, "force-unlock") {
		t.Errorf("want the force-unlock action:\n%s", screen)
	}
}

func TestApp_GivenThePaletteOfPlanDuringAnApply_WhenTheApplyEnds_ShouldShowTheList(t *testing.T) {
	d, _ := newFailingApplyApp(t, nil, []string{bucket})
	d.drain(d.key('a'))
	apply := d.key('y')
	d.drain(d.press(tea.KeyEsc))
	d.key('!')
	if screen := d.screen(); !strings.Contains(screen, "Esc cancel") {
		t.Fatalf("setup: want the palette:\n%s", screen)
	}

	d.drain(apply)

	d.expect(t, "plan")
	if screen := d.screen(); strings.Contains(screen, "Esc cancel") || !strings.Contains(screen, web) {
		t.Errorf("want the list:\n%s", screen)
	}
	d.drain(d.key('t'))
	if screen := d.screen(); !strings.Contains(screen, web) || strings.Contains(screen, bucket) {
		t.Errorf("t asks about another resource than the selected one:\n%s", screen)
	}
}

// Keys can reach the App right after the result of an apply, before any command the
// result returns has run. The plan file and the pins are used by then.
func TestApp_GivenAnApplyResult_WhenKeysComeBeforeWhatItCauses_ShouldPlanAgainWithoutTheUsedPins(t *testing.T) {
	ends := map[string]error{"error": errors.New("quota exceeded"), "cancelled": context.Canceled, "success": nil}
	for name, err := range ends {
		for scope, pins := range map[string][]string{"no pins": nil, "pinned": {web}} {
			for _, key := range []rune{'a', 'A'} {
				for _, logEndsFirst := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s/%s/%c/log ends first %v", name, scope, key, logEndsFirst), func(t *testing.T) {
						t.Parallel() // each run waits for a tick of the clock
						d, svc := newFailingApplyApp(t, err, pins)
						if got := svc.PlanCalls[0].Targets; !slices.Equal(got, pins) {
							t.Fatalf("setup: targets = %v, want %v", got, pins)
						}
						d.drain(d.key('a'))
						result, log := splitApplyResult(t, d.key('y'))
						if logEndsFirst {
							d.deliver(log...)
							log = nil
						}
						caused := results(d.send(result))
						if len(caused) != 0 {
							t.Errorf("the result left %+v to happen after the next key", caused)
						}

						// Esc plans again by itself only after a success.
						replan := d.follow(d.press(tea.KeyEsc))
						if err != nil {
							d.drain(replan)
							replan = d.key(key)
						}
						d.deliver(caused...)
						d.deliver(log...)
						d.drain(replan)

						if len(svc.PlanCalls) != 2 || len(svc.ApplyCalls) != 1 {
							t.Fatalf("plans = %d, applies = %d, want 2 and 1:\n%s", len(svc.PlanCalls), len(svc.ApplyCalls), d.screen())
						}
						if got := svc.PlanCalls[1].Targets; len(got) != 0 {
							t.Errorf("the new plan targets %v, want the pins cleared", got)
						}
						if screen := d.screen(); err != nil && !strings.Contains(screen, stalePlanNotice) {
							t.Errorf("want the new plan to review:\n%s", screen)
						}

						d.drain(d.key('A'))
						if len(svc.ApplyCalls) != 2 || svc.ApplyCalls[1].PlanFile != svc.PlanCalls[1].PlanFile {
							t.Errorf("applies = %+v, want the second to use the new plan file %q", svc.ApplyCalls, svc.PlanCalls[1].PlanFile)
						}
					})
				}
			}
		}
	}
}

// splitApplyResult runs an apply and separates its result from its log messages.
func splitApplyResult(t *testing.T, run tea.Cmd) (result tea.Msg, log []tea.Msg) {
	t.Helper()
	for _, msg := range results(run) {
		if _, ok := msg.(tfuiapply.ApplyResultMsg); ok {
			result = msg
			continue
		}
		log = append(log, msg)
	}
	if result == nil {
		t.Fatal("setup: the apply produced no result")
	}
	return result, log
}

func TestApp_GivenTheLogOfAFinishedApply_WhenTheUserPressesEsc_ShouldReturnToTheResult(t *testing.T) {
	ends := map[string]struct {
		err    error
		screen string
	}{
		"error":   {errors.New("quota exceeded"), "Apply failed: quota exceeded"},
		"success": {nil, "Apply complete."},
	}
	for name, end := range ends {
		for _, standalone := range []string{"", "apply"} {
			for order, run := range map[string]func(t *testing.T, d *appDriver, cmd tea.Cmd){
				"log ends first": func(t *testing.T, d *appDriver, cmd tea.Cmd) {
					result, log := splitApplyResult(t, cmd)
					d.deliver(append(log, result)...)
				},
				"result comes first": func(_ *testing.T, d *appDriver, cmd tea.Cmd) { d.drain(cmd) },
			} {
				t.Run(name+"/"+standalone+"/"+order, func(t *testing.T) {
					t.Parallel()
					svc := listService()
					svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return end.err }
					d := newRoutedApp(t, svc, standalone)
					if standalone == "" {
						d.visit("plan")
					} else {
						d.app.standalone.EntryID = "plan"
						d.app.standalone.Activate = activatePlan
						d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
					}
					d.drain(d.key('a'))
					run(t, d, d.key('y'))
					d.drain(d.key('l'))
					if screen := d.screen(); !strings.Contains(screen, "terraform apply") {
						t.Fatalf("setup: want the log:\n%s", screen)
					}

					d.drain(d.press(tea.KeyEsc))

					d.expect(t, "apply")
					if screen := d.screen(); !strings.Contains(screen, end.screen) {
						t.Errorf("want %q:\n%s", end.screen, screen)
					}
					if len(svc.PlanCalls) != 1 || len(svc.ApplyCalls) != 1 {
						t.Errorf("plans = %d, applies = %d, want 1 and 1", len(svc.PlanCalls), len(svc.ApplyCalls))
					}
				})
			}
		}
	}
}
