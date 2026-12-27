package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

func activatePlan(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{}) }

// Home takes keys before terraform names the selected workspace, so a change can
// run by then. The entry command starts once that change has ended.
func TestStandalone_GivenAChangeStartedBeforeTheWorkspaceIsKnown_WhenTheWorkspaceLoads_ShouldStartTheEntryOnceTheChangeEnds(t *testing.T) {
	changes := map[string]struct {
		view  string
		start func(d *appDriver) tea.Cmd
		// closeLog presses the q that only closes the log above the view.
		closeLog bool
	}{
		"taint": {view: "taint", start: func(d *appDriver) tea.Cmd {
			d.drain(d.key('s'))
			d.drain(d.key('t'))
			return d.key('y')
		}},
		"state rm": {view: "state", start: func(d *appDriver) tea.Cmd {
			d.drain(d.key('s'))
			d.drain(d.key('d'))
			return d.key('y')
		}},
		"init": {view: "init", closeLog: true, start: func(d *appDriver) tea.Cmd {
			d.drain(d.key('i'))
			return d.press(tea.KeyEnter)
		}},
		"workspace": {view: "workspace", start: func(d *appDriver) tea.Cmd {
			d.drain(d.key('w'))
			d.key('j')
			return d.press(tea.KeyEnter)
		}},
	}
	for name, tc := range changes {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			selected := "staging"
			if name == "workspace" {
				selected = "default" // the change selects staging
			}
			svc.WorkspaceFn = func(context.Context) (string, error) { return selected, nil }
			svc.WorkspaceSelectFn = func(_ context.Context, name string) error { selected = name; return nil }
			d := newRoutedApp(t, svc, "plan")
			d.app.standalone.Activate = activatePlan
			loaded := workspaceLoadedMsg{workspace: sdk.NewWorkspace(selected)}
			change := tc.start(d)

			d.drain(d.send(loaded))

			d.expect(t, tc.view)
			if p, _ := d.app.registry.ByID(tc.view); !isBusy(p) {
				t.Errorf("%s is no longer busy", tc.view)
			}
			if len(svc.PlanCalls) != 0 {
				t.Errorf("plans = %d, want none beside the change", len(svc.PlanCalls))
			}
			if tc.closeLog {
				d.key('q')
			}
			d.key('q')
			if !strings.Contains(d.app.commandError, "is running") {
				t.Errorf("error = %q, want q refused while the change runs", d.app.commandError)
			}

			d.drain(change)

			d.expect(t, "plan")
			if screen := d.screen(); !strings.Contains(screen, web) {
				t.Errorf("want the plan, with %q:\n%s", web, screen)
			}
			if len(svc.PlanCalls) != 1 {
				t.Errorf("plans = %d, want 1", len(svc.PlanCalls))
			}
			if got := d.app.holder.current.Workspace.String(); got != "staging" {
				t.Errorf("workspace = %q, want staging", got)
			}
		})
	}
}

func TestStandalone_GivenAnAnalysisViewPlansBeforeTheWorkspaceIsKnown_WhenTheWorkspaceLoads_ShouldStartTheEntryAtOnce(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "plan")
			d.app.standalone.Activate = activatePlan
			early := d.key(key)
			if p, _ := d.app.registry.ByID(analysis); !isBusy(p) {
				t.Fatalf("setup: %s runs no plan", analysis)
			}

			load := d.send(workspaceLoadedMsg{workspace: sdk.NewWorkspace("staging")})

			d.expect(t, "plan")
			d.drain(early)
			if status := statusOf(t, d.app); status != sdk.StatusLoading {
				t.Errorf("status = %v, want the entry's own plan still loading", status)
			}
			d.drain(load)
			if screen := d.screen(); !strings.Contains(screen, web) {
				t.Errorf("want the plan, with %q:\n%s", web, screen)
			}
		})
	}
}

// quits reports whether cmd ends the program.
func quits(cmd tea.Cmd) bool {
	return slices.Contains(results(cmd), tea.Msg(tea.QuitMsg{}))
}

// newStandaloneInit returns `tfui init` on its form.
func newStandaloneInit(t *testing.T) *appDriver {
	t.Helper()
	d := newRoutedApp(t, listService(), "init")
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiinit.Plugin).Activate(tfuiinit.Input{}) }
	d.drain(d.send(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault}))
	d.expect(t, "init")
	return d
}

func TestStandalone_GivenTheLastFrameOfTheVerb_WhenEscPressed_ShouldQuit(t *testing.T) {
	d := newStandaloneInit(t)

	if !quits(d.press(tea.KeyEsc)) {
		t.Errorf("Esc did not quit:\n%s", d.screen())
	}
}

func TestStandalone_GivenARunningInitOnItsForm_WhenEscPressed_ShouldKeepTheFormUntilInitEnds(t *testing.T) {
	d := newStandaloneInit(t)
	run := d.press(tea.KeyEnter)
	d.key('q')

	esc := d.press(tea.KeyEsc)

	if quits(esc) {
		t.Fatal("Esc quit while init runs")
	}
	if !strings.Contains(d.app.commandError, "init is running") {
		t.Errorf("error = %q, want the quit refused", d.app.commandError)
	}
	if screen := d.screen(); !strings.Contains(screen, "Run terraform init") {
		t.Errorf("want the form on the screen:\n%s", screen)
	}
	if p, _ := d.app.registry.ByID("init"); !isBusy(p) {
		t.Error("init is no longer busy")
	}
	d.drain(run)
	if !quits(d.follow(d.press(tea.KeyEsc))) {
		t.Errorf("Esc did not quit after init ended:\n%s", d.screen())
	}
}

// `w` is a pushed view: opened from Home before the workspace is known, it leaves
// Home to return to.
func TestStandalone_GivenAViewPushedBeforeTheWorkspaceIsKnown_WhenEscPressedOnTheEntry_ShouldQuit(t *testing.T) {
	d := newRoutedApp(t, listService(), "apply")
	d.app.standalone.EntryID = "plan"
	d.app.standalone.Activate = activatePlan
	d.drain(d.key('w'))
	d.drain(d.send(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault}))
	d.expect(t, "plan")

	esc := d.follow(d.press(tea.KeyEsc))

	if !quits(esc) {
		t.Errorf("Esc did not quit:\n%s", d.screen())
	}
}
