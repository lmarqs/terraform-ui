package ui

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var endedChanges = map[string]func(d *appDriver) (end tea.Cmd){
	"import": func(d *appDriver) tea.Cmd {
		d.visit("state")
		return importFromState(d)
	},
	"init": func(d *appDriver) tea.Cmd {
		d.visit("init")
		return d.press(tea.KeyEnter)
	},
	"forceunlock": func(d *appDriver) tea.Cmd {
		d.drain(d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}}))
		d.visit("forceunlock")
		return d.key('y')
	},
}

func importFromState(d *appDriver) (end tea.Cmd) {
	d.drain(d.key('n'))
	d.follow(d.press(tea.KeyEnter))
	d.follow(d.answer("i-1"))
	return d.key('y')
}

// endChange hands the App the change's result, and keeps back what follows from it.
func endChange(d *appDriver, end tea.Cmd) (followUps []tea.Msg) {
	for _, result := range results(end) {
		followUps = append(followUps, results(d.send(result))...)
	}
	return followUps
}

func TestApp_GivenAnEndedChange_WhenApplyIsPressedInPlanBeforeAnyEvent_ShouldNotApplyTheOldPlan(t *testing.T) {
	changes := maps.Clone(endedChanges)
	for key, change := range changesFromState {
		changes["state "+key] = func(d *appDriver) tea.Cmd {
			d.visit("state")
			return change(d)
		}
	}
	changes["taint in plan"] = func(d *appDriver) tea.Cmd {
		d.follow(d.follow(d.key('t')))
		return d.key('y')
	}
	changes["a batch that fails midway"] = func(d *appDriver) tea.Cmd {
		d.drain(d.send(sdk.TaintRequestMsg{Addresses: []string{web, "aws_instance.locked"}}))
		return d.key('y')
	}
	for name, change := range changes {
		for _, keys := range []string{"ay", "A"} {
			t.Run(name+"/"+keys, func(t *testing.T) {
				t.Parallel() // each first clock tick takes a second
				svc := listService()
				svc.TaintFn = func(_ context.Context, address string) error {
					if address == "aws_instance.locked" {
						return errors.New("refused")
					}
					return nil
				}
				plans := planCounter(svc)
				d := newRoutedApp(t, svc, "")
				d.visit("plan")
				before := *plans
				followUps := endChange(d, change(d))
				var opened tea.Cmd
				if name == "taint in plan" {
					opened = d.press(tea.KeyEsc)
				} else {
					opened = d.open("plan")
				}

				for _, key := range keys {
					d.drain(d.key(key))
				}
				d.deliver(followUps...)
				d.drain(opened)

				d.expect(t, "plan")
				if applied := len(svc.ApplyCalls); applied != 0 {
					t.Errorf("applied %d times the plan from before the change", applied)
				}
				if ran := *plans - before; ran != 1 {
					t.Errorf("%d more plans ran, want 1", ran)
				}
			})
		}
	}
}

func TestApp_GivenAnEndedImportOverState_WhenEscIsPressedBeforeAnyEvent_ShouldLoadTheList(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	endChange(d, importFromState(d))
	svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return resources("aws_instance.imported"), nil
	}

	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "state")
	if screen := d.screen(); !strings.Contains(screen, "aws_instance.imported") {
		t.Errorf("screen =\n%s\nwant the list from after the import", screen)
	}
}

func TestState_GivenAnUnlock_WhenItEnds_ShouldLoadTheListOnce(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	loads, list := 0, svc.StateListFn
	svc.StateListFn = func(ctx context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
		loads++
		return list(ctx, opts...)
	}
	followUps := endChange(d, endedChanges["forceunlock"](d))
	d.visit("state")

	d.deliver(followUps...)

	d.expect(t, "state")
	if loads != 1 {
		t.Errorf("State loaded %d times, want once", loads)
	}
}
