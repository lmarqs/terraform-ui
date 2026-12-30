package taint

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// verb is what differs between taint and untaint.
type verb struct {
	id, name, description string
	action                sdk.BatchAction
	running, done, failed string
	call                  func(sdk.Service, context.Context, string) error
}

var taint = verb{
	id:          "taint",
	name:        "Taint",
	description: "Mark resources for recreation on next apply",
	action:      sdk.BatchTaint,
	running:     "Tainting",
	done:        "Tainted",
	failed:      "Taint failed",
	call:        sdk.Service.Taint,
}

var untaint = verb{
	id:          "untaint",
	name:        "Untaint",
	description: "Remove taint mark from resources",
	action:      sdk.BatchUntaint,
	running:     "Untainting",
	done:        "Untainted",
	failed:      "Untaint failed",
	call:        sdk.Service.Untaint,
}

// taintResultMsg is sent when a taint or an untaint ends.
type taintResultMsg struct {
	verb string // the id of the verb that ran: the App sends both plugins the message
	done []string
	err  error
}

// Changed implements sdk.ChangeResult: a batch that fails midway changed something, too.
func (m taintResultMsg) Changed() bool { return m.err == nil || len(m.done) > 0 }

// Plugin implements the standalone taint and untaint verbs.
type Plugin struct {
	sdk.PluginBase
	verb      verb
	status    sdk.Status
	timer     ui.Timer
	errMsg    string
	input     Input
	addresses []string
	done      []string // the first of addresses, which terraform has changed
	// question numbers the confirmation in force: the App may still hold the
	// prompt of an earlier one, whose answer must run nothing.
	question int
}

// New creates a new taint plugin.
func New(svc sdk.Service) sdk.Plugin { return newPlugin(taint, svc) }

// NewUntaint creates a new untaint plugin.
func NewUntaint(svc sdk.Service) sdk.Plugin { return newPlugin(untaint, svc) }

func newPlugin(v verb, svc sdk.Service) *Plugin {
	p := &Plugin{PluginBase: sdk.NewPluginBase(v.id, v.name, v.description), verb: v}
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

// Activate stores the typed input and requests confirmation. Returns immediately if
// already running or if there is nothing to act on.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.question++
	if len(input.Addrs) == 0 {
		return func() tea.Msg { return sdk.DeactivateMsg{} }
	}
	p.reset()
	p.input = input
	p.addresses = input.Addrs
	if input.AutoConfirm {
		return p.start()
	}
	return p.confirm()
}

func (p *Plugin) confirm() tea.Cmd {
	asked := p.question
	request := p.verb.action.Confirm(p.addresses, func() tea.Cmd {
		if asked != p.question {
			return nil
		}
		return p.start()
	})
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

// start runs the verb on the addresses that are not done: terraform refuses to untaint
// an instance that is not tainted, so a retry goes on after them.
func (p *Plugin) start() tea.Cmd {
	p.status = sdk.StatusLoading
	v, addresses, done := p.verb, p.addresses, p.done
	svc, log := p.Svc, p.Log
	return tea.Batch(
		func() tea.Msg {
			for _, address := range addresses[len(done):] {
				if err := v.call(svc, context.Background(), address); err != nil {
					log.Debug(v.id + ".error") // the text can quote what the user typed
					return taintResultMsg{verb: v.id, done: done, err: fmt.Errorf("%s: %w", address, err)}
				}
				done = append(done, address)
			}
			log.Debug(v.id+".success", "count", len(done))
			return taintResultMsg{verb: v.id, done: done}
		},
		p.timer.Start(),
	)
}

func (p *Plugin) reset() {
	p.status = sdk.StatusIdle
	p.done = nil
	p.timer.Stop()
}

func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return p, p.timer.Tick()
	case taintResultMsg:
		if msg.verb != p.verb.id {
			return p, nil
		}
		p.timer.Stop()
		p.done = msg.done
		if msg.err != nil {
			p.status = sdk.StatusError
			p.errMsg = msg.err.Error()
			return p, nil
		}
		p.status = sdk.StatusDone
		if p.input.OnSuccess != nil {
			return p, p.input.OnSuccess()
		}
	case tea.KeyMsg:
		return p, p.handleKey(msg)
	}
	return p, nil
}

func (p *Plugin) handleKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return func() tea.Msg { return sdk.DeactivateMsg{} }
	case "p":
		if p.status == sdk.StatusDone && p.input.OfferPlan {
			return func() tea.Msg { return sdk.NavigateMsg{PluginID: "plan"} }
		}
	case "ctrl+r":
		if p.status == sdk.StatusError {
			return p.start()
		}
	}
	return nil
}

func (p *Plugin) View(_, _ int) string {
	switch p.status {
	case sdk.StatusLoading:
		return p.progress() + sdk.StyleFaintItalic.Render(
			fmt.Sprintf("%s %s... %s", p.verb.running, sdk.NameOrCount(p.addresses), p.timer.FormatElapsed()))
	case sdk.StatusDone:
		return sdk.StyleSuccess.Render(p.finished()) +
			"\n" + sdk.StyleFaint.Render("Duration: "+p.timer.FormatElapsed())
	case sdk.StatusError:
		return p.progress() + sdk.StyleError.Render("✗ "+p.verb.failed+": "+p.errMsg)
	}
	return sdk.StyleFaintItalic.Render("Waiting for confirmation...")
}

// progress is the line above the error of a batch that stopped midway, and above its
// retry. It is empty when the batch changed nothing.
func (p *Plugin) progress() string {
	if len(p.done) == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d %s\n", len(p.done), len(p.addresses), p.verb.action.Changed)
}

func (p *Plugin) finished() string {
	return "✓ " + p.verb.done + " " + sdk.NameOrCount(p.done)
}

func (p *Plugin) Hints() []sdk.KeyHint {
	switch p.status {
	case sdk.StatusLoading:
		// Not nil, which would draw the status bar's generic hints, with their Esc.
		return sdk.HintSetQuit.Hints()
	case sdk.StatusDone:
		if p.input.OfferPlan {
			return []sdk.KeyHint{{Key: "p", Description: "plan"}, sdk.HintCancel}
		}
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetBack).Hints()
	}
	return sdk.HintSetBack.Hints()
}

// Stderr reports the outcome: what was changed, or the terraform error after the count
// of a batch that stopped midway.
func (p *Plugin) Stderr() []byte {
	switch p.status {
	case sdk.StatusDone:
		return []byte(p.finished() + "\n")
	case sdk.StatusError:
		return []byte(p.progress() + p.errMsg + "\n")
	}
	return nil
}

// ExitCode returns 1 when the run failed, 0 otherwise.
func (p *Plugin) ExitCode() int {
	if p.status == sdk.StatusError {
		return 1
	}
	return 0
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return p.ReactToContext(ev, nil, func() {
		p.question++
		p.reset()
		p.addresses = nil
	})
}
