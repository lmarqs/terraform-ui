package state

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const (
	database    = "aws_db_instance.main"
	passwordRow = `"password": "hunter2"`
	tokenRow    = `"token": "s3cr3t"`
)

var (
	revealKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}
	enterKey  = tea.KeyMsg{Type: tea.KeyEnter}
	escKey    = tea.KeyMsg{Type: tea.KeyEsc}
)

// secretDetail is the answer to Show for a resource with two sensitive attributes, after
// the attributes in before.
func secretDetail(before ...string) sdk.ResourceDetail {
	const hiddenPassword, hiddenToken = `"password": "(sensitive)"`, `"token": "(sensitive)"`
	rows := append(before, hiddenPassword, `"size": "small"`, hiddenToken)
	text := "{\n  \"values\": {\n    " + strings.Join(rows, ",\n    ") + "\n  }\n}"
	return sdk.ResourceDetail{Text: text, Sensitive: []string{"password", "token"}, Reveal: func(name string) string {
		if name == "password" {
			return strings.Replace(text, "\n    "+hiddenPassword, "\n    "+passwordRow, 1)
		}
		return strings.Replace(text, hiddenToken, tokenRow, 1)
	}}
}

// newSecretPlugin returns a plugin on the details of database.
func newSecretPlugin(t *testing.T, before ...string) *Plugin {
	t.Helper()
	return openDetailOf(t, secretDetail(before...))
}

func openDetailOf(t *testing.T, detail sdk.ResourceDetail) *Plugin {
	t.Helper()
	p := newTestPlugin([]sdk.Resource{{Address: database, Type: "aws_db_instance"}})
	p.Svc = &sdktest.MockService{ShowFn: func(context.Context, sdk.InstanceKey) (sdk.ResourceDetail, error) {
		return detail, nil
	}}
	deliver(p, p.stack.Update(enterKey))
	if p.stack.Peek().ID() != "inspect" {
		t.Fatalf("setup: the details are not open:\n%s", detailView(p))
	}
	return p
}

func detailView(p *Plugin) string { return ansi.Strip(p.View(80, 40)) }

func expectValues(t *testing.T, step, view string, password, token bool) {
	t.Helper()
	if strings.Contains(view, passwordRow) != password || strings.Contains(view, tokenRow) != token {
		t.Errorf("%s: want password shown = %t, token shown = %t:\n%s", step, password, token, view)
	}
}

func hintOf(p *Plugin, key string) string {
	for _, hint := range p.stack.Hints() {
		if hint.Key == key {
			return hint.Description
		}
	}
	return ""
}

func TestReveal_WhenXIsPressed_ShouldShowOneAttributeAtATime(t *testing.T) {
	p := newSecretPlugin(t)
	hidden := detailView(p)
	expectValues(t, "opened", hidden, false, false)
	for i, step := range []struct {
		password, token bool
		hint            string
	}{{true, false, "reveal"}, {false, true, "hide"}, {false, false, "reveal"}, {true, false, "reveal"}} {
		if cmd := p.stack.Update(revealKey); cmd != nil {
			t.Errorf("press %d starts a command", i+1)
		}

		name := fmt.Sprintf("press %d", i+1)
		expectValues(t, name, detailView(p), step.password, step.token)
		if got := hintOf(p, "x"); got != step.hint {
			t.Errorf("%s: hint = %q, want %q", name, got, step.hint)
		}
		if !step.password && !step.token && detailView(p) != hidden {
			t.Errorf("%s: view =\n%s\nwant\n%s", name, detailView(p), hidden)
		}
	}
}

func TestReveal_WhenTheDetailCloses_ShouldHideTheValue(t *testing.T) {
	for name, closeDetail := range map[string]func(p *Plugin){
		"Esc":                    func(p *Plugin) { p.stack.Update(escKey) },
		"q, which the App takes": func(p *Plugin) { p.Stack().Clear() },
		"a new list": func(p *Plugin) {
			p.Refresh()
			p.Update(StateListMsg{Resources: []sdk.Resource{{Address: database}}, read: p.reads})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newSecretPlugin(t)
			p.stack.Update(revealKey)
			expectValues(t, "setup", detailView(p), true, false)

			closeDetail(p)
			expectValues(t, "closed", detailView(p), false, false)
			deliver(p, p.stack.Update(enterKey))

			if p.stack.Peek().ID() != "inspect" {
				t.Fatalf("the details did not open again:\n%s", detailView(p))
			}
			expectValues(t, "opened again", detailView(p), false, false)
		})
	}
}

func TestReveal_WhenTheViewIsLeft_ShouldHideTheValueAndKeepTheDetail(t *testing.T) {
	p := newSecretPlugin(t)
	hidden := detailView(p)
	p.stack.Update(revealKey)

	p.Leave()

	if view := detailView(p); view != hidden {
		t.Errorf("view =\n%s\nwant\n%s", view, hidden)
	}
}

func TestReveal_GivenALongDetail_ShouldScrollToTheAttribute(t *testing.T) {
	before := []string{"\"nested\": {\n      \"password\": \"(sensitive)\"\n    }", `"password_hash": "abc"`}
	for i := range 20 {
		before = append(before, fmt.Sprintf(`"attribute%02d": "a"`, i))
	}
	for _, wrap := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrap=%t", wrap), func(t *testing.T) {
			p := newSecretPlugin(t, before...)
			if wrap {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
			}
			p.View(40, 6)

			p.stack.Update(revealKey)

			if top := strings.Split(ansi.Strip(p.View(40, 6)), "\n")[2]; !strings.HasPrefix(top, "    "+passwordRow) {
				t.Errorf("the first line is %q, want the revealed attribute", top)
			}
		})
	}
}

func TestDetail_GivenControlCharacters_ShouldDrawTheirSymbols(t *testing.T) {
	text := "{\n  \"values\": {\n    \"password\": \"(sensitive)\",\n    \"user_data\": \"a\u007fb\u009b2Jc\"\n  }\n}"
	p := openDetailOf(t, sdk.ResourceDetail{Text: text, Sensitive: []string{"password"}, Reveal: func(string) string {
		return strings.Replace(text, "(sensitive)", "d\u007fe\u009b2Jf", 1)
	}})

	p.stack.Update(revealKey)

	view := p.View(80, 20)
	if strings.ContainsAny(view, "\u007f\u009b") {
		t.Errorf("a control character reaches the terminal: %q", view)
	}
	for _, want := range []string{"a␡b\ufffd2Jc", "d␡e\ufffd2Jf"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
}

func TestReveal_WhenAChangeStarts_ShouldHideTheValue(t *testing.T) {
	p := newSecretPlugin(t)
	p.stack.Update(revealKey)
	question := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	expectValues(t, "asked", detailView(p), true, false)

	confirm(t, question)

	if !p.mutating || p.stack.Peek().ID() != "inspect" {
		t.Fatalf("setup: mutating = %t, details open = %t", p.mutating, p.stack.Peek().ID() == "inspect")
	}
	expectValues(t, "removal running", detailView(p), false, false)
	if p.detail.Revealed() != "" {
		t.Errorf("revealed = %q, want nothing", p.detail.Revealed())
	}

	running := p.reads
	if cmd := p.stack.Update(revealKey); cmd != nil || p.reads != running || !p.timer.Running() {
		t.Errorf("x disturbs the removal: cmd = %t, clock running = %t", cmd != nil, p.timer.Running())
	}
	expectValues(t, "x while the removal runs", detailView(p), true, false)
}

func TestReveal_GivenNothingSensitive_ShouldOfferNoKey(t *testing.T) {
	p := openDetailOf(t, sdk.ResourceDetail{Text: `{"id": "db-1"}`})
	before := detailView(p)

	cmd := p.stack.Update(revealKey)

	if hint := hintOf(p, "x"); hint != "" {
		t.Errorf("hints x %s with nothing to reveal", hint)
	}
	if cmd != nil || detailView(p) != before {
		t.Errorf("x did something: view =\n%s", detailView(p))
	}
}

func TestReveal_WhenXIsPressed_ShouldLogNoValue(t *testing.T) {
	p, log := newLoggedPlugin(&sdktest.MockService{
		ShowFn: func(context.Context, sdk.InstanceKey) (sdk.ResourceDetail, error) {
			return secretDetail(), nil
		},
	})
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: database}}})
	deliver(p, p.stack.Update(enterKey))

	p.stack.Update(revealKey)

	expectValues(t, "setup", detailView(p), true, false)
	assertLogged(t, log.String(), []string{"state.reveal"}, "hunter2")
}

func TestReveal_GivenAnAttributeNameWithSpecialCharacters_ShouldScrollToIt(t *testing.T) {
	for name, tc := range map[string]struct{ row, shown string }{
		"a&b<c>":   {`"a&b<c>"`, `"a&b<c>"`},
		"a\x7fb":   {"\"a\x7fb\"", `"a␡b"`},
		"a\"b\n\\": {`"a\"b\n\\"`, `"a\"b\n\\"`},
	} {
		t.Run(name, func(t *testing.T) {
			text := "{\n  \"values\": {\n" + strings.Repeat("    \"0\": \"x\",\n", 20) +
				"    " + tc.row + ": \"(sensitive)\"" + strings.Repeat(",\n    \"z\": \"x\"", 20) + "\n  }\n}"
			p := openDetailOf(t, sdk.ResourceDetail{Text: text, Sensitive: []string{name}, Reveal: func(string) string {
				return strings.Replace(text, "(sensitive)", "hunter2", 1)
			}})
			p.View(60, 6)

			p.stack.Update(revealKey)

			if top := strings.Split(ansi.Strip(p.View(60, 6)), "\n")[2]; !strings.HasPrefix(top, "    "+tc.shown+`: "hunter2"`) {
				t.Errorf("the first line is %q, want the revealed attribute", top)
			}
		})
	}
}
