package ui

import (
	"context"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestApp_GivenAnAnalysisViewOpen_WhenThePlanIsInvalidated_ShouldPlanOnceMore(t *testing.T) {
	// Each start opens the view and returns how to deliver what it still waits for.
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
