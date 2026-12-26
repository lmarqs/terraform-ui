package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// The user can press more keys before a key's command runs and before its result
// arrives. Three rules keep each key on what the user saw:
//
//   - A key captures its target when it is pressed. Its command reads no cursor,
//     details or other state that a later key can move.
//   - A deferred request belongs to the frame that made it. The App drops it once its
//     origin is no longer what is on the screen.
//   - An operation, not a screen, decides Busy (sdk.Busy). Only the end of that
//     operation clears it, not a closed frame or the result of another one.

// origin is what the user acted on when a request was made. frame is nil for a view
// without a frame stack. turn tells the same frame from itself after another view, a
// prompt or an operation took over.
type origin struct {
	view  string
	frame sdk.Frame
	turn  uint64
}

func (a App) origin() origin {
	o := origin{turn: a.turn}
	if a.activePlugin == nil {
		return o
	}
	o.view = a.activePlugin.ID()
	if s, ok := a.activePlugin.(sdk.Stackable); ok {
		o.frame = s.Stack().Peek()
	}
	return o
}

func isBusy(p sdk.Plugin) bool {
	b, ok := p.(sdk.Busy)
	return ok && b.Busy()
}

// originRequestMsg carries a request to leave, cover, edit from or prompt over what
// was on the screen when it was made.
type originRequestMsg struct {
	origin  origin
	request tea.Msg
}

// forOrigin ties the view requests that cmd returns to o.
func forOrigin(o origin, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for i := range msg {
				msg[i] = forOrigin(o, msg[i])
			}
			return msg
		case sdk.DeactivateMsg, sdk.NavigateMsg, sdk.RequestInputMsg, sdk.EditRequestMsg,
			sdk.TaintRequestMsg, sdk.UntaintRequestMsg, sdk.ImportRequestMsg, tfuiplan.ApplyRequestMsg:
			return originRequestMsg{origin: o, request: msg}
		default:
			return msg
		}
	}
}
