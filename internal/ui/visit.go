package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// visit identifies the view on the screen from the time the user opens it or returns
// to it. The number tells it from an earlier visit to the same view.
type visit struct {
	view   string
	number uint64
}

func (a App) visit() visit {
	if a.activePlugin == nil {
		return visit{number: a.visits}
	}
	return visit{view: a.activePlugin.ID(), number: a.visits}
}

// visitRequestMsg carries a request to leave, cover or prompt over the view that
// was on the screen when it was made. The user can open another view before it
// arrives, and it must not act on that one.
type visitRequestMsg struct {
	visit   visit
	request tea.Msg
}

// forVisit ties the view requests that cmd returns to v.
func forVisit(v visit, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for i := range msg {
				msg[i] = forVisit(v, msg[i])
			}
			return msg
		case sdk.DeactivateMsg, sdk.NavigateMsg, sdk.RequestInputMsg,
			sdk.TaintRequestMsg, sdk.UntaintRequestMsg, sdk.ImportRequestMsg, tfuiplan.ApplyRequestMsg:
			return visitRequestMsg{visit: v, request: msg}
		default:
			return msg
		}
	}
}
