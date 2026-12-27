package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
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
	}
	for name, tc := range changes {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			svc.WorkspaceFn = func(context.Context) (string, error) { return "staging", nil }
			d := newRoutedApp(t, svc, "plan")
			d.app.standalone.Activate = activatePlan
			change := tc.start(d)

			d.drain(d.send(workspaceLoadedMsg{workspace: sdk.NewWorkspace("staging")}))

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
