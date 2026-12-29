package ui

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiconsole "github.com/lmarqs/terraform-ui/plugins/console"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

func expectPlanFromHomeTargetsWeb(t *testing.T, d *appDriver, svc *sdktest.MockService) {
	t.Helper()
	d.expect(t, "")
	d.drain(d.key('p'))
	d.expect(t, "plan")
	if len(svc.PlanCalls) != 1 || !slices.Equal(svc.PlanCalls[0].Targets, []string{web}) {
		t.Errorf("plans = %+v, want one with target %s", svc.PlanCalls, web)
	}
}

func TestHome_GivenAPin_WhenPlanOpens_ShouldTargetIt(t *testing.T) {
	for name, goHome := range map[string]func(d *appDriver){
		"q": func(d *appDriver) {
			d.visit("state")
			d.drain(d.press(tea.KeySpace))
			d.drain(d.key('q'))
		},
		"esc from a view opened from home": func(d *appDriver) {
			d.pin(web)
			d.drain(d.key('o'))
			d.expect(t, "output")
			d.drain(d.press(tea.KeyEsc))
		},
		"esc from pushed workspaces": func(d *appDriver) {
			d.pin(web)
			d.drain(d.key('w'))
			d.expect(t, "workspace")
			d.drain(d.press(tea.KeyEsc))
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")

			goHome(d)

			if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
				t.Errorf("pins = %v on Home, want the pin kept", pins)
			}
			expectPlanFromHomeTargetsWeb(t, d, svc)
		})
	}
}

func TestHome_GivenARootTarget_WhenConsoleIsLeftWithEsc_ShouldPlanWithIt(t *testing.T) {
	svc := listService()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("console", tfuiconsole.New, plugin.PluginMeta{Keybinding: "~", MenuVisible: true})
	registry.Build(svc, nil)
	d := &appDriver{NewApp(config.Config{Dir: t.TempDir(), CommandFlags: sdk.TypedFlags{"-target=" + web}}, svc, registry, nil)}
	begin(d.app)
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))

	d.drain(d.key('~'))
	d.expect(t, "console")
	d.drain(d.press(tea.KeyEsc))

	expectPlanFromHomeTargetsWeb(t, d, svc)
}

func TestHome_GivenAPlanTheUserLeft_WhenItEnds_ShouldPruneOnlyThePinsItDoesNotChange(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	pins := sdk.Pins{web, "aws_instance.gone"}
	d.pin(pins...)
	running := d.press(tea.KeyCtrlR)

	d.drain(d.key('q'))
	d.expect(t, "plan")
	d.drain(d.key('q'))
	d.expect(t, "")
	if got := d.app.holder.current.Pins; !slices.Equal(got, pins) || d.app.commandError != "" {
		t.Errorf("pins = %v, commandError = %q on Home; want %v and no error", got, d.app.commandError, pins)
	}
	d.drain(running)

	if got := d.app.holder.current.Pins; !slices.Equal(got, sdk.Pins{web}) || d.app.commandError != "" {
		t.Errorf("pins = %v, commandError = %q once the plan ended; want %s and no error", got, d.app.commandError, web)
	}
}

func TestHome_GivenAnApplyTheUserLeft_WhenItEnds_ShouldEndThePins(t *testing.T) {
	for name, err := range map[string]error{"applied": nil, "failed": errors.New("apply failed")} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return err }
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.pin(web)
			d.drain(d.press(tea.KeyCtrlR))
			d.drain(d.key('a'))
			running := d.key('y')

			for d.app.nav.Active() != nil {
				d.drain(d.key('q'))
			}
			if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
				t.Errorf("pins = %v while the apply runs, want the pin kept", pins)
			}
			d.drain(running)

			if len(svc.ApplyCalls) != 1 {
				t.Fatalf("applies = %d, want 1", len(svc.ApplyCalls))
			}
			if pins := d.app.holder.current.Pins; pins.HasAny() {
				t.Errorf("pins = %v once the apply ended, want none", pins)
			}
		})
	}
}

func TestQuitKey_GivenHostPlanRunning_ShouldGoHomeWithThePinsAndNoError(t *testing.T) {
	for _, tc := range []struct {
		name string
		pins sdk.Pins
	}{
		{"nothing pinned", nil},
		{"pinned address", sdk.Pins{"aws_db_instance.database"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newPendingAssessmentApp(t, "blastradius", false)
			app.holder.current = app.holder.current.WithPins(tc.pins)
			view := app.ActivePlugin().(sdk.Statusable)

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
			app = model.(App)
			drainPolicyAppCommand(&app, cmd)

			if app.ActivePlugin() != nil || view.Status() != sdk.StatusLoading {
				t.Fatalf("active=%v status=%v; want Home with the host plan still running", app.ActivePlugin(), view.Status())
			}
			if app.commandError != "" {
				t.Errorf("commandError = %q, want none", app.commandError)
			}
			if got := app.holder.current.Pins; !slices.Equal(got, tc.pins) {
				t.Errorf("pins = %v, want %v kept", got, tc.pins)
			}
		})
	}
}
