package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const bucket = "aws_s3_bucket.data"

// typed sends each key and waits for what it starts.
func (d *appDriver) typed(keys string) {
	for _, key := range keys {
		switch key {
		case ' ':
			d.drain(d.press(tea.KeySpace))
		case '\n':
			d.drain(d.press(tea.KeyEnter))
		default:
			d.drain(d.key(key))
		}
	}
}

// expectStatePins opens State and counts the pinned rows and the pins in its title.
func (d *appDriver) expectStatePins(t *testing.T, want bool) {
	t.Helper()
	d.visit("state")
	d.expect(t, "state")
	screen := d.screen()
	if strings.Contains(screen, "[*]") != want || strings.Contains(screen, "⌖") != want {
		t.Errorf("State shows pins = %t, want %t:\n%s", !want, want, screen)
	}
}

func TestPins_GivenPinsInState_WhenPlanRuns_ShouldNotTargetThem(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.typed(" j ")

	d.visit("plan")

	if len(svc.PlanCalls) != 1 || len(svc.PlanCalls[0].Targets) != 0 {
		t.Errorf("plans = %+v, want one without targets", svc.PlanCalls)
	}
	if screen := d.screen(); strings.Contains(screen, "[*]") || strings.Contains(screen, "⌖") {
		t.Errorf("Plan shows the pins of State:\n%s", screen)
	}
	d.expectStatePins(t, true)
}

func TestPins_GivenPinsInPlan_WhenStateOpens_ShouldNotShowThem(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.typed(" ")

	d.expectStatePins(t, false)
}

func TestStatePins_WhenABatchActionSucceeds_ShouldGoAndLeaveThoseOfPlan(t *testing.T) {
	for name, tc := range map[string]struct{ pins, action string }{
		"delete":  {" j ", "!dy"},
		"taint":   {" j ", "!ty"},
		"untaint": {" j ", "!Ty"},
		"move":    {" ", "!m2\ny"},
		"import":  {" ", "!n\ni-1\ny"},
	} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("plan")
			d.typed(" ")
			d.expectStatePins(t, false)
			d.typed(tc.pins)
			d.expectStatePins(t, true)

			d.typed(tc.action)

			d.expectStatePins(t, false)
			if got := d.app.holder.current.Pins; !slices.Equal(got, sdk.Pins{web}) {
				t.Errorf("pins of Plan = %v, want %s", got, web)
			}
		})
	}
}

func TestStatePins_WhenABatchActionFails_ShouldStayUntilARetrySucceeds(t *testing.T) {
	refused := errors.New("refused by terraform")
	svc := listService()
	svc.TaintFn = func(_ context.Context, address string) error {
		if address == bucket {
			return refused
		}
		return nil
	}
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.typed(" j !ty")
	d.expect(t, "taint")
	d.drain(d.press(tea.KeyEsc))
	d.expectStatePins(t, true)

	d.typed("!ty")
	refused = nil
	d.drain(d.press(tea.KeyCtrlR))

	if got, want := svc.TaintCalls, []string{web, bucket, web, bucket, bucket}; !slices.Equal(got, want) {
		t.Fatalf("taint calls = %v, want %v", got, want)
	}
	d.expectStatePins(t, false)
}

func TestStatePins_WhenABatchDeleteFails_ShouldStay(t *testing.T) {
	svc := listService()
	svc.StateRmFn = func(context.Context, ...string) error { return errors.New("refused by terraform") }
	d := newRoutedApp(t, svc, "")
	d.visit("state")

	d.typed(" j !dy")

	d.drain(d.press(tea.KeyCtrlR))
	d.expectStatePins(t, true)
}

func TestStatePins_WhenAnActionOnOneRowSucceeds_ShouldStay(t *testing.T) {
	for _, action := range []string{"dy", "ty", "m2\ny"} {
		t.Run(action, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")

			d.typed(" j" + action)

			d.expectStatePins(t, true)
		})
	}
}

func TestStatePins_WhenAPlanActionSucceeds_ShouldStay(t *testing.T) {
	for name, act := range map[string]func(d *appDriver){
		"taint of the pins of Plan": func(d *appDriver) { d.typed(" !ty") },
		"apply":                     func(d *appDriver) { d.typed("ay") },
	} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")
			d.typed(" ")
			d.visit("plan")

			act(d)

			d.expectStatePins(t, true)
		})
	}
}

func TestStatePins_WhenTheContextSwitches_ShouldGo(t *testing.T) {
	for name, view := range map[string]string{"the whole list": "", "only the pinned rows": "p"} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")
			d.typed(" ")
			if view != "" {
				d.drain(d.press(tea.KeyCtrlP))
			}

			d.drain(d.switchContext(listService()))

			d.expectStatePins(t, false)
			if screen := d.screen(); !strings.Contains(screen, web) || !strings.Contains(screen, bucket) {
				t.Errorf("want every resource listed:\n%s", screen)
			}
		})
	}
}

func TestState_GivenOnlyThePinnedRows_WhenThePinsGo_ShouldListEveryResourceAgain(t *testing.T) {
	for name, unpin := range map[string]func(d *appDriver){
		"Space":   func(d *appDriver) { d.typed(" ") },
		"Ctrl+u":  func(d *appDriver) { d.drain(d.press(tea.KeyCtrlU)) },
		"details": func(d *appDriver) { d.typed("\n "); d.drain(d.press(tea.KeyEsc)) },
	} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")
			d.typed(" ")
			d.drain(d.press(tea.KeyCtrlP))
			if screen := d.screen(); strings.Contains(screen, bucket) {
				t.Fatalf("want only the pinned row:\n%s", screen)
			}

			unpin(d)

			if screen := d.screen(); !strings.Contains(screen, bucket) || strings.Contains(screen, "⌖") {
				t.Errorf("want every resource and no pin:\n%s", screen)
			}
		})
	}
}

// The address that is gone from the state still reaches terraform, which says what it did.
func TestStatePins_GivenARowThatIsGone_WhenTheOthersAreDeleted_ShouldPassEveryPin(t *testing.T) {
	listed := []string{web, bucket}
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return resources(listed...), nil
		},
	}
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.typed(" j ")
	listed = []string{bucket}
	d.drain(d.press(tea.KeyCtrlR))

	d.typed("!dy")

	if len(svc.StateRmCalls) != 1 || !slices.Equal(svc.StateRmCalls[0], []string{web, bucket}) {
		t.Errorf("state rm calls = %q, want one with both", svc.StateRmCalls)
	}
	d.expectStatePins(t, false)
}

func TestPins_GivenAnEmptyList_ShouldOfferWhatWorksOnThem(t *testing.T) {
	for id, shown := range map[string][]string{
		"plan":  {"No changes to the targeted resources.", "a apply A auto-apply ! batch"},
		"state": {"No resources found.", "! batch"},
	} {
		t.Run(id, func(t *testing.T) {
			planned, listed := changes(web), resources(web)
			svc := &sdktest.MockService{
				PlanFn:      func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return planned, nil },
				StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return listed, nil },
			}
			d := newRoutedApp(t, svc, "")
			d.visit(id)
			d.typed(" ")
			planned, listed = &sdk.PlanSummary{}, nil

			d.drain(d.press(tea.KeyCtrlR))

			screen := d.screen()
			for _, want := range append(shown, "^u unpin all") {
				if !strings.Contains(screen, want) {
					t.Errorf("screen lacks %q:\n%s", want, screen)
				}
			}
			for _, key := range []string{"e edit", "/ filter"} {
				if strings.Contains(screen, key) {
					t.Errorf("screen offers %q, which needs a row:\n%s", key, screen)
				}
			}

			d.drain(d.press(tea.KeyCtrlU))

			if screen := d.screen(); strings.Contains(screen, "! batch") || strings.Contains(screen, "^u") || strings.Contains(screen, "⌖") {
				t.Errorf("want nothing about pins once they are gone:\n%s", screen)
			}
		})
	}
}

func TestPins_GivenAPlanWithoutAPinnedRow_WhenOnlyPinsShow_ShouldOfferTheBatch(t *testing.T) {
	for name, errored := range map[string]bool{"complete": false, "failed": true} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
				summary := changes(web)
				summary.Errored = errored
				return summary, nil
			}}
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.pinPlan(bucket)

			d.drain(d.press(tea.KeyCtrlP))

			if screen := d.screen(); !strings.Contains(screen, "No matching changes.") || !strings.Contains(screen, "! batch") {
				t.Errorf("screen =\n%s\nwant the empty list and the batch", screen)
			}
		})
	}
}
