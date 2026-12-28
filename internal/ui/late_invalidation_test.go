package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestApp_GivenAnAnalysisViewOpen_WhenThePlanIsInvalidated_ShouldPlanOnceMore(t *testing.T) {
	starts := map[string]func(d *appDriver, id string) (late func()){
		"plan pending": func(d *appDriver, id string) func() {
			msgs := results(d.open(id))
			return func() { d.deliver(msgs...) }
		},
		"reviewed plan": func(d *appDriver, id string) func() {
			d.visit("plan")
			d.visit(id)
			return func() {}
		},
	}
	for start, open := range starts {
		for _, id := range analysisViews {
			t.Run(start+"/"+id, func(t *testing.T) {
				t.Parallel() // each first clock tick takes a second
				svc := listService()
				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					return reviewedPlanOf("reviewed-plan", web), nil // risk assesses only a plan with evidence
				}
				plans := planCounter(svc)
				d := newRoutedApp(t, svc, "")
				late := open(d, id)
				before := *plans

				d.drain(d.send(sdk.PlanInvalidatedEvent{}))
				late()

				d.expect(t, id)
				if got := d.app.nav.Active().(sdk.Statusable).Status(); got != sdk.StatusDone {
					t.Errorf("status = %v, screen =\n%s\nwant the view loaded again", got, d.screen())
				}
				if ran := *plans - before; ran != 1 {
					t.Errorf("%d more plans ran, want 1", ran)
				}
			})
		}
	}
}

// holdInvalidation runs end, the command that runs a change, and delivers what follows
// from its result but the PlanInvalidatedEvent, which it returns still queued.
func holdInvalidation(t *testing.T, d *appDriver, end tea.Cmd) (deliver func()) {
	t.Helper()
	var held []tea.Msg
	for _, result := range results(end) {
		for _, msg := range results(d.send(result)) {
			if _, ok := msg.(sdk.PlanInvalidatedEvent); ok {
				held = append(held, msg)
			} else {
				d.deliver(msg)
			}
		}
	}
	if len(held) != 1 {
		t.Fatalf("%d invalidations queued, want 1", len(held))
	}
	return func() { d.deliver(held...) }
}

var changesFromState = map[string]func(d *appDriver) (end tea.Cmd){
	"m": func(d *appDriver) tea.Cmd {
		d.follow(d.key('m'))
		d.key('2')
		d.follow(d.press(tea.KeyEnter))
		return d.key('y')
	},
	"d": func(d *appDriver) tea.Cmd {
		d.follow(d.key('d'))
		return d.key('y')
	},
	"t": func(d *appDriver) tea.Cmd {
		d.follow(d.follow(d.key('t')))
		return d.key('y')
	},
	"T": func(d *appDriver) tea.Cmd {
		d.follow(d.follow(d.key('T')))
		return d.key('y')
	},
}

func TestApp_GivenAChangeWhoseInvalidationIsQueued_WhenPlanIsAsked_ShouldRefuseUntilItArrives(t *testing.T) {
	for key, change := range changesFromState {
		t.Run(key, func(t *testing.T) {
			t.Parallel() // each first clock tick takes a second
			svc := listService()
			plans := planCounter(svc)
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.visit("state")
			deliver := holdInvalidation(t, d, change(d))
			before := *plans

			d.drain(d.open("plan"))

			if active := d.app.nav.Active().ID(); active == "plan" || !strings.Contains(d.app.commandError, "is running") {
				t.Errorf("active = %q, commandError = %q; want Plan refused", active, d.app.commandError)
			}
			deliver()
			d.visit("plan")
			d.expect(t, "plan")
			if ran := *plans - before; ran != 1 {
				t.Errorf("%d more plans ran, want 1", ran)
			}
		})
	}
}

func TestApp_GivenATaintFromPlan_WhenEscPressedBeforeTheInvalidation_ShouldReturnOnlyAfterIt(t *testing.T) {
	svc := listService()
	plans := planCounter(svc)
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.follow(d.follow(d.key('t')))
	deliver := holdInvalidation(t, d, d.key('y'))
	before := *plans

	if screen := d.screen(); strings.Contains(strings.ToLower(screen), "esc ") {
		t.Errorf("Esc is hinted before the invalidation:\n%s", screen)
	}
	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "taint")
	deliver()
	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "plan")
	if ran := *plans - before; ran != 1 {
		t.Errorf("%d more plans ran, want 1", ran)
	}
}
