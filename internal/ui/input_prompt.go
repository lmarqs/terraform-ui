package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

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
	closedFn func() string
	lines    *scrolledLines
}

func (p *inputPrompt) open(req sdk.InputRequest) {
	*p = inputPrompt{
		active:   true,
		mode:     req.Mode,
		prompt:   req.Prompt,
		answer:   req.Default,
		callback: req.Callback,
		closedFn: req.Closed,
	}
	if len(req.Lines) > 0 {
		p.lines = newScrolledLines(req.Lines)
	}
}

// closed returns why the question cannot stand, or "" while it can.
func (p *inputPrompt) closed() string {
	if p.closedFn == nil {
		return ""
	}
	return p.closedFn()
}

func (p *inputPrompt) isOpen() bool {
	return p.active
}

func (p *inputPrompt) hasLines() bool {
	return p.lines != nil
}

func (p *inputPrompt) update(msg tea.KeyMsg) tea.Cmd {
	switch p.mode {
	case sdk.InputRequestBool:
		switch msg.String() {
		case "y", "Y":
			return p.submit("y")
		case "n", "N", "esc":
			p.close()
		default:
			if p.hasLines() {
				p.lines.scroll(msg)
			}
		}
	default:
		if msg.Type == tea.KeyRunes && !msg.Alt {
			for _, r := range msg.Runes {
				if p.accepts(r) {
					p.answer += string(r)
				}
			}
			return nil
		}
		switch msg.String() {
		case "esc":
			p.close()
		case "enter":
			return p.submit(p.answer)
		case "backspace", "ctrl+h":
			_, size := utf8.DecodeLastRuneInString(p.answer)
			p.answer = p.answer[:len(p.answer)-size]
		case " ":
			p.answer += " "
		}
	}
	return nil
}

// accepts reports whether r can be part of the answer. A pasted line ends with a line
// break, which is not.
func (p *inputPrompt) accepts(r rune) bool {
	return p.mode != sdk.InputRequestBool && !unicode.IsControl(r)
}

func (p *inputPrompt) rows(width int) []string {
	text := p.prompt + " " + p.answer + promptCursor
	unsplit := promptCursor
	if strings.HasSuffix(text, yesNoKeys) {
		unsplit = yesNoKeys
	}
	var rows []string
	for _, line := range strings.Split(strings.TrimSuffix(text, unsplit), "\n") {
		rows = append(rows, sdkui.WrapMarked(line, width)...)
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
