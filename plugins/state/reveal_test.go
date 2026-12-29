package state

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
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
func secretDetail(reveal string, before ...string) sdk.ResourceDetail {
	rows := append(before, `"password": "(sensitive)"`, `"size": "small"`, `"token": "(sensitive)"`)
	for i, row := range rows {
		switch {
		case reveal == "password" && strings.HasPrefix(row, `"password"`):
			rows[i] = passwordRow
		case reveal == "token" && strings.HasPrefix(row, `"token"`):
			rows[i] = tokenRow
		}
	}
	text := "{\n  \"values\": {\n    " + strings.Join(rows, ",\n    ") + "\n  }\n}"
	return sdk.ResourceDetail{Text: text, Sensitive: []string{"password", "token"}}
}

type showCall struct {
	ctx    context.Context
	reveal string
}

// newSecretPlugin returns a plugin on the details of database, and the calls of Show.
func newSecretPlugin(t *testing.T, before ...string) (*Plugin, *[]showCall) {
	t.Helper()
	calls := &[]showCall{}
	p := openDetailOf(t, func(ctx context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
		*calls = append(*calls, showCall{ctx, reveal})
		return secretDetail(reveal, before...), ctx.Err()
	})
	return p, calls
}

func openDetailOf(t *testing.T, show func(ctx context.Context, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error)) *Plugin {
	t.Helper()
	p := newTestPlugin([]sdk.Resource{{Address: database, Type: "aws_db_instance"}})
	p.Svc = &sdktest.MockService{ShowFn: show}
	deliver(p, p.stack.Update(enterKey))
	if !p.detailOnTop() {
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
	p, calls := newSecretPlugin(t)
	hidden := detailView(p)
	expectValues(t, "opened", hidden, false, false)
	for i, step := range []struct {
		password, token bool
		hint            string
	}{{true, false, "reveal"}, {false, true, "hide"}, {false, false, "reveal"}, {true, false, "reveal"}} {
		before := len(*calls)

		deliver(p, p.stack.Update(revealKey))

		name := fmt.Sprintf("press %d", i+1)
		expectValues(t, name, detailView(p), step.password, step.token)
		if got := hintOf(p, "x"); got != step.hint {
			t.Errorf("%s: hint = %q, want %q", name, got, step.hint)
		}
		hides := !step.password && !step.token
		if hides != (len(*calls) == before) {
			t.Errorf("%s: %d calls of Show, want one only to reveal", name, len(*calls)-before)
		}
		if hides && detailView(p) != hidden {
			t.Errorf("%s: view =\n%s\nwant\n%s", name, detailView(p), hidden)
		}
	}
}

func TestReveal_WhileTerraformAnswers_ShouldSayWhatItReveals(t *testing.T) {
	p, _ := newSecretPlugin(t)

	cmd := p.stack.Update(revealKey)

	view := detailView(p)
	expectValues(t, "waiting", view, false, false)
	if title := strings.Split(view, "\n")[0]; !strings.HasPrefix(title, database+" Revealing password... 0s") {
		t.Errorf("title = %q, want what is revealed and for how long", title)
	}
	if p.Status() != sdk.StatusDone {
		t.Errorf("status = %v, want the list to stay loaded", p.Status())
	}

	deliver(p, cmd)

	if strings.Contains(detailView(p), "Revealing") || p.timer.Running() {
		t.Errorf("timer running = %t, view =\n%s\nwant no more progress", p.timer.Running(), detailView(p))
	}
}

func TestReveal_GivenANarrowPane_ShouldKeepTheElapsedTimeOnTheTitleRow(t *testing.T) {
	long := strings.Repeat("long_", 20)
	p := openDetailOf(t, func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: "{}", Sensitive: []string{long}}, nil
	})

	p.stack.Update(revealKey)

	title := strings.Split(ansi.Strip(p.View(60, 20)), "\n")[0]
	if ansi.StringWidth(title) > 60 || !strings.Contains(title, "Revealing long_") || !strings.Contains(title, "... 0s") {
		t.Errorf("title = %q, want it within 60 cells with the elapsed time", title)
	}
}

// The late answer arrives after what made it stale, whether or not terraform was stopped.
func TestReveal_WhenItsAnswerIsLate_ShouldDropIt(t *testing.T) {
	for name, tc := range map[string]struct {
		supersede func(t *testing.T, p *Plugin)
		inDetail  bool
		keepsRead bool // only the frame closed, which the plugin learns later
	}{
		"Esc":                    {supersede: func(_ *testing.T, p *Plugin) { p.stack.Update(escKey) }},
		"q, which the App takes": {supersede: func(_ *testing.T, p *Plugin) { p.Stack().Clear() }, keepsRead: true},
		"q and the next tick":    {supersede: func(_ *testing.T, p *Plugin) { p.Stack().Clear(); p.Update(ui.TimerTickMsg{}) }},
		"another view":           {supersede: func(_ *testing.T, p *Plugin) { p.Leave() }, inDetail: true},
		"cancelled":              {supersede: func(_ *testing.T, p *Plugin) { p.Cancel(); p.Leave() }, inDetail: true},
		"a reset":                {supersede: func(_ *testing.T, p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) }},
		"a removal":              {supersede: func(t *testing.T, p *Plugin) { confirm(t, p.requestDelete(database)) }, inDetail: true},
		"x until all are hidden": {supersede: func(_ *testing.T, p *Plugin) {
			p.stack.Update(revealKey)
			p.stack.Update(revealKey)
		}, inDetail: true},
	} {
		t.Run(name, func(t *testing.T) {
			p, calls := newSecretPlugin(t)
			hidden := detailView(p)
			answer := firstResult(p.stack.Update(revealKey))
			if msg := answer.(ResourceDetailMsg); !strings.Contains(msg.Detail, passwordRow) {
				t.Fatalf("setup: the answer is %#v", msg)
			}

			tc.supersede(t, p)
			if stopped := (*calls)[1].ctx.Err() != nil; stopped == tc.keepsRead {
				t.Errorf("the read stopped = %t, want %t", stopped, !tc.keepsRead)
			}
			p.Update(answer)

			view := detailView(p)
			expectValues(t, "late", view, false, false)
			_, text := p.detail.Render("", 80, 40)
			expectValues(t, "late, in the details", ansi.Strip(text), false, false)
			if p.detailOnTop() != tc.inDetail || p.Stack().Depth() > 2 {
				t.Errorf("details open = %t, want %t", p.detailOnTop(), tc.inDetail)
			}
			if p.mutating {
				if p.detail.Revealed() != "" || !p.timer.Running() {
					t.Errorf("revealed = %q, timer running = %t; want nothing revealed and the removal's clock", p.detail.Revealed(), p.timer.Running())
				}
				return
			}
			if p.timer.Running() || p.Status() == sdk.StatusLoading {
				t.Errorf("timer running = %t, status = %v; want both at rest", p.timer.Running(), p.Status())
			}
			if tc.inDetail && view != hidden {
				t.Errorf("view =\n%s\nwant\n%s", view, hidden)
			}
			if name == "Esc" && (!strings.Contains(view, database) || !strings.Contains(view, "delete")) {
				t.Errorf("view =\n%s\nwant the list", view)
			}
		})
	}
}

func TestReveal_WhenTheDetailClosedBeforeTheAnswer_ShouldStayClosed(t *testing.T) {
	p, _ := newSecretPlugin(t)
	answer := firstResult(p.stack.Update(revealKey))

	p.stack.Update(escKey)
	p.Update(answer)

	if !p.listOnTop() {
		t.Error("the details opened again")
	}
	expectValues(t, "closed", detailView(p), false, false)
	p.stack.Update(enterKey)
	if p.Status() != sdk.StatusLoading {
		t.Errorf("status = %v, want Enter to work in the list", p.Status())
	}
}

func TestReveal_GivenAnswersInTheWrongOrder_ShouldShowOnlyTheAttributeAskedLast(t *testing.T) {
	p, _ := newSecretPlugin(t)
	first := firstResult(p.stack.Update(revealKey))
	second := firstResult(p.stack.Update(revealKey))

	p.Update(first)
	expectValues(t, "first answer", detailView(p), false, false)
	if !strings.Contains(detailView(p), "Revealing token...") {
		t.Errorf("view =\n%s\nwant the second still on its way", detailView(p))
	}

	p.Update(second)
	expectValues(t, "second answer", detailView(p), false, true)
}

func TestReveal_GivenAnAnswerAboutSomethingElse_ShouldDropIt(t *testing.T) {
	for name, msg := range map[string]ResourceDetailMsg{
		"another resource":  {Address: "aws_db_instance.other", Reveal: "password"},
		"another attribute": {Address: database, Reveal: "token"},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := newSecretPlugin(t)
			p.stack.Update(revealKey)
			msg.Detail, msg.read = secretDetail(msg.Reveal).Text, p.reads

			p.Update(msg)

			expectValues(t, "dropped", detailView(p), false, false)
		})
	}
}

func TestReveal_WhenItFails_ShouldSayWhyAndRevealNothing(t *testing.T) {
	fail := false
	p := openDetailOf(t, func(_ context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
		if fail {
			return sdk.ResourceDetail{}, errors.New("running terraform show: exit status 1\n\nError: Failed to\x1b[2J read\n\n  on main.tf")
		}
		return secretDetail(reveal), nil
	})
	hidden := detailView(p)
	fail = true

	deliver(p, p.stack.Update(revealKey))

	lines := strings.Split(detailView(p), "\n")
	if lines[1] != "Cannot reveal password: Error: Failed to␛[2J read" {
		t.Errorf("the line below the title is %q, want the reason", lines[1])
	}
	lines[1] = ""
	if view := strings.Join(lines, "\n"); view != hidden {
		t.Errorf("view =\n%s\nwant nothing else changed:\n%s", view, hidden)
	}
	if hintOf(p, "x") != "reveal" || p.timer.Running() || p.Status() != sdk.StatusDone {
		t.Errorf("hint = %q, timer running = %t, status = %v; want x reveal again", hintOf(p, "x"), p.timer.Running(), p.Status())
	}

	fail = false
	deliver(p, p.stack.Update(revealKey))

	expectValues(t, "tried again", detailView(p), true, false)
	if strings.Contains(detailView(p), "Cannot reveal") {
		t.Errorf("the reason outlived the next key:\n%s", detailView(p))
	}
}

func TestReveal_GivenAFailure_WhenTheDetailOpensAgain_ShouldNotRepeatTheReason(t *testing.T) {
	p := openDetailOf(t, func(_ context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
		if reveal != "" {
			return sdk.ResourceDetail{}, errors.New("refused")
		}
		return secretDetail(""), nil
	})
	deliver(p, p.stack.Update(revealKey))
	p.Stack().Clear()
	if strings.Contains(detailView(p), "refused") {
		t.Errorf("the list shows the reason:\n%s", detailView(p))
	}

	deliver(p, p.stack.Update(enterKey))

	if strings.Contains(detailView(p), "refused") {
		t.Errorf("the details show the old reason:\n%s", detailView(p))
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
			p, _ := newSecretPlugin(t)
			deliver(p, p.stack.Update(revealKey))
			expectValues(t, "setup", detailView(p), true, false)

			closeDetail(p)
			expectValues(t, "closed", detailView(p), false, false)
			deliver(p, p.stack.Update(enterKey))

			if !p.detailOnTop() {
				t.Fatalf("the details did not open again:\n%s", detailView(p))
			}
			expectValues(t, "opened again", detailView(p), false, false)
		})
	}
}

func TestReveal_WhenTheViewIsLeft_ShouldHideTheValueAndKeepTheDetail(t *testing.T) {
	p, _ := newSecretPlugin(t)
	hidden := detailView(p)
	deliver(p, p.stack.Update(revealKey))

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
			p, _ := newSecretPlugin(t, before...)
			if wrap {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
			}
			p.View(40, 6)

			deliver(p, p.stack.Update(revealKey))

			if top := strings.Split(ansi.Strip(p.View(40, 6)), "\n")[2]; !strings.HasPrefix(top, "    "+passwordRow) {
				t.Errorf("the first line is %q, want the revealed attribute", top)
			}
		})
	}
}

func TestDetail_GivenControlCharacters_ShouldDrawTheirSymbols(t *testing.T) {
	p := openDetailOf(t, func(_ context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
		text := "{\n  \"values\": {\n    \"password\": \"(sensitive)\",\n    \"user_data\": \"a\u007fb\u009b2Jc\"\n  }\n}"
		if reveal != "" {
			text = strings.Replace(text, "(sensitive)", "d\u007fe\u009b2Jf", 1)
		}
		return sdk.ResourceDetail{Text: text, Sensitive: []string{"password"}}, nil
	})

	deliver(p, p.stack.Update(revealKey))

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

func TestReveal_GivenARemovalRunning_ShouldNotStopIt(t *testing.T) {
	p, calls := newSecretPlugin(t)
	confirm(t, p.requestDelete(database))
	running, before := p.reads, len(*calls)

	cmd := p.stack.Update(revealKey)

	if cmd != nil || p.reads != running || len(*calls) != before || p.detail.Revealed() != "" {
		t.Errorf("x did something while the removal runs: cmd = %t, revealed = %q", cmd != nil, p.detail.Revealed())
	}
	if hint := hintOf(p, "x"); hint != "" {
		t.Errorf("hints x %s, which does nothing", hint)
	}
}

func TestReveal_WhenAChangeStarts_ShouldHideTheValue(t *testing.T) {
	p, _ := newSecretPlugin(t)
	deliver(p, p.stack.Update(revealKey))
	question := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	expectValues(t, "asked", detailView(p), true, false)

	confirm(t, question)

	if !p.mutating || !p.detailOnTop() {
		t.Fatalf("setup: mutating = %t, details open = %t", p.mutating, p.detailOnTop())
	}
	expectValues(t, "removal running", detailView(p), false, false)
	if p.detail.Revealed() != "" || !p.timer.Running() {
		t.Errorf("revealed = %q, timer running = %t; want nothing revealed and the removal's clock", p.detail.Revealed(), p.timer.Running())
	}
}

func TestReveal_GivenARecording_ShouldRefuse(t *testing.T) {
	p, calls := newSecretPlugin(t)
	p.Recording = true

	cmd := p.stack.Update(revealKey)

	if cmd == nil {
		t.Fatal("x gives no reason")
	}
	if got, want := cmd(), (sdk.ActionRefusedMsg{Reason: "Values stay hidden while tfui records"}); got != want {
		t.Errorf("message = %#v, want %#v", got, want)
	}
	if len(*calls) != 1 {
		t.Errorf("%d calls of Show, want only the one that opened the details", len(*calls))
	}
	expectValues(t, "refused", detailView(p), false, false)
	if hint := hintOf(p, "x"); hint != "" {
		t.Errorf("hints x %s, which is refused", hint)
	}
}

func TestReveal_GivenNothingSensitive_ShouldOfferNoKey(t *testing.T) {
	p := openDetailOf(t, func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "db-1"}`}, nil
	})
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
		ShowFn: func(_ context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
			return secretDetail(reveal), nil
		},
	})
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: database}}})
	deliver(p, p.stack.Update(enterKey))

	deliver(p, p.stack.Update(revealKey))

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
			p := openDetailOf(t, func(_ context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
				value := "(sensitive)"
				if reveal == name {
					value = "hunter2"
				}
				text := "{\n  \"values\": {\n" + strings.Repeat("    \"0\": \"x\",\n", 20) +
					"    " + tc.row + ": \"" + value + "\"" + strings.Repeat(",\n    \"z\": \"x\"", 20) + "\n  }\n}"
				return sdk.ResourceDetail{Text: text, Sensitive: []string{name}}, nil
			})
			p.View(60, 6)

			deliver(p, p.stack.Update(revealKey))

			if top := strings.Split(ansi.Strip(p.View(60, 6)), "\n")[2]; !strings.HasPrefix(top, "    "+tc.shown+`: "hunter2"`) {
				t.Errorf("the first line is %q, want the revealed attribute", top)
			}
		})
	}
}
