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
//     origin is no longer what is on the screen, or once the user can type elsewhere.
//   - An operation, not a screen, decides Busy (sdk.Busy). Only the end of that
//     operation clears it, not a closed frame or the result of another one.

// origin is what the user acted on when a request was made. frame is nil for a view
// without a frame stack. turn tells the same frame from itself after another view, a
// prompt, the command bar, an operation or another Context took over. scope counts
// what ends the pins: a Context switch and the return Home.
type origin struct {
	view  string
	frame sdk.Frame
	turn  uint64
	scope uint64
}

// ended reports whether request, made at o, must not act now.
func (o origin) ended(request tea.Msg, now origin) bool {
	switch request.(type) {
	case sdk.PinToggleRequestMsg:
		// It opens nothing, so the user may move on before it arrives.
		return o.scope != now.scope
	case sdk.ContextSwitchRequestMsg:
		// A picker's choice lasts as long as the picker. A lone member is chosen
		// without a picker, so nothing can take that choice back.
		return o.frame != nil && (o.view != now.view || o.frame != now.frame)
	}
	return o != now
}

func (a App) origin() origin {
	o := origin{turn: a.turn, scope: a.scope}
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

// originRequestMsg carries a request that belongs to what was on the screen when it
// was made.
type originRequestMsg struct {
	origin  origin
	request tea.Msg
}

// UserRequest returns the request that msg carries, or msg itself if it is none. A
// program's message filter sees the message that carries it.
func UserRequest(msg tea.Msg) tea.Msg {
	if m, ok := msg.(originRequestMsg); ok {
		return m.request
	}
	return msg
}

// forOrigin ties the requests that cmd returns to o. A Context that terraform already
// selected is no request: the App must follow it wherever the user is.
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
		case sdk.ContextSwitchRequestMsg:
			if msg.Selected {
				return msg
			}
			return originRequestMsg{origin: o, request: msg}
		case sdk.PinToggleRequestMsg, sdk.DeactivateMsg, sdk.NavigateMsg, sdk.RequestInputMsg, sdk.EditRequestMsg,
			sdk.TaintRequestMsg, sdk.UntaintRequestMsg, sdk.ImportRequestMsg, sdk.ActionRefusedMsg, tfuiplan.ApplyRequestMsg:
			return originRequestMsg{origin: o, request: msg}
		default:
			return msg
		}
	}
}
