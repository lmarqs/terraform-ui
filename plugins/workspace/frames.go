package workspace

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// listFrame is the root frame for the workspaces plugin.
type listFrame struct {
	plugin *Plugin
}

func (f *listFrame) ID() string { return "list" }

func (f *listFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if move := ui.MoveFor(keyMsg); move != ui.MoveNone && f.plugin.status == sdk.StatusDone {
		f.plugin.Move(move)
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		if f.plugin.changing {
			// The App cancels a plugin that deactivates.
			return f, nil
		}
		return f, func() tea.Msg { return sdk.DeactivateMsg{} }
	case "enter":
		if !f.plugin.idle() {
			return f, nil
		}
		return f, f.plugin.SwitchToSelected()
	case "s":
		if !f.plugin.idle() {
			return f, nil
		}
		return f, f.plugin.SelectCurrent()
	case "n":
		if !f.plugin.idle() {
			return f, nil
		}
		p := f.plugin
		return f, func() tea.Msg {
			return sdk.RequestInputMsg{
				Request: sdk.InputText("New workspace:", "", func(name string) tea.Cmd {
					if name == "" || !isValidWorkspaceName(name) {
						return nil
					}
					return p.startCreate(name)
				}),
			}
		}
	case "d":
		if !f.plugin.idle() {
			return f, nil
		}
		ws := f.plugin.SelectedWorkspace()
		if ws == "" || ws == f.plugin.current || ws == "default" {
			return f, nil
		}
		p := f.plugin
		confirm := frames.NewConfirmFrame(
			fmt.Sprintf(`Delete workspace "%s"?`, sdk.EscapeOperand(ws)),
			func() tea.Cmd { return p.deleteWorkspace(ws) },
			nil,
		)
		f.plugin.stack.Push(confirm)
		return f, nil
	case "ctrl+r":
		if f.plugin.idle() || (f.plugin.status == sdk.StatusError && !f.plugin.changing) {
			return f, f.plugin.Refresh()
		}
	}
	return f, nil
}

func (f *listFrame) View(width, height int) string {
	return f.plugin.View(width, height)
}

func (f *listFrame) Hints() []sdk.KeyHint {
	switch f.plugin.status {
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetQuit).Hints()
	case sdk.StatusDone:
		if !f.plugin.idle() {
			return (sdk.HintSetQuit).Hints()
		}
		set := sdk.HintSetSelect | sdk.HintSetRefresh | sdk.HintSetQuit
		return set.Hints()
	default:
		return (sdk.HintSetQuit).Hints()
	}
}
