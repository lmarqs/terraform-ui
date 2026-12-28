package ui

import (
	"context"
	"errors"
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

func (d *appDriver) expectPlanRefused(t *testing.T) {
	t.Helper()
	d.drain(d.open("plan"))
	if active := d.app.nav.Active(); active != nil && active.ID() == "plan" || !strings.Contains(d.app.commandError, "is running") {
		t.Fatalf("commandError = %q, screen =\n%s\nwant Plan refused", d.app.commandError, d.screen())
	}
}

func (d *appDriver) expectFreshPlan(t *testing.T, plans *int, before int) {
	t.Helper()
	d.expect(t, "plan")
	if got := d.app.nav.Active().(sdk.Statusable).Status(); got != sdk.StatusDone {
		t.Errorf("status = %v, screen =\n%s\nwant Plan done", got, d.screen())
	}
	if ran := *plans - before; ran != 1 {
		t.Errorf("%d more plans ran, want 1", ran)
	}
}

func TestApp_GivenAnEndedChangeWhoseEventsAreQueued_WhenPlanIsAsked_ShouldRefuseUntilTheyArrive(t *testing.T) {
	for name, change := range endedChanges {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			svc := listService()
			plans := planCounter(svc)
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			invalidated, cleared := endChangeAndHoldEvents(t, d, change(d))
			before := *plans

			d.expectPlanRefused(t)

			d.deliver(slices.Concat(cleared, invalidated)...)
			d.visit("plan")
			d.expectFreshPlan(t, plans, before)
		})
	}
}

func TestApp_GivenAForceUnlockWithOneEventHandled_WhenPlanIsAsked_ShouldRefuseUntilTheOtherArrives(t *testing.T) {
	for _, invalidationFirst := range []bool{false, true} {
		name := map[bool]string{false: "cleared first", true: "invalidated first"}[invalidationFirst]
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			svc := listService()
			plans := planCounter(svc)
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			invalidated, cleared := endChangeAndHoldEvents(t, d, endedChanges["forceunlock"](d))
			first, second := cleared, invalidated
			if invalidationFirst {
				first, second = invalidated, cleared
			}
			before := *plans

			d.expectPlanRefused(t)
			d.deliver(first...)
			d.expectPlanRefused(t)

			d.deliver(second...)
			d.visit("plan")
			d.expectFreshPlan(t, plans, before)
		})
	}
}

func TestApp_GivenAnEndedChangeOverAView_WhenEscPressedBeforeItsEvents_ShouldReturnOnlyAfterThem(t *testing.T) {
	cases := map[string]struct {
		change       func(d *appDriver) (end tea.Cmd)
		on, returnTo string
	}{
		"import from State": {endedChanges["import"], "import", "state"},
		"forceunlock from Plan": {func(d *appDriver) tea.Cmd {
			d.drain(d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}}))
			d.drain(d.send(sdk.NavigateMsg{PluginID: "forceunlock"}))
			return d.key('y')
		}, "forceunlock", "plan"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			svc := listService()
			plans := planCounter(svc)
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			invalidated, cleared := endChangeAndHoldEvents(t, d, tc.change(d))
			before := *plans

			if screen := d.screen(); strings.Contains(strings.ToLower(screen), "esc ") {
				t.Errorf("Esc is hinted before the events:\n%s", screen)
			}
			d.drain(d.press(tea.KeyEsc))
			d.expect(t, tc.on)

			d.deliver(slices.Concat(cleared, invalidated)...)
			d.drain(d.press(tea.KeyEsc))
			d.expect(t, tc.returnTo)
			if tc.returnTo == "plan" {
				d.expectFreshPlan(t, plans, before)
			}
		})
	}
}

func TestApp_GivenASucceededInitWhoseInvalidationIsQueued_WhenTheUserLeaves_ShouldStillRefusePlan(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"esc": {Type: tea.KeyEsc},
		"q":   {Type: tea.KeyRunes, Runes: []rune{'q'}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			d := newRoutedApp(t, listService(), "")
			d.visit("plan")
			endChangeAndHoldEvents(t, d, endedChanges["init"](d))

			d.drain(d.send(key))

			d.expect(t, "")
			d.expectPlanRefused(t)
		})
	}
}

func TestApp_GivenAFailedInit_WhenPlanIsAsked_ShouldOpenItAtOnce(t *testing.T) {
	svc := listService()
	svc.InitFn = func(context.Context, sdk.InitOptions) error { return errors.New("no backend") }
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.drain(endedChanges["init"](d))

	d.visit("plan")

	d.expect(t, "plan")
	if d.app.commandError != "" {
		t.Errorf("commandError = %q, want none", d.app.commandError)
	}
}
