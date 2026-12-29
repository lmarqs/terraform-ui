package ui

import (
	"context"
	"maps"
	"slices"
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

// endChangeAndHoldEvents ends the run and keeps back the events that the App has
// yet to handle: the invalidation, and the cleared lock of a force-unlock.
func endChangeAndHoldEvents(t *testing.T, d *appDriver, end tea.Cmd) (invalidated, cleared []tea.Msg) {
	t.Helper()
	for _, result := range results(end) {
		for _, msg := range results(d.send(result)) {
			switch msg.(type) {
			case sdk.PlanInvalidatedEvent:
				invalidated = append(invalidated, msg)
			case sdk.LockClearedEvent:
				cleared = append(cleared, msg)
			default:
				d.deliver(msg)
			}
		}
	}
	if len(invalidated) != 1 {
		t.Fatalf("%d invalidations queued, want 1", len(invalidated))
	}
	return invalidated, cleared
}

func TestApp_GivenAnEndedChangeWhoseEventsAreQueued_WhenPlanIsOpened_ShouldNotApplyTheOldPlan(t *testing.T) {
	changes := maps.Clone(endedChanges)
	for key, change := range changesFromState {
		changes["state "+key] = func(d *appDriver) tea.Cmd {
			d.visit("state")
			return change(d)
		}
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			d := newRoutedApp(t, listService(), "")
			d.visit("plan")
			invalidated, cleared := endChangeAndHoldEvents(t, d, change(d))
			opened := d.open("plan")
			d.deliver(slices.Concat(cleared, invalidated)...)
			d.drain(opened)
			d.expect(t, "plan")

			d.drain(d.key('a'))

			d.expect(t, "plan") // and not the confirmation of Apply
		})
	}
}

func TestApp_GivenAnEndedChangeOverState_WhenEscPressedBeforeItsEvents_ShouldLoadTheListOnceTheyArrive(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	invalidated, _ := endChangeAndHoldEvents(t, d, importFromState(d))
	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "state")
	svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return resources("aws_instance.imported"), nil
	}

	d.deliver(invalidated...)

	if screen := d.screen(); !strings.Contains(screen, "aws_instance.imported") {
		t.Errorf("screen =\n%s\nwant the list from after the import", screen)
	}
}
