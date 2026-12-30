package forceunlock

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// unlockResultMsg is sent when the unlock ends.
type unlockResultMsg struct {
	err error
}

// Changed implements sdk.ChangeResult.
func (m unlockResultMsg) Changed() bool { return m.err == nil }

// Plugin implements the standalone force-unlock feature.
type Plugin struct {
	sdk.PluginBase
	status   sdk.Status
	timer    ui.Timer
	errMsg   string
	lockID   string
	lockInfo *sdk.StateLock
}

// New creates a new force-unlock plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{PluginBase: sdk.NewPluginBase("forceunlock", "Force Unlock", "Remove a stale state lock")}
	p.Svc = svc
	return p
}

func (p *Plugin) Busy() bool  { return p.status == sdk.StatusLoading }
func (p *Plugin) Ready() bool { return p.status == sdk.StatusDone }

// Status reports the lifecycle status, so a headless run ends on an error too.
func (p *Plugin) Status() sdk.Status { return p.status }

func (p *Plugin) Configure(_ map[string]interface{}) error { return nil }

func (p *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	p.InitBase(deps)
	return nil
}

// Activate resolves the lock ID from the input, the detected lock, or a manual
// prompt, then confirms.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.reset()
	if input.LockID != "" {
		return p.confirmUnlock(input.LockID)
	}
	if p.lockInfo != nil {
		return p.confirmUnlock(p.lockInfo.ID)
	}
	return p.offerManualEntry()
}

func (p *Plugin) offerManualEntry() tea.Cmd {
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputConfirm(
				"No active lock detected. Enter lock ID manually?",
				func() tea.Cmd { return p.requestLockIDInput() },
			),
		}
	}
}

func (p *Plugin) requestLockIDInput() tea.Cmd {
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Lock ID:", "", func(lockID string) tea.Cmd {
				if lockID == "" {
					return func() tea.Msg { return sdk.DeactivateMsg{} }
				}
				return p.confirmUnlock(lockID)
			}),
		}
	}
}

func (p *Plugin) confirmUnlock(lockID string) tea.Cmd {
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputConfirm(
				fmt.Sprintf("Force-unlock %s? This is dangerous if another operation is running.", sdk.Printable(lockID)),
				func() tea.Cmd { return p.start(lockID) },
			),
		}
	}
}

func (p *Plugin) start(lockID string) tea.Cmd {
	p.lockID = lockID
	p.status = sdk.StatusLoading
	svc, log := p.Svc, p.Log
	return tea.Batch(
		func() tea.Msg {
			err := svc.ForceUnlock(context.Background(), lockID, sdk.ForceUnlockOptions{Force: true})
			if err != nil {
				log.Debug("forceunlock.error") // the text can quote the lock ID the user typed
			} else {
				log.Debug("forceunlock.success")
			}
			return unlockResultMsg{err: err}
		},
		p.timer.Start(),
	)
}

func (p *Plugin) reset() {
	p.status = sdk.StatusIdle
	p.timer.Stop()
}

func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return p, p.timer.Tick()
	case unlockResultMsg:
		p.timer.Stop()
		if msg.err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.err.Error()
		} else {
			p.status = sdk.StatusDone
		}
	case tea.KeyMsg:
		return p, p.handleKey(msg)
	}
	return p, nil
}

func (p *Plugin) handleKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "q", "esc":
		return func() tea.Msg { return sdk.DeactivateMsg{} }
	case "ctrl+r":
		if p.status == sdk.StatusError {
			return p.Activate(Input{})
		}
	}
	return nil
}

func (p *Plugin) View(_, _ int) string {
	switch p.status {
	case sdk.StatusLoading:
		return sdk.StyleFaintItalic.Render(fmt.Sprintf("Force-unlocking %s... %s", p.lockID, p.timer.FormatElapsed()))
	case sdk.StatusDone:
		return sdk.StyleSuccess.Render(fmt.Sprintf("Lock %s released successfully", p.lockID))
	case sdk.StatusError:
		return sdk.StyleError.Render("Error: " + p.errMsg)
	}
	// Idle: show the detected lock (if any) or the no-lock placeholder.
	if p.lockInfo != nil {
		return sdk.FormatLockInfo(p.lockInfo)
	}
	return sdk.StyleFaintItalic.Render("No active lock detected.")
}

func (p *Plugin) Hints() []sdk.KeyHint {
	switch p.status {
	case sdk.StatusLoading:
		// Not nil, which would draw the status bar's generic hints, with their Esc.
		return sdk.HintSetQuit.Hints()
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetBack | sdk.HintSetQuit).Hints()
	}
	return (sdk.HintSetBack | sdk.HintSetQuit).Hints()
}

// Stderr returns the terraform error after a failed unlock.
func (p *Plugin) Stderr() []byte {
	if p.status != sdk.StatusError {
		return nil
	}
	return []byte(p.errMsg + "\n")
}

// ExitCode returns 1 when the unlock failed, 0 otherwise.
func (p *Plugin) ExitCode() int {
	if p.status == sdk.StatusError {
		return 1
	}
	return 0
}

// HandleLockDetected implements sdk.LockDetectedHandler.
func (p *Plugin) HandleLockDetected(evt sdk.LockDetectedEvent) tea.Cmd {
	p.lockInfo = evt.Lock
	return nil
}

// HandleLockCleared implements sdk.LockClearedHandler.
func (p *Plugin) HandleLockCleared(_ sdk.LockClearedEvent) tea.Cmd {
	p.lockInfo = nil
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return p.ReactToContext(ev, nil, func() {
		p.reset()
		p.lockInfo = nil
		p.lockID = ""
	})
}
