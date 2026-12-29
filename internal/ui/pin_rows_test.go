package ui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// pinRows pins the addresses in the view on the screen. State keeps its own pins, so there
// it presses Space on each row; anywhere else the pins are those of Plan.
func pinRows(app *App, addresses ...string) {
	state, ok := app.nav.Active().(*tfuistate.Plugin)
	if !ok {
		pinPlan(app, addresses...)
		return
	}
	press := func(key tea.KeyMsg) {
		model, cmd := app.Update(key)
		*app = model.(App)
		drainPolicyAppCommand(app, cmd)
	}
	top := tea.KeyMsg{Type: tea.KeyHome}
	for _, address := range addresses {
		press(top)
		for _, rows := state.CursorPosition(); state.SelectedResource().Address != address; rows-- {
			if rows == 0 {
				panic("State lists no " + address)
			}
			press(tea.KeyMsg{Type: tea.KeyDown})
		}
		press(tea.KeyMsg{Type: tea.KeySpace})
	}
	press(top)
}

// pinPlan pins the addresses in the Context, whatever view is on the screen.
func pinPlan(app *App, addresses ...string) {
	drainPolicyAppCommand(app, func() tea.Msg { return sdk.PinToggleRequestMsg{Addresses: addresses} })
}

// pinCount is how many pins the title of the view on the screen counts.
func pinCount(app App) int {
	if view, ok := app.nav.Active().(sdk.Pinnable); ok {
		return view.PinnedCount()
	}
	return 0
}

func (s *stateActionsApp) pin(addresses ...string) { pinRows(&s.app, addresses...) }

func (d *appDriver) pin(addresses ...string) { pinRows(&d.app, addresses...) }

func (d *appDriver) pinPlan(addresses ...string) { pinPlan(&d.app, addresses...) }

// withMissing returns the listed addresses and those of the pins that are not among them.
func withMissing(listed, pins []string) []string {
	all := slices.Clone(listed)
	for _, pin := range pins {
		if !slices.Contains(listed, pin) {
			all = append(all, pin)
		}
	}
	return all
}
