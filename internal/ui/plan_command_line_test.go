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
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// commandLine is the input of `tfui plan -target=… -lock=false -lock-timeout=9s`, whose
// lock flags are sessionLock.
var commandLine = tfuiplan.Input{Targets: []string{web}}

// newCommandLinePlanApp returns the App of `tfui plan` with commandLine, and the
// command of its first plan, which the caller runs.
func newCommandLinePlanApp(t *testing.T, svc *sdktest.MockService) (*appDriver, tea.Cmd) {
	t.Helper()
	d := newRoutedApp(t, svc, "plan")
	d.app.cfg.CommandFlags = sessionLock
	logSettings(svc)
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiplan.Plugin).Activate(commandLine)
	}
	return d, d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault))
}

// failFirstPlan makes svc's first plan fail with err, and the later ones succeed.
func failFirstPlan(svc *sdktest.MockService, err error) {
	plan := svc.PlanFn
	svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		if len(svc.PlanCalls) == 1 {
			return nil, err
		}
		return plan(ctx, opts)
	}
}

// assertCommandLinePlan checks that the latest of the plans ran with commandLine
// and that the screen says it is targeted.
func assertCommandLinePlan(t *testing.T, d *appDriver, svc *sdktest.MockService, plans int) {
	t.Helper()
	d.expect(t, "plan")
	if len(svc.PlanCalls) != plans {
		t.Fatalf("plans = %d, want %d:\n%s", len(svc.PlanCalls), plans, d.screen())
	}
	got := svc.PlanCalls[plans-1]
	bound := d.app.holder.current.Service.(*boundService).log.of("plan")
	if len(bound) != plans {
		t.Fatalf("%d of %d plans ran on the Service of a Context", len(bound), plans)
	}
	settings := bound[plans-1]
	if !slices.Equal(got.Targets, commandLine.Targets) || settings.Lock != sessionLock.Lock || settings.LockTimeout != sessionLock.LockTimeout {
		t.Errorf("plan %d ran with targets %v, lock %v, lock timeout %q; want %v, %v, %q",
			plans, got.Targets, settings.Lock, settings.LockTimeout, commandLine.Targets, sessionLock.Lock, sessionLock.LockTimeout)
	}
	if screen := d.screen(); !strings.Contains(screen, "[targeted]") {
		t.Errorf("the screen does not say the plan is targeted:\n%s", screen)
	}
}

func TestPlanCommandLine_GivenAFailedPlan_WhenRefreshed_ShouldPlanWithItAgain(t *testing.T) {
	svc := listService()
	failFirstPlan(svc, errors.New("no credentials"))
	d, first := newCommandLinePlanApp(t, svc)
	d.drain(first)

	d.drain(d.press(tea.KeyCtrlR))

	assertCommandLinePlan(t, d, svc, 2)
}

func TestPlanCommandLine_GivenACancelledPlan_WhenRefreshed_ShouldPlanWithItAgain(t *testing.T) {
	svc := listService()
	d, _ := newCommandLinePlanApp(t, svc)
	plan, _ := d.app.registry.ByID("plan")
	plan.(*tfuiplan.Plugin).Cancel()

	d.drain(d.press(tea.KeyCtrlR))

	assertCommandLinePlan(t, d, svc, 1)
}

func TestPlanCommandLine_GivenAPinnedResource_WhenRefreshed_ShouldKeepTheLockFlags(t *testing.T) {
	svc := listService()
	d, first := newCommandLinePlanApp(t, svc)
	d.drain(first)

	d.pin(web)
	d.drain(d.press(tea.KeyCtrlR))

	assertCommandLinePlan(t, d, svc, 2)
}

func TestPlanCommandLine_GivenAStateLock_WhenUnlocked_ShouldPlanWithItAgain(t *testing.T) {
	svc := listService()
	failFirstPlan(svc, errors.New(lockError))
	d, first := newCommandLinePlanApp(t, svc)
	d.drain(first)

	d.drain(d.key('u'))
	d.expect(t, "forceunlock")
	d.drain(d.key('y'))
	d.drain(d.press(tea.KeyEsc))

	if len(svc.ForceUnlockCalls) != 1 {
		t.Fatalf("setup: unlocks = %v, want 1", svc.ForceUnlockCalls)
	}
	assertCommandLinePlan(t, d, svc, 2)
}

func TestPlanCommandLine_GivenAFailedApply_WhenAskedToApplyAgain_ShouldPlanWithItAgain(t *testing.T) {
	svc := listService()
	svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return errors.New("quota exceeded") }
	d, first := newCommandLinePlanApp(t, svc)
	d.drain(first)
	d.drain(d.key('a'))
	d.drain(d.key('y'))
	d.drain(d.press(tea.KeyEsc))

	d.drain(d.key('a'))

	if len(svc.ApplyCalls) != 1 {
		t.Fatalf("setup: applies = %d, want 1", len(svc.ApplyCalls))
	}
	assertCommandLinePlan(t, d, svc, 2)
}

func TestPlanCommandLine_GivenAPlannedResource_WhenTaintedOrUntainted_ShouldLockAsTheCommandLineSays(t *testing.T) {
	for key, verb := range map[rune]string{'t': "taint", 'T': "untaint"} {
		t.Run(verb, func(t *testing.T) {
			svc := listService()
			d, first := newCommandLinePlanApp(t, svc)
			d.drain(first)
			log := d.app.holder.current.Service.(*boundService).log

			d.drain(d.key(key))
			d.expect(t, verb)
			d.drain(d.key('y'))

			ran := log.of(verb)
			if len(ran) != 1 || len(svc.TaintCalls)+len(svc.UntaintCalls) != 1 {
				t.Fatalf("%s ran %d times, want once:\n%s", verb, len(ran), d.screen())
			}
			if ran[0].Lock != sessionLock.Lock || ran[0].LockTimeout != sessionLock.LockTimeout {
				t.Errorf("%s ran with lock %v, lock timeout %q; want %v, %q", verb, ran[0].Lock, ran[0].LockTimeout, sessionLock.Lock, sessionLock.LockTimeout)
			}
		})
	}
}

// No user path gives Reopen an input: a verb's session opens none of these views,
// and the full TUI has no command line. The test injects one to guard Reopen.
func TestPlanCommandLine_GivenAnAnalysisViewOverAnInvalidatedPlan_WhenPlanIsAskedFor_ShouldPlanWithIt(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.app.cfg.CommandFlags = sessionLock
			logSettings(svc)
			d.drain(d.app.bus.Dispatch(d.app.replaceContext(d.app.startupContext(sdk.WorkspaceDefault), sdk.ContextSwitched)()))
			d.visit("plan")
			plan, _ := d.app.registry.ByID("plan")
			d.drain(plan.(*tfuiplan.Plugin).Activate(commandLine))
			d.deliver(sdk.PlanInvalidatedEvent{})
			d.drain(d.key(key))
			d.expect(t, analysis)
			before := len(svc.PlanCalls)

			d.visit("plan")

			assertCommandLinePlan(t, d, svc, before+1)
		})
	}
}
