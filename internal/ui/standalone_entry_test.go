package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

func activatePlan(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{}) }

// quits reports whether cmd ends the program.
func quits(cmd tea.Cmd) bool {
	return slices.Contains(results(cmd), tea.Msg(tea.QuitMsg{}))
}

// newStandaloneInit returns `tfui init` on its form.
func newStandaloneInit(t *testing.T) *appDriver {
	t.Helper()
	d := newRoutedApp(t, listService(), "init")
	d.app.standalone.Activate = func(p sdk.Plugin) tea.Cmd { return p.(*tfuiinit.Plugin).Activate(tfuiinit.Input{}) }
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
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
