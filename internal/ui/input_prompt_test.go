package ui

import (
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type submittedMsg struct{}

// openPrompt opens a prompt that records every answer its callback receives.
func openPrompt(mode sdk.InputRequestMode, answer string) (*inputPrompt, *[]string) {
	answers := &[]string{}
	p := &inputPrompt{}
	p.open(sdk.InputRequest{
		Mode:    mode,
		Prompt:  "Name:",
		Default: answer,
		Callback: func(got string) tea.Cmd {
			*answers = append(*answers, got)
			return func() tea.Msg { return submittedMsg{} }
		},
	})
	return p, answers
}

func keyPress(key string) tea.KeyMsg {
	special := map[string]tea.KeyType{
		"enter":     tea.KeyEnter,
		"esc":       tea.KeyEsc,
		"backspace": tea.KeyBackspace,
		"ctrl+h":    tea.KeyCtrlH,
		"up":        tea.KeyUp,
		" ":         tea.KeySpace,
	}
	if keyType, ok := special[key]; ok {
		return tea.KeyMsg{Type: keyType}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func assertSubmitted(t *testing.T, cmd tea.Cmd, answers []string, want string) {
	t.Helper()
	if !slices.Equal(answers, []string{want}) {
		t.Errorf("callback answers = %q, want one %q", answers, want)
	}
	if cmd == nil {
		t.Fatal("update should return the callback's command")
	}
	if _, ok := cmd().(submittedMsg); !ok {
		t.Error("update returned a command other than the callback's")
	}
}

func assertNotSubmitted(t *testing.T, cmd tea.Cmd, answers []string) {
	t.Helper()
	if cmd != nil {
		t.Error("update should return no command")
	}
	if len(answers) != 0 {
		t.Errorf("callback answers = %q, want none", answers)
	}
}

func TestInputPrompt_WhenAnsweredYes_ShouldSubmitAndClose(t *testing.T) {
	for _, key := range []string{"y", "Y"} {
		t.Run(key, func(t *testing.T) {
			p, answers := openPrompt(sdk.InputRequestBool, "")

			cmd := p.update(keyPress(key))

			assertSubmitted(t, cmd, *answers, "y")
			if p.isOpen() {
				t.Error("prompt should be closed")
			}
		})
	}
}

func TestInputPrompt_GivenYesNo_WhenEnterThenY_ShouldSubmitOnceOnY(t *testing.T) {
	p, answers := openPrompt(sdk.InputRequestBool, "")

	cmd := p.update(keyPress("enter"))

	assertNotSubmitted(t, cmd, *answers)
	if !p.isOpen() {
		t.Fatal("prompt should stay open after enter")
	}

	cmd = p.update(keyPress("y"))

	assertSubmitted(t, cmd, *answers, "y")
	if p.isOpen() {
		t.Error("prompt should be closed")
	}
}

func TestInputPrompt_WhenDeclinedOrCancelled_ShouldCloseWithoutSubmitting(t *testing.T) {
	tests := []struct {
		name string
		mode sdk.InputRequestMode
		key  string
	}{
		{"yes/no n", sdk.InputRequestBool, "n"},
		{"yes/no N", sdk.InputRequestBool, "N"},
		{"yes/no esc", sdk.InputRequestBool, "esc"},
		{"text esc", sdk.InputRequestText, "esc"},
		{"select esc", sdk.InputRequestSelect, "esc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, answers := openPrompt(tt.mode, "typed")

			cmd := p.update(keyPress(tt.key))

			assertNotSubmitted(t, cmd, *answers)
			if p.isOpen() {
				t.Error("prompt should be closed")
			}
			if got := p.view(); got != " █" {
				t.Errorf("view() after close = %q, want no old prompt or answer", got)
			}
		})
	}
}

func TestInputPrompt_GivenYesNo_WhenOtherKey_ShouldStayOpen(t *testing.T) {
	p, answers := openPrompt(sdk.InputRequestBool, "")

	cmd := p.update(keyPress("x"))

	assertNotSubmitted(t, cmd, *answers)
	if !p.isOpen() {
		t.Error("prompt should stay open")
	}
}

func TestInputPrompt_GivenTextOrSelect_WhenEnter_ShouldSubmitAnswerAndClose(t *testing.T) {
	for name, mode := range map[string]sdk.InputRequestMode{
		"text":   sdk.InputRequestText,
		"select": sdk.InputRequestSelect,
	} {
		t.Run(name, func(t *testing.T) {
			p, answers := openPrompt(mode, "ab")

			cmd := p.update(keyPress("enter"))

			assertSubmitted(t, cmd, *answers, "ab")
			if p.isOpen() {
				t.Error("prompt should be closed")
			}
			if got := p.view(); got != " █" {
				t.Errorf("view() after close = %q, want no old prompt or answer", got)
			}
		})
	}
}

func TestInputPrompt_GivenTextOrSelect_WhenEdited_ShouldUpdateAnswer(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		key    string
		want   string
	}{
		{"backspace drops the last character", "ab", "backspace", "a"},
		{"ctrl+h drops the last character", "ab", "ctrl+h", "a"},
		{"backspace on empty", "", "backspace", ""},
		{"ctrl+h on empty", "", "ctrl+h", ""},
		{"printable rune is appended", "ab", "c", "abc"},
		{"space is appended", "ab", " ", "ab "},
		{"up is ignored", "ab", "up", "ab"},
	}
	modes := []struct {
		name string
		mode sdk.InputRequestMode
	}{
		{"text", sdk.InputRequestText},
		{"select", sdk.InputRequestSelect},
	}
	for _, m := range modes {
		for _, tt := range tests {
			t.Run(m.name+" "+tt.name, func(t *testing.T) {
				p, answers := openPrompt(m.mode, tt.answer)

				cmd := p.update(keyPress(tt.key))

				assertNotSubmitted(t, cmd, *answers)
				if !p.isOpen() {
					t.Error("prompt should stay open")
				}
				if want := "Name: " + tt.want + "█"; p.view() != want {
					t.Errorf("view() = %q, want %q", p.view(), want)
				}
			})
		}
	}
}

func TestInputPrompt_GivenNoCallback_WhenSubmitted_ShouldStayOpen(t *testing.T) {
	tests := []struct {
		name string
		mode sdk.InputRequestMode
		key  string
	}{
		{"yes/no y", sdk.InputRequestBool, "y"},
		{"text enter", sdk.InputRequestText, "enter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &inputPrompt{}
			p.open(sdk.InputRequest{Mode: tt.mode, Prompt: "Name:"})

			cmd := p.update(keyPress(tt.key))

			if cmd != nil {
				t.Error("update should return no command")
			}
			if !p.isOpen() {
				t.Error("prompt should stay open")
			}
		})
	}
}

func TestInputPrompt_WhenOpenedAgain_ShouldReplaceTheRequest(t *testing.T) {
	p, first := openPrompt(sdk.InputRequestText, "")
	p.update(keyPress("x"))
	var second []string
	p.open(sdk.InputRequest{
		Mode:    sdk.InputRequestText,
		Prompt:  "Address:",
		Default: "aws",
		Callback: func(got string) tea.Cmd {
			second = append(second, got)
			return nil
		},
	})

	if got := p.view(); got != "Address: aws█" {
		t.Errorf("view() = %q, want %q", got, "Address: aws█")
	}
	p.update(keyPress("y"))
	p.update(keyPress("enter"))

	if len(*first) != 0 {
		t.Errorf("replaced callback answers = %q, want none", *first)
	}
	if !slices.Equal(second, []string{"awsy"}) {
		t.Errorf("new callback answers = %q, want one %q", second, "awsy")
	}
}

func TestInputPrompt_GivenDefault_ShouldViewPromptAnswerAndCursor(t *testing.T) {
	p, _ := openPrompt(sdk.InputRequestText, "ab")

	if got := p.view(); got != "Name: ab█" {
		t.Errorf("view() = %q, want %q", got, "Name: ab█")
	}
}
