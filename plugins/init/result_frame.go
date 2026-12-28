package init

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// resultFrame wraps a StreamFrame to display init execution output.
// On success it shows a confirmation message and stays visible (like
// force-unlock) until the user leaves with Esc/q — it does not auto-return home.
// On error it stays visible so the user can review the failure.
type resultFrame struct {
	status sdk.Status
	timer  *ui.Timer
	errMsg string
	stream *frames.StreamFrame
}

func newResultFrame(timer *ui.Timer, stream *frames.StreamFrame) *resultFrame {
	return &resultFrame{
		status: sdk.StatusLoading,
		timer:  timer,
		stream: stream,
	}
}

func (f *resultFrame) ID() string { return "result" }

func (f *resultFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return f, f.timer.Tick()

	case frames.StreamLineMsg, frames.StreamDoneMsg:
		_, cmd := f.stream.Update(msg)
		return f, cmd

	case InitResultMsg:
		f.timer.Stop()
		f.stream.End()
		if msg.Err != nil {
			f.status = sdk.StatusError
			f.errMsg = msg.Err.Error()
			return f, nil
		}
		f.status = sdk.StatusDone
		return f, func() tea.Msg { return sdk.PlanInvalidatedEvent{} }

	case tea.KeyMsg:
		if f.status == sdk.StatusLoading {
			next, cmd := f.stream.Update(msg)
			if next == nil {
				return nil, cmd // Esc closed the log, which ends just before its result arrives
			}
			return f, cmd
		}
		if f.status == sdk.StatusError {
			switch msg.String() {
			case "esc", "enter":
				return nil, nil
			}
		}
		if f.status == sdk.StatusDone {
			switch msg.String() {
			case "esc", "q":
				return f, func() tea.Msg { return sdk.DeactivateMsg{} }
			}
		}
	}
	return f, nil
}

func (f *resultFrame) Quits(key tea.KeyMsg) bool { return f.stream.Quits(key) }

// IsConfirming tells the App that y answers what the frame draws.
func (f *resultFrame) IsConfirming() bool { return f.stream.IsConfirming() }

func (f *resultFrame) View(width, height int) string {
	switch f.status {
	case sdk.StatusLoading:
		// The stream renders its own elapsed header, so it always has content
		// to show — even before terraform emits its first line.
		return f.stream.View(width, height)
	case sdk.StatusError:
		return sdk.StyleError.Render("Init failed: " + f.errMsg)
	default:
		return sdk.StyleSuccess.Render("Terraform initialized successfully.")
	}
}

func (f *resultFrame) Hints() []sdk.KeyHint {
	switch f.status {
	case sdk.StatusLoading:
		return f.stream.Hints()
	case sdk.StatusError:
		return []sdk.KeyHint{
			{Key: "Enter", Description: "back"},
			sdk.HintBack,
		}
	default:
		// init is a top-level (NavReplace) plugin, so leaving the success
		// screen returns home — advertise `q quit`, not `Esc back` (there is no
		// return origin). Esc still works as a convenience, handled in Update.
		return sdk.HintSetQuit.Hints()
	}
}
