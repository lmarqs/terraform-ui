package state

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// listFrame is the root frame for the state plugin's resource list.
// It handles navigation, inspect, pin, delete, edit, and entering filter mode.
type listFrame struct {
	plugin *Plugin
}

func (f *listFrame) ID() string { return "list" }

func (f *listFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}
	f.plugin.inspectErr = ""

	if f.plugin.status != sdk.StatusDone && needsRows(keyMsg.String()) {
		return f, nil
	}
	if f.plugin.mutating && runsTerraform(keyMsg.String()) {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		return f, func() tea.Msg { return sdk.DeactivateMsg{} }
	case "ctrl+r":
		if f.plugin.status != sdk.StatusLoading {
			return f, f.plugin.Refresh()
		}
	case "u":
		if f.plugin.status == sdk.StatusError && f.plugin.lockInfo != nil {
			return f, func() tea.Msg { return sdk.NavigateMsg{PluginID: "forceunlock"} }
		}
	case "d":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestDelete(r.Address)
		}
	case "e":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestEdit(r.Address)
		}
		// No resource under the cursor means a module row: edit the module's
		// own declaration, which SourceIndex resolves from the module path.
		node := f.plugin.list.CursorNode()
		if node != nil {
			return f, f.plugin.requestEdit(node.ModulePath)
		}
	case "m":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestMove(r.Address, false)
		}
	case "t":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{r.Address}} }
		}
	case "T":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: []string{r.Address}} }
		}
	case "n":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.ImportRequestMsg{Address: r.Address} }
		}
	case "!":
		if f.plugin.HasPins() {
			targets, _ := f.plugin.actionTargets()
			f.plugin.stack.Push(f.plugin.buildActionFrame(targets[0], true))
		}
	default:
		cmd, _ := f.plugin.list.HandleKey(keyMsg)
		return f, cmd
	}
	return f, nil
}

// needsRows reports whether key targets the cursor row or the pinned rows, or filters
// them. The rows outlive a failed or running operation, whose view hides them.
func needsRows(key string) bool {
	switch key {
	case "enter", "i", " ", "d", "e", "m", "t", "T", "n", "!", "/":
		return true
	}
	return false
}

// runsTerraform reports whether key starts a terraform command or leads to one,
// besides inspect, which InspectSelected refuses itself so that Enter still folds
// a module row.
func runsTerraform(key string) bool {
	switch key {
	case "ctrl+r", "d", "m", "t", "T", "n", "!":
		return true
	}
	return false
}

func (f *listFrame) View(width, height int) string {
	return f.plugin.View(width, height)
}

func (f *listFrame) Hints() []sdk.KeyHint {
	switch f.plugin.status {
	case sdk.StatusIdle:
		return ((sdk.HintSetRefresh | sdk.HintSetQuit) &^ f.plugin.withheldHints()).Hints()
	case sdk.StatusLoading:
		return (sdk.HintSetQuit).Hints()
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetQuit).Hints()
	default:
		return f.plugin.list.Hints()
	}
}

// withheldHints are the hints of keys that State ignores or the App refuses while a mutation runs.
func (e *Plugin) withheldHints() sdk.HintSet {
	if !e.mutating {
		return 0
	}
	return sdk.HintSetInspect | sdk.HintSetRefresh | sdk.HintSetPin | sdk.HintSetClearPins
}

// detailFrame handles key routing for the resource detail/inspect view.
type detailFrame struct {
	plugin *Plugin
	reveal func(name string) string // as in sdk.ResourceDetail
}

func (f *detailFrame) ID() string { return "inspect" }

func (f *detailFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if f.plugin.mutating && runsTerraform(keyMsg.String()) {
		return f, nil
	}

	address := f.plugin.detail.Address()
	switch keyMsg.String() {
	case "esc":
		f.plugin.detail.Close()
		return nil, nil
	case "d":
		return f, f.plugin.requestDelete(address)
	case "e":
		return f, f.plugin.requestEdit(address)
	case "m":
		return f, f.plugin.requestMove(address, false)
	case "t":
		return f, func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{address}} }
	case "T":
		return f, func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: []string{address}} }
	case "n":
		return f, func() tea.Msg { return sdk.ImportRequestMsg{Address: address} }
	case "x":
		f.revealNext()
		return f, nil
	default:
		cmd, _ := f.plugin.detail.HandleKey(keyMsg)
		return f, cmd
	}
}

// revealNext hides the revealed attribute and shows the value of the next one.
func (f *detailFrame) revealNext() {
	detail := f.plugin.detail
	name := detail.RevealNext()
	if name == "" {
		return
	}
	f.plugin.Log.Debug("state.reveal", "address", detail.Address(), "attribute", name)
	detail.SetText(ui.VisibleText(f.reveal(name)))
	detail.ScrollToPrefix(topLevelKey(name))
}

func (f *detailFrame) View(width, height int) string {
	return f.plugin.renderDetail(width, height)
}

func (f *detailFrame) Hints() []sdk.KeyHint {
	return f.plugin.detail.Hints(f.plugin.withheldHints())
}
