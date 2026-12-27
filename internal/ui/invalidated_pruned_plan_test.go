package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Home ends the scope of a plan whose pins were all pruned. A state change has
// already ended that plan here, so Home must leave what was planned since.
func TestHome_GivenAStateChangeEndedAFullyPrunedPlan_ShouldKeepTheNewRiskResultAndPlanWithoutTargets(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pin("aws_instance.gone")
	d.drain(d.press(tea.KeyCtrlR))
	if targets := svc.PlanCalls[len(svc.PlanCalls)-1].Targets; len(targets) != 1 || d.app.holder.current.Pins.HasAny() || !strings.Contains(d.screen(), "[targeted]") {
		t.Fatalf("setup: targets = %v, pins = %v, want a targeted plan that pruned its pin:\n%s", targets, d.app.holder.current.Pins, d.screen())
	}
	d.visit("state")
	d.drain(d.key('d'))
	d.drain(d.key('y'))
	if len(svc.StateRmCalls) != 1 {
		t.Fatalf("setup: state deletes = %d, want 1:\n%s", len(svc.StateRmCalls), d.screen())
	}

	planned := len(svc.PlanCalls)
	d.drain(d.key('R'))
	d.expect(t, "risk")
	assessed := len(svc.PlanCalls)
	if assessed != planned+1 {
		t.Fatalf("setup: opening Risk ran %d plans, want 1", assessed-planned)
	}
	d.drain(d.key('q'))
	d.expect(t, "")

	d.drain(d.key('R'))
	d.expect(t, "risk")
	if got := len(svc.PlanCalls); got != assessed {
		t.Errorf("reopening Risk ran %d more plans, want its result kept", got-assessed)
	}
	d.drain(d.key('q'))

	before := len(svc.PlanCalls)
	d.drain(d.key('p'))
	d.expect(t, "plan")
	if got := len(svc.PlanCalls) - before; got != 1 {
		t.Fatalf("opening Plan ran %d plans, want 1:\n%s", got, d.screen())
	}
	if targets := svc.PlanCalls[before].Targets; len(targets) != 0 || strings.Contains(d.screen(), "[targeted]") {
		t.Errorf("targets = %v, want a plan of everything:\n%s", targets, d.screen())
	}
	d.drain(d.key('a'))
	d.expect(t, "apply")
	if len(svc.PlanCalls) != before+1 {
		t.Error("a planned again, want the new plan to be current")
	}
}
