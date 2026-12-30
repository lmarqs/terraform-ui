package tfimport

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// importResultMsg is sent when the import ends.
type importResultMsg struct {
	err error
}

// Changed implements sdk.ChangeResult.
func (m importResultMsg) Changed() bool { return m.err == nil }

// Plugin implements the standalone import verb. It asks for the address and the ID in
// a two-step form, or only for confirmation when it has both.
type Plugin struct {
	sdk.PluginBase
	status  sdk.Status
	timer   ui.Timer
	errMsg  string
	input   Input
	address string
	id      string
}

// New creates a new import plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{PluginBase: sdk.NewPluginBase("import", "Import", "Import existing infrastructure into terraform state")}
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

// Activate stores the typed input and either confirms directly (address + ID
// both supplied) or opens the two-step form.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.input = input
	p.address = input.Addr
	p.id = input.ID
	p.reset()
	if input.Addr != "" && input.ID != "" {
		if input.AutoConfirm {
			return p.start()
		}
		return p.confirmImport()
	}
	p.id = ""
	return p.requestAddress()
}

func (p *Plugin) requestAddress() tea.Cmd {
	address := p.address
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Resource address:", address, func(addr string) tea.Cmd {
				if addr == "" {
					return func() tea.Msg { return sdk.DeactivateMsg{} }
				}
				return p.requestID(addr)
			}),
		}
	}
}

func (p *Plugin) requestID(address string) tea.Cmd {
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Resource ID:", "", func(id string) tea.Cmd {
				if id == "" {
					return func() tea.Msg { return sdk.DeactivateMsg{} }
				}
				p.address, p.id = address, id
				return p.confirmImport()
			}),
		}
	}
}

func (p *Plugin) confirmImport() tea.Cmd {
	request := sdk.InputConfirm(
		fmt.Sprintf("Import %s as %s?", sdk.Printable(p.id), sdk.Printable(p.address)),
		p.start,
	)
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

func (p *Plugin) start() tea.Cmd {
	p.status = sdk.StatusLoading
	address, id := p.address, p.id
	svc, log := p.Svc, p.Log
	return tea.Batch(
		func() tea.Msg {
			err := svc.Import(context.Background(), address, id)
			if err != nil {
				log.Debug("import.error") // the text can quote the ID the user typed
			} else {
				log.Debug("import.success")
			}
			return importResultMsg{err: err}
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
	case importResultMsg:
		p.timer.Stop()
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
		return sdk.StyleFaintItalic.Render(fmt.Sprintf("Importing %s... %s", p.address, p.timer.FormatElapsed()))
	case sdk.StatusDone:
		return sdk.StyleSuccess.Render(p.imported()) +
			"\n" + sdk.StyleFaint.Render("Duration: "+p.timer.FormatElapsed())
	case sdk.StatusError:
		return sdk.StyleError.Render("✗ Import failed: " + p.errMsg)
	}
	return sdk.StyleFaintItalic.Render("Import resource into terraform state...")
}

func (p *Plugin) imported() string {
	return fmt.Sprintf("✓ Imported %s as %s", p.id, p.address)
}

// Hints offers q, not Esc: import is a standalone verb.
func (p *Plugin) Hints() []sdk.KeyHint {
	switch p.status {
	case sdk.StatusDone:
		if p.input.OfferPlan {
			return []sdk.KeyHint{{Key: "p", Description: "plan"}, sdk.HintCancel}
		}
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetQuit).Hints()
	}
	return sdk.HintSetQuit.Hints()
}

// Stderr reports the outcome: what was imported, or the terraform error.
func (p *Plugin) Stderr() []byte {
	switch p.status {
	case sdk.StatusDone:
		return []byte(p.imported() + "\n")
	case sdk.StatusError:
		return []byte(p.errMsg + "\n")
	}
	return nil
}

// ExitCode returns 1 when the import failed, 0 otherwise.
func (p *Plugin) ExitCode() int {
	if p.status == sdk.StatusError {
		return 1
	}
	return 0
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return p.ReactToContext(ev, nil, func() {
		p.reset()
		p.address = ""
		p.id = ""
	})
}
