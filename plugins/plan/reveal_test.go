package plan

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const (
	newPassword = `"new"`
	newToken    = `"t2"`
)

var (
	revealKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}
	enterKey  = tea.KeyMsg{Type: tea.KeyEnter}
	escKey    = tea.KeyMsg{Type: tea.KeyEsc}
)

func secretChange(before ...sdk.AttributeDiff) sdk.PlanChange {
	return sdk.PlanChange{
		Resource: sdk.Resource{Address: "aws_db_instance.main"},
		Action:   sdk.ActionUpdate,
		AttributeDiffs: append(before,
			sdk.AttributeDiff{Key: "password", OldValue: `"old"`, NewValue: newPassword, Sensitive: true},
			sdk.AttributeDiff{Key: "size", OldValue: `"small"`, NewValue: `"large"`},
			sdk.AttributeDiff{Key: "token", OldValue: `"t1"`, NewValue: newToken, Sensitive: true},
		),
	}
}

// openDetail returns a plugin on the details of change.
func openDetail(t *testing.T, change sdk.PlanChange) *Plugin {
	t.Helper()
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{change})
	pressKey(t, p, enterKey)
	return p
}

func detailView(p *Plugin) string { return ansi.Strip(p.View(80, 40)) }

func expectValues(t *testing.T, step, view string, password, token bool) {
	t.Helper()
	if strings.Contains(view, newPassword) != password || strings.Contains(view, newToken) != token {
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
	p := openDetail(t, secretChange())
	expectValues(t, "opened", detailView(p), false, false)
	for i, step := range []struct {
		password, token bool
		hint            string
	}{{true, false, "reveal"}, {false, true, "hide"}, {false, false, "reveal"}, {true, false, "reveal"}} {
		pressKey(t, p, revealKey)

		name := fmt.Sprintf("press %d", i+1)
		expectValues(t, name, detailView(p), step.password, step.token)
		if got := hintOf(p, "x"); got != step.hint {
			t.Errorf("%s: hint = %q, want %q", name, got, step.hint)
		}
	}
}

func TestReveal_GivenAMultiLineValue_ShouldShowItsChangedLines(t *testing.T) {
	change := secretChange()
	change.AttributeDiffs = []sdk.AttributeDiff{{Key: "user_data", OldValue: `"a\nhunter2"`, NewValue: `"a\nhunter3"`, Sensitive: true}}
	p := openDetail(t, change)

	pressKey(t, p, revealKey)

	if view := detailView(p); !strings.Contains(view, "    - hunter2") || !strings.Contains(view, "    + hunter3") {
		t.Errorf("view =\n%s\nwant the changed lines", view)
	}
}

func TestReveal_WhenTheDetailCloses_ShouldHideTheValue(t *testing.T) {
	for name, closeDetail := range map[string]func(p *Plugin){
		"Esc":                    func(p *Plugin) { p.stack.Update(escKey) },
		"q, which the App takes": func(p *Plugin) { p.Stack().Clear() },
		"a new plan": func(p *Plugin) {
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{secretChange()}}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := openDetail(t, secretChange())
			pressKey(t, p, revealKey)
			expectValues(t, "setup", detailView(p), true, false)

			closeDetail(p)
			expectValues(t, "closed", detailView(p), false, false)
			pressKey(t, p, enterKey)

			expectValues(t, "opened again", detailView(p), false, false)
		})
	}
}

func TestReveal_WhenTheViewIsLeft_ShouldHideTheValueAndKeepTheDetail(t *testing.T) {
	p := openDetail(t, secretChange())
	hidden := detailView(p)
	pressKey(t, p, revealKey)

	p.Leave()

	if view := detailView(p); view != hidden {
		t.Errorf("view =\n%s\nwant\n%s", view, hidden)
	}
}

func TestReveal_WhenTheRiskArrives_ShouldKeepTheRevealedAttribute(t *testing.T) {
	change := secretChange()
	change.Risk = sdk.RiskHigh
	p := openDetail(t, change)
	pressKey(t, p, revealKey)
	pressKey(t, p, revealKey)

	classifyAsChangeRisk(p, change)

	view := detailView(p)
	expectValues(t, "assessed", view, false, true)
	if !strings.Contains(view, "[HIGH]") || hintOf(p, "x") != "hide" {
		t.Errorf("hint = %q, view =\n%s\nwant x hide and the risk", hintOf(p, "x"), view)
	}

	p.Leave()

	view = detailView(p)
	expectValues(t, "left", view, false, false)
	if !strings.Contains(view, "[HIGH]") {
		t.Errorf("view =\n%s\nwant the risk kept", view)
	}
}

func TestReveal_GivenALongDetail_ShouldScrollToTheAttribute(t *testing.T) {
	var before []sdk.AttributeDiff
	for i := range 20 {
		before = append(before, sdk.AttributeDiff{Key: fmt.Sprintf("attribute%02d", i), OldValue: `"a"`, NewValue: `"b"`})
	}
	for _, wrap := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrap=%t", wrap), func(t *testing.T) {
			p := openDetail(t, secretChange(before...))
			if wrap {
				pressKey(t, p, tea.KeyMsg{Type: tea.KeyCtrlW})
			}
			if view := ansi.Strip(p.View(16, 6)); strings.Contains(view, "password") {
				t.Fatalf("setup: the attribute is on screen:\n%s", view)
			}

			pressKey(t, p, revealKey)

			if view := ansi.Strip(p.View(16, 6)); !strings.Contains(view, "password") {
				t.Errorf("view =\n%s\nwant the password line", view)
			}
		})
	}
}

func TestReveal_GivenALongerNameBeforeTheAttribute_ShouldScrollToTheAttribute(t *testing.T) {
	change := secretChange(sdk.AttributeDiff{Key: "password_hash", OldValue: `"a"`, NewValue: `"b"`})
	p := openDetail(t, change)
	p.View(40, 8)

	pressKey(t, p, revealKey)

	body := strings.Split(ansi.Strip(p.View(40, 8)), "\n")[2]
	if !strings.HasPrefix(body, "  password (sensitive):") {
		t.Errorf("the first line is %q, want the revealed attribute", body)
	}
}

func TestReveal_GivenARecording_ShouldRefuse(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := New(svc).(*Plugin), sdktest.NewDeps(svc)
	h.Deps.Recording = true
	p.Init(h.Deps)
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{secretChange()}}})
	pressKey(t, p, enterKey)

	cmd := pressKey(t, p, revealKey)

	if cmd == nil {
		t.Fatal("x gives no reason")
	}
	if got, want := cmd(), (sdk.ActionRefusedMsg{Reason: "Values stay hidden while tfui records"}); got != want {
		t.Errorf("message = %#v, want %#v", got, want)
	}
	expectValues(t, "refused", detailView(p), false, false)
	if hint := hintOf(p, "x"); hint != "" {
		t.Errorf("hints x %s, which is refused", hint)
	}
}

func TestReveal_GivenNothingSensitive_ShouldOfferNoKey(t *testing.T) {
	change := secretChange()
	change.AttributeDiffs = slices.DeleteFunc(change.AttributeDiffs, func(d sdk.AttributeDiff) bool { return d.Sensitive })
	p := openDetail(t, change)
	before := detailView(p)

	cmd := pressKey(t, p, revealKey)

	if hint := hintOf(p, "x"); hint != "" {
		t.Errorf("hints x %s with nothing to reveal", hint)
	}
	if cmd != nil || detailView(p) != before {
		t.Errorf("x did something: view =\n%s", detailView(p))
	}
}

func TestReveal_WhenXIsPressed_ShouldLogNoValue(t *testing.T) {
	svc, log := &sdktest.MockService{}, &bytes.Buffer{}
	p, h := New(svc).(*Plugin), sdktest.NewDeps(svc)
	h.Deps.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	p.Init(h.Deps)
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{{
		Resource:       sdk.Resource{Address: "aws_db_instance.main"},
		Action:         sdk.ActionUpdate,
		AttributeDiffs: []sdk.AttributeDiff{{Key: "password", OldValue: `"hunter2"`, NewValue: `"hunter3"`, Sensitive: true}},
	}}}})
	pressKey(t, p, enterKey)

	pressKey(t, p, revealKey)

	if !strings.Contains(detailView(p), "hunter3") {
		t.Fatal("setup: the value is not shown")
	}
	if strings.Contains(log.String(), "hunter") {
		t.Errorf("log holds the value:\n%s", log)
	}
}

func TestReveal_GivenControlCharactersInAName_ShouldEscapeThemAndScrollToIt(t *testing.T) {
	var diffs []sdk.AttributeDiff
	for i := range 20 {
		diffs = append(diffs, sdk.AttributeDiff{Key: fmt.Sprintf("attribute%02d", i), OldValue: `"a"`, NewValue: `"b"`})
	}
	diffs = append(diffs, sdk.AttributeDiff{Key: "p\x1b[2J", OldValue: `"old"`, NewValue: newPassword, Sensitive: true})
	p := openDetail(t, secretChange(diffs...))
	p.View(40, 8)

	pressKey(t, p, revealKey)

	view := p.View(40, 8)
	if body := strings.Split(ansi.Strip(view), "\n")[2]; !strings.HasPrefix(body, `  p\x1b[2J (sensitive):`) {
		t.Errorf("the first line is %q, want the revealed attribute", body)
	}
	if strings.Contains(view, "\x1b[2J") || !strings.Contains(view, newPassword) {
		t.Errorf("view = %q, want the value and no escape sequence of the name", view)
	}
}
