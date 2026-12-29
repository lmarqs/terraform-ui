package plan

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// listFrame is the root frame for the plan plugin's change list.
type listFrame struct {
	plugin *Plugin
}

func (f *listFrame) ID() string { return "list" }

func (f *listFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if f.plugin.status == sdk.StatusIdle && keyMsg.String() == "enter" {
		return f, f.plugin.Activate(f.plugin.input)
	}
	if f.plugin.status != sdk.StatusDone && needsRows(keyMsg.String()) {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		return f, func() tea.Msg { return sdk.DeactivateMsg{} }
	case "/":
		if _, total := f.plugin.Count(); total > 0 {
			cmd, _ := f.plugin.list.HandleKey(keyMsg)
			return f, cmd
		}
	case "a":
		if f.plugin.answersApply() {
			return f, f.plugin.requestApply()
		}
	case "A":
		if f.plugin.answersApply() {
			return f, f.plugin.requestAutoApply()
		}
	case "t":
		change := f.plugin.SelectedChange()
		if change != nil {
			return f, func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{change.Resource.Address}} }
		}
	case "T":
		change := f.plugin.SelectedChange()
		if change != nil {
			return f, func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: []string{change.Resource.Address}} }
		}
	case "e":
		change := f.plugin.SelectedChange()
		if change != nil {
			return f, func() tea.Msg { return sdk.EditRequestMsg{Addresses: []string{change.Resource.Address}} }
		}
	case "u":
		if f.plugin.status == sdk.StatusError && f.plugin.lockInfo != nil {
			return f, func() tea.Msg { return sdk.NavigateMsg{PluginID: "forceunlock"} }
		}
	case "l":
		if f.plugin.lastStream != nil {
			if !f.plugin.Busy() {
				f.plugin.lastStream.End()
			}
			f.plugin.stack.Push(f.plugin.lastStream)
		}
	case "ctrl+r":
		if (f.plugin.status == sdk.StatusError || f.plugin.status == sdk.StatusDone) && f.plugin.refreshable() {
			return f, f.plugin.Refresh()
		}
	case "c":
		if f.plugin.offersModes() {
			f.plugin.stack.Push(f.plugin.buildModeFrame())
		}
	case "!":
		if f.plugin.PinnedCount() > 0 && !f.plugin.Busy() {
			f.plugin.stack.Push(f.plugin.buildActionFrame(true))
		}
	default:
		cmd, _ := f.plugin.list.HandleKey(keyMsg)
		return f, cmd
	}
	return f, nil
}

// needsRows reports whether key targets the cursor row or filters the rows, which outlive
// a failed or cancelled re-plan whose view hides them. "!" targets the pins, so a
// failed plan still opens its palette.
func needsRows(key string) bool {
	switch key {
	case "enter", "i", " ", "t", "T", "e", "/":
		return true
	}
	return false
}

func (f *listFrame) View(width, height int) string {
	return f.plugin.View(width, height)
}

func (f *listFrame) Hints() []sdk.KeyHint {
	withheld := f.plugin.withheldHints()
	switch f.plugin.status {
	case sdk.StatusIdle:
		return []sdk.KeyHint{{Key: "Enter", Description: "plan"}, sdk.HintQuit}
	case sdk.StatusLoading:
		return (sdk.HintSetQuit).Hints()
	case sdk.StatusError:
		return ((sdk.HintSetRetry | sdk.HintSetQuit) &^ withheld).Hints()
	case sdk.StatusDone:
		hints := f.plugin.list.Hints()
		if _, total := f.plugin.Count(); total == 0 {
			hints = ((sdk.HintSetRefresh | sdk.HintSetQuit) &^ withheld).Hints()
		}
		if f.plugin.lastStream != nil {
			hints = append(hints, sdk.KeyHint{Key: "l", Description: "log"})
		}
		return hints
	default:
		return (sdk.HintSetQuit).Hints()
	}
}

// withheldHints are the hints of ctrl+r for a plan that cannot be read again.
func (e *Plugin) withheldHints() sdk.HintSet {
	if e.refreshable() {
		return 0
	}
	return sdk.HintSetRefresh | sdk.HintSetRetry
}

// detailFrame handles key routing for the plan change detail/inspect view.
type detailFrame struct {
	plugin *Plugin
}

func (f *detailFrame) ID() string { return "inspect" }

func (f *detailFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		f.plugin.detail.Close()
		return nil, nil
	case "x":
		return f, f.plugin.revealNext()
	case "e":
		address := f.plugin.detail.Address()
		return f, func() tea.Msg { return sdk.EditRequestMsg{Addresses: []string{address}} }
	default:
		cmd, _ := f.plugin.detail.HandleKey(keyMsg)
		return f, cmd
	}
}

func (f *detailFrame) View(width, height int) string {
	return f.plugin.renderDetail(width, height)
}

func (f *detailFrame) Hints() []sdk.KeyHint { return f.plugin.detail.Hints(0) }
