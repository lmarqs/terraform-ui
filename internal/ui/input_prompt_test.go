package ui

import (
	"math"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type submittedMsg struct{}

// shownPrompt returns what the prompt draws where nothing wraps.
func shownPrompt(p *inputPrompt) string { return strings.Join(p.rows(math.MaxInt32), "\n") }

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
		"ctrl+c":    tea.KeyCtrlC,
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, answers := openPrompt(tt.mode, "typed")

			cmd := p.update(keyPress(tt.key))

			assertNotSubmitted(t, cmd, *answers)
			if p.isOpen() {
				t.Error("prompt should be closed")
			}
			if got := shownPrompt(p); got != " █" {
				t.Errorf("prompt after close = %q, want no old prompt or answer", got)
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

func TestInputPrompt_GivenText_WhenEnter_ShouldSubmitAnswerAndClose(t *testing.T) {
	p, answers := openPrompt(sdk.InputRequestText, "ab")

	cmd := p.update(keyPress("enter"))

	assertSubmitted(t, cmd, *answers, "ab")
	if p.isOpen() {
		t.Error("prompt should be closed")
	}
	if got := shownPrompt(p); got != " █" {
		t.Errorf("prompt after close = %q, want no old prompt or answer", got)
	}
}

func TestInputPrompt_GivenText_WhenEdited_ShouldUpdateAnswer(t *testing.T) {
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
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, answers := openPrompt(sdk.InputRequestText, tt.answer)

			cmd := p.update(keyPress(tt.key))

			assertNotSubmitted(t, cmd, *answers)
			if !p.isOpen() {
				t.Error("prompt should stay open")
			}
			if want := "Name: " + tt.want + "█"; shownPrompt(p) != want {
				t.Errorf("shown = %q, want %q", shownPrompt(p), want)
			}
		})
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

	if got := shownPrompt(p); got != "Address: aws█" {
		t.Errorf("shown = %q, want %q", got, "Address: aws█")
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

	if got := shownPrompt(p); got != "Name: ab█" {
		t.Errorf("shown = %q, want %q", got, "Name: ab█")
	}
}

func yesNoRows(question string, width int) []string {
	p := &inputPrompt{}
	p.open(sdk.InputConfirm(question, nil))
	return p.rows(width)
}

func joined(rows []string) string { return strings.ReplaceAll(strings.Join(rows, ""), "↵", "") }

func assertWrapped(t *testing.T, rows []string, width int, want string) {
	t.Helper()
	for _, row := range rows {
		if strings.TrimSpace(row) == "" || ansi.StringWidth(row) > width {
			t.Errorf("blank row or row wider than %d: %q in %q", width, row, rows)
		}
	}
	if got := joined(rows); got != want {
		t.Errorf("rows hold %q, want %q", got, want)
	}
}

func TestInputPrompt_GivenALongWordOfWideCharacters_ShouldFillEachRowToTheEdge(t *testing.T) {
	question := `Remove module.app["` + strings.Repeat("界", 100) + `"].aws_x.web from state?`
	for _, width := range []int{30, 31, 78} {
		rows := yesNoRows(question, width)

		assertWrapped(t, rows, width, question+" (y/n) █")
		for _, row := range rows[:len(rows)-2] {
			if ansi.StringWidth(row) < width-1 {
				t.Errorf("width %d: row %q stops short of the edge", width, row)
			}
		}
	}
}

func TestInputPrompt_ShouldKeepEverySpaceOfTheQuestion(t *testing.T) {
	const width = 30
	for offset := range 2 * width {
		question := "Remove " + strings.Repeat("a", offset) + `["a  b"] from state?`

		rows := yesNoRows(question, width)

		if got := joined(rows); got != question+" (y/n) █" {
			t.Errorf("offset %d: rows hold %q", offset, got)
		}
	}
}

func TestInputPrompt_ShouldNotSplitTheAnswerKeys(t *testing.T) {
	const width = 30
	for length := 1; length <= 200; length++ {
		question := strings.Repeat("q", length)

		rows := yesNoRows(question, width)

		assertWrapped(t, rows, width, question+" (y/n) █")
		if last := rows[len(rows)-1]; !strings.HasSuffix(last, "(y/n) █") {
			t.Errorf("length %d: last row = %q, want the answer keys whole", length, last)
		}
	}
}

func TestInputPrompt_GivenAFullLastRow_ShouldPutTheCursorOnItsOwnRow(t *testing.T) {
	p, _ := openPrompt(sdk.InputRequestText, "abcd")

	if got, want := p.rows(10), []string{"Name: abcd", "█"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestInputPrompt_GivenAQuestionOfSeveralLines_ShouldStartARowAtEach(t *testing.T) {
	if got, want := yesNoRows("Remove 2 resources?\n  a.b\n  c.d", 30), []string{"Remove 2 resources?", "  a.b", "  c.d (y/n) █"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestInputPrompt_GivenText_ShouldSubmitItAsTyped(t *testing.T) {
	backspace := keyPress("backspace")
	for name, tc := range map[string]struct {
		keys []tea.KeyMsg
		want string
	}{
		"letters beyond ASCII":        {[]tea.KeyMsg{keyPress("a"), keyPress("é"), keyPress(" "), keyPress("界")}, "aé 界"},
		"pasted":                      {[]tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("has space\r\n"), Paste: true}}, "has space"},
		"pasted text that is a key":   {[]tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("esc")}}, "esc"},
		"backspace takes a character": {[]tea.KeyMsg{keyPress("a"), keyPress("é"), backspace}, "a"},
	} {
		t.Run(name, func(t *testing.T) {
			p, answers := openPrompt(sdk.InputRequestText, "")
			for _, key := range tc.keys {
				p.update(key)
			}

			cmd := p.update(keyPress("enter"))

			assertSubmitted(t, cmd, *answers, tc.want)
		})
	}
}
