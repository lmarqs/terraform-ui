package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

const gone = "aws_instance.gone"

// newUnchangedPlanApp plans with the pins, of which the plan changes none, so that the
// App unpins them all.
func newUnchangedPlanApp(t *testing.T, input tfuiplan.Input, pins ...string) (*appDriver, *sdktest.MockService) {
	t.Helper()
	svc := listService()
	d := newRoutedApp(t, svc, "plan")
	d.app.startupPins = pins
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(input) }
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
	if targets := svc.PlanCalls[0].Targets; !slices.Equal(targets, pins) || d.app.holder.current.Pins.HasAny() {
		t.Fatalf("setup: targets = %q, pins left = %q; want every pin planned and pruned", targets, d.app.holder.current.Pins)
	}
	return d, svc
}

func (d *appDriver) pressAll(keys string) {
	for _, key := range keys {
		d.drain(d.key(key))
	}
}

func assertPlanned(t *testing.T, d *appDriver, svc *sdktest.MockService, destroy bool, targets ...string) {
	t.Helper()
	got := svc.PlanCalls[len(svc.PlanCalls)-1]
	if got.Destroy != destroy || !slices.Equal(got.Targets, targets) {
		t.Errorf("planned with destroy %t, targets %q; want %t, %q", got.Destroy, got.Targets, destroy, targets)
	}
	screen := d.screen()
	if strings.Contains(screen, "[destroy]") != destroy || strings.Contains(screen, "[targeted]") != (len(targets) > 0) {
		t.Errorf("labels do not match destroy %t, targets %q:\n%s", destroy, targets, screen)
	}
}

func TestModeKey_GivenPinsThatThePlanPruned_ShouldDestroyOnlyThem(t *testing.T) {
	for _, pins := range [][]string{{gone}, {gone, "aws_instance.old"}} {
		d, svc := newUnchangedPlanApp(t, tfuiplan.Input{}, pins...)

		d.pressAll("cd")

		assertPlanned(t, d, svc, true, pins...)
		d.drain(d.press(tea.KeyCtrlR))
		assertPlanned(t, d, svc, true, pins...)
		d.pressAll("cn")
		assertPlanned(t, d, svc, false)
		d.pressAll("cd")
		assertPlanned(t, d, svc, true, pins...)
	}
}

func TestModeKey_GivenSomePinsLeftAfterAPrune_ShouldDestroyOnlyThose(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pin(web, gone)
	d.drain(d.press(tea.KeyCtrlR))

	d.pressAll("cd")

	assertPlanned(t, d, svc, true, web)
}

func TestDestroyFlag_GivenPinsThatThePlanPruned_WhenPlannedAgain_ShouldStillCoverThem(t *testing.T) {
	for name, again := range map[string]func(d *appDriver){
		"ctrl+r":                func(d *appDriver) { d.drain(d.press(tea.KeyCtrlR)) },
		"invalidated, then a":   func(d *appDriver) { d.deliver(sdk.PlanInvalidatedEvent{}); d.pressAll("a") },
		"invalidated, then c d": func(d *appDriver) { d.deliver(sdk.PlanInvalidatedEvent{}); d.pressAll("cd") },
	} {
		t.Run(name, func(t *testing.T) {
			d, svc := newUnchangedPlanApp(t, tfuiplan.Input{Mode: tfuiplan.Mode{Destroy: true}}, gone)

			again(d)

			if len(svc.PlanCalls) != 2 {
				t.Fatalf("plans = %d, want 2", len(svc.PlanCalls))
			}
			assertPlanned(t, d, svc, true, gone)
		})
	}
}

// The user can end the scope that the pruned pins leave, whatever ran since.
func TestModeKey_GivenPrunedPins_WhenTheUserChangesThePins_ShouldForgetThem(t *testing.T) {
	unpin := func(d *appDriver) { d.drain(d.press(tea.KeyCtrlU)) }
	for name, tc := range map[string]struct {
		change func(d *appDriver)
		want   []string
	}{
		"ctrl+u":                          {unpin, nil},
		"ctrl+u after a destroy plan":     {func(d *appDriver) { d.pressAll("cd"); unpin(d) }, nil},
		"ctrl+u after an invalidation":    {func(d *appDriver) { d.deliver(sdk.PlanInvalidatedEvent{}); unpin(d) }, nil},
		"ctrl+u after a plan of all":      {func(d *appDriver) { d.drain(d.press(tea.KeyCtrlR)); unpin(d) }, nil},
		"ctrl+u after a refresh-only one": {func(d *appDriver) { d.pressAll("cdcr"); unpin(d) }, nil},
		"another pin":                     {func(d *appDriver) { d.pin(web) }, []string{web}},
		"a pin set and removed":           {func(d *appDriver) { d.pin(web); d.pin(web) }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			d, svc := newUnchangedPlanApp(t, tfuiplan.Input{}, gone)

			tc.change(d)
			d.pressAll("cd")

			assertPlanned(t, d, svc, true, tc.want...)
		})
	}
}

func TestModeKey_GivenPrunedPins_WhenTheContextSwitches_ShouldForgetThem(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pin(gone)
	d.drain(d.press(tea.KeyCtrlR))

	d.drain(d.switchContext(svc))
	d.drain(d.press(tea.KeyEnter))
	d.pressAll("cd")

	assertPlanned(t, d, svc, true)
}

func TestAutoApply_GivenADestroyPlanFromTheKey_ShouldNotApplyBeforeY(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pressAll("cdA")

	assertConfirms(t, d, true)
	if len(svc.ApplyCalls) != 0 {
		t.Fatal("A applied a destroy plan without a question")
	}
	d.pressAll("n")
	d.expect(t, "plan")
	assertPlanned(t, d, svc, true)
	d.pressAll("A")
	assertConfirms(t, d, true)
	if len(svc.PlanCalls) != 2 {
		t.Errorf("plans = %d, want the cancelled confirmation to keep the plan", len(svc.PlanCalls))
	}

	d.pressAll("y")

	assertAppliedPlan(t, svc, true)
}

// The pins are the App's to end after an apply, also those it pruned before.
func TestPlan_GivenAnAppliedDestroyPlanFromTheKey_WhenPlanOpens_ShouldPlanEverythingNormally(t *testing.T) {
	for name, pinned := range map[string]bool{"unpinned": false, "pruned pins": true} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			var targets []string
			if pinned {
				targets = []string{gone}
				d.pin(gone)
				d.drain(d.press(tea.KeyCtrlR))
			}
			d.pressAll("cd")
			assertPlanned(t, d, svc, true, targets...)
			d.pressAll("ay")
			if len(svc.ApplyCalls) != 1 {
				t.Fatalf("setup: applies = %d", len(svc.ApplyCalls))
			}

			d.pressAll("qp")

			assertPlanned(t, d, svc, false)
			d.pressAll("cd")
			assertPlanned(t, d, svc, true)
		})
	}
}

func TestPlan_GivenARefreshOnlyFlagAndADestroyFromTheKey_WhenAResourceIsTainted_ShouldPlanRefreshOnly(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "plan")
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{Mode: tfuiplan.Mode{Refresh: sdk.RefreshOnly}})
	}
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
	d.pressAll("cd")
	assertPlanned(t, d, svc, true)

	d.pressAll("ty")
	if len(svc.TaintCalls) != 1 {
		t.Fatalf("setup: taints = %d:\n%s", len(svc.TaintCalls), d.screen())
	}
	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "plan")
	d.pressAll("a")

	if got := svc.PlanCalls[len(svc.PlanCalls)-1]; got.Destroy || got.Refresh != sdk.RefreshOnly {
		t.Errorf("planned with destroy %t, refresh %v; want refresh-only", got.Destroy, got.Refresh)
	}
	if screen := d.screen(); !strings.Contains(screen, "[refresh-only]") || strings.Contains(screen, "[destroy]") {
		t.Errorf("wrong label:\n%s", screen)
	}
}

func TestModeFrame_WhenQIsPressed_ShouldOnlyCloseIt(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	before := d.screen()

	d.pressAll("c")
	if !strings.Contains(d.screen(), "Plan mode") {
		t.Fatalf("setup: no frame:\n%s", d.screen())
	}
	d.pressAll("q")

	d.expect(t, "plan")
	if after := d.screen(); after != before || len(svc.PlanCalls) != 1 {
		t.Errorf("plans = %d, screen =\n%s\nwant\n%s", len(svc.PlanCalls), after, before)
	}
}

func TestModeFrame_GivenAnAnalysisViewOverIt_WhenAPlanIsInvalidated_ShouldClose(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.pressAll("cR")
	d.expect(t, "risk")

	d.deliver(sdk.PlanInvalidatedEvent{})
	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "plan")
	if strings.Contains(d.screen(), "Plan mode") {
		t.Errorf("the frame outlived its plan:\n%s", d.screen())
	}
}

func TestPlanDestroyTape_ShouldRecordTheDestroyPlan(t *testing.T) {
	tape, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "tapes", "macro", "plan_destroy.tape"))
	if err != nil {
		t.Fatal(err)
	}
	svc := terraform.NewMacroService("terraform", nil, "/infra")
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(svc, nil)

	replay(t, NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil), string(tape))

	commands := svc.Commands()
	if len(commands) != 2 {
		t.Fatalf("recorded %d commands, want two plans", len(commands))
	}
	for i, destroys := range []bool{false, true} {
		if got := commands[i]; got.Verb != "plan" || slices.Contains(got.Flags, "-destroy") != destroys {
			t.Errorf("command %d = %s %q, want a plan with -destroy %t", i, got.Verb, got.Flags, destroys)
		}
	}
}

func TestDestroyFromTheKey_WhenTheUserUnpinsItsTargets_ShouldPlanNormallyNext(t *testing.T) {
	for name, arrange := range map[string]func(t *testing.T) (*appDriver, *sdktest.MockService, string){
		"remembered pin": func(t *testing.T) (*appDriver, *sdktest.MockService, string) {
			d, svc := newUnchangedPlanApp(t, tfuiplan.Input{}, gone)
			return d, svc, gone
		},
		"live pin": func(t *testing.T) (*appDriver, *sdktest.MockService, string) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.pin(web)
			return d, svc, web
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, svc, target := arrange(t)
			d.pressAll("cd")
			assertPlanned(t, d, svc, true, target)

			d.drain(d.press(tea.KeyCtrlU))
			assertPlanned(t, d, svc, true, target)
			d.drain(d.press(tea.KeyCtrlR))
			assertPlanned(t, d, svc, false)

			d.pressAll("c")
			if !strings.Contains(d.screen(), "covers every resource") {
				t.Errorf("the frame does not say what a destroy covers:\n%s", d.screen())
			}
			d.pressAll("d")
			assertPlanned(t, d, svc, true)
		})
	}
}

func TestModeFrame_WhenAnInvalidationClosedIt_ShouldNotTakeTheKeyThatFollows(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pressAll("c")

	d.deliver(sdk.PlanInvalidatedEvent{})
	d.pressAll("d")

	d.expect(t, "plan")
	if len(svc.PlanCalls) != 1 || strings.Contains(d.screen(), "Plan mode") {
		t.Errorf("plans = %d, want no run and no frame:\n%s", len(svc.PlanCalls), d.screen())
	}
}

func TestDestroyFromTheKey_WhenItsLockIsForced_ShouldPlanNormallyNext(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	list := svc.PlanFn
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return nil, errors.New(lockError) }
	d.pressAll("cd")
	if screen := d.screen(); !strings.Contains(screen, "[destroy]") || !strings.Contains(screen, "force-unlock") {
		t.Fatalf("setup: no lock on a destroy run:\n%s", screen)
	}
	svc.PlanFn = list

	d.pressAll("uy")
	if len(svc.ForceUnlockCalls) != 1 {
		t.Fatalf("setup: unlocks = %d:\n%s", len(svc.ForceUnlockCalls), d.screen())
	}
	d.visit("plan")

	assertPlanned(t, d, svc, false)
}
