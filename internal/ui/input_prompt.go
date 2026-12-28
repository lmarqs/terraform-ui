package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const (
	promptCursor = "█"
	yesNoKeys    = "(y/n) " + promptCursor
)

// inputPrompt is the App's status bar prompt for a plugin's input request.
type inputPrompt struct {
	active   bool
	mode     sdk.InputRequestMode
	prompt   string
	answer   string
	callback func(string) tea.Cmd
	rewordFn func() (string, string)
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

// reword replaces the prompt with its text as things stand. It returns why the
// question cannot stand, or "" when it can.
func (p *inputPrompt) reword() (closed string) {
	if p.rewordFn == nil {
		return ""
	}
	p.prompt, closed = p.rewordFn()
	return closed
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

func (p *inputPrompt) rows(width int) []string {
	text := p.prompt + " " + p.answer + promptCursor
	unsplit := promptCursor
	if strings.HasSuffix(text, yesNoKeys) {
		unsplit = yesNoKeys
	}
	var rows []string
	for _, line := range strings.Split(strings.TrimSuffix(text, unsplit), "\n") {
		rows = append(rows, sdkui.WrapStyled(line, width)...)
	}
	last := len(rows) - 1
	if ansi.StringWidth(rows[last]+unsplit) > width {
		return append(rows, unsplit)
	}
	rows[last] += unsplit
	return rows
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
