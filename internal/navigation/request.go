package navigation

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// The user can press more keys before a key's command runs and before its result
// arrives. Three rules keep each key on what the user saw:
//
//   - A key captures its target when it is pressed. Its command reads no cursor,
//     details or other state that a later key can move.
//   - A deferred request belongs to the frame that made it. It is dropped once its
//     origin is no longer what is on the screen, or once the user can type elsewhere.
//   - An operation, not a screen, decides Busy (sdk.Busy). Only the end of that
//     operation clears it, not a closed frame or the result of another one.

// origin is what the user acted on when a request was made. frame is nil for a view
// without a frame stack. turn tells the same frame from itself after another view, a
// prompt, the command bar, an operation or another Context took over.
type origin struct {
	view            string
	frame           sdk.Frame
	turn            uint64
	contextSwitches uint64
}

// ended reports whether request, made at o, must not act now.
func (o origin) ended(request tea.Msg, now origin) bool {
	switch request.(type) {
	case sdk.PinToggleRequestMsg:
		// It opens nothing, so the user may move on before it arrives.
		return o.contextSwitches != now.contextSwitches
	case sdk.ContextSwitchRequestMsg:
		// A picker's choice lasts as long as the picker. A lone member is chosen
		// without a picker, so nothing can take that choice back.
		return o.frame != nil && (o.view != now.view || o.frame != now.frame)
	}
	return o != now
}

func (n *Navigation) origin() origin {
	o := origin{view: viewID(n.active), turn: n.turn, contextSwitches: n.contextSwitches}
	if s, ok := n.active.(sdk.Stackable); ok {
		o.frame = s.Stack().Peek()
	}
	return o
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

// Supersede ends the deferred requests, because a prompt, the command bar or an
// operation took over.
func (n *Navigation) Supersede() { n.turn++ }

// ContextSwitched ends the deferred requests and the pin requests.
func (n *Navigation) ContextSwitched() {
	n.turn++
	n.contextSwitches++
}

// Accept unwraps a request that Tie tied. It is false when the request came too late
// and must not act.
func (n *Navigation) Accept(msg tea.Msg) (tea.Msg, bool) {
	m, ok := msg.(originRequestMsg)
	if !ok {
		return msg, true
	}
	if m.origin.ended(m.request, n.origin()) {
		logging.Logger().Debug("view.request.late", "from", m.origin.view, "type", fmt.Sprintf("%T", m.request))
		return nil, false
	}
	return m.request, true
}

// Tie ties the requests that cmd returns to what is on the screen. A Context that
// terraform already selected is no request: the App must follow it wherever the user is.
func (n *Navigation) Tie(cmd tea.Cmd) tea.Cmd { return n.tie(n.origin(), cmd) }

func (n *Navigation) tie(o origin, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for i := range msg {
				msg[i] = n.tie(o, msg[i])
			}
			return msg
		case sdk.ContextSwitchRequestMsg:
			if msg.Selected {
				return msg
			}
			return originRequestMsg{origin: o, request: msg}
		case sdk.PinToggleRequestMsg, sdk.DeactivateMsg, sdk.NavigateMsg, sdk.RequestInputMsg, sdk.EditRequestMsg,
			sdk.TaintRequestMsg, sdk.UntaintRequestMsg, sdk.ImportRequestMsg, sdk.ActionRefusedMsg:
			return originRequestMsg{origin: o, request: msg}
		default:
			if n.cfg.IsRequest(msg) {
				return originRequestMsg{origin: o, request: msg}
			}
			return msg
		}
	}
}
