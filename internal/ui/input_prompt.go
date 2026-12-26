package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// inputPrompt is the App's status bar prompt for a plugin's input request.
type inputPrompt struct {
	active   bool
	mode     sdk.InputRequestMode
	prompt   string
	answer   string
	callback func(string) tea.Cmd
	rewordFn func() (string, bool)
}

func (p *inputPrompt) open(req sdk.InputRequest) {
	*p = inputPrompt{
		active:   true,
		mode:     req.Mode,
		prompt:   req.Prompt,
		answer:   req.Default,
		callback: req.Callback,
		rewordFn: req.Reword,
	}
}

// reword replaces the prompt with its text for the current screen. It reports false
// when the question cannot stand there.
func (p *inputPrompt) reword() bool {
	if p.rewordFn == nil {
		return true
	}
	prompt, ok := p.rewordFn()
	p.prompt = prompt
	return ok
}

func (p *inputPrompt) isOpen() bool {
	return p.active
}

func (p *inputPrompt) update(msg tea.KeyMsg) tea.Cmd {
	switch p.mode {
	case sdk.InputRequestBool:
		switch msg.String() {
		case "y", "Y":
			return p.submit("y")
		case "n", "N", "esc":
			p.close()
		}
	default:
		switch msg.String() {
		case "esc":
			p.close()
		case "enter":
			return p.submit(p.answer)
		case "backspace", "ctrl+h":
			if len(p.answer) > 0 {
				p.answer = p.answer[:len(p.answer)-1]
			}
		default:
			if len(msg.String()) == 1 && msg.String() >= " " {
				p.answer += msg.String()
			}
		}
	}
	return nil
}

func (p *inputPrompt) view() string {
	return p.prompt + " " + p.answer + "█"
}

func (p *inputPrompt) submit(answer string) tea.Cmd {
	if p.callback == nil {
		return nil
	}
	cmd := p.callback(answer)
	p.close()
	return cmd
}

func (p *inputPrompt) close() {
	*p = inputPrompt{}
}
