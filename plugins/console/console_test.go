package console

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newTestPlugin() *Plugin {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.WorkingDir = "/tmp/test"
	p.Init(h.Deps)
	return p
}

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "console" {
		t.Errorf("ID() = %q, want %q", p.ID(), "console")
	}
	if p.Name() != "Console" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Console")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	h := sdktest.NewDeps(svc)
	h.Ctx.WorkingDir = "/tmp/test"
	if cmd := p.Init(h.Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before activation")
	}
}

func TestPlugin_WhenActivated_ShouldSetDoneStatus(t *testing.T) {
	p := newTestPlugin()
	p.Activate()

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.status)
	}
	if !p.Ready() {
		t.Error("Ready() = false after Activate, want true")
	}
}

func TestPlugin_WhenActivatedWithoutChdirGuard_ShouldProceedToDone(t *testing.T) {
	p := newTestPlugin()
	p.Activate()

	// Without ChdirGuard, Activate proceeds to sdk.StatusDone (no scope gating)
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.status)
	}
}

func TestUpdate_WhenTypingCharacters_ShouldAppendToInput(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	// Type characters
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if p.input != "l" {
		t.Errorf("input = %q, want %q", p.input, "l")
	}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if p.input != "lo" {
		t.Errorf("input = %q, want %q", p.input, "lo")
	}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if p.input != "loc" {
		t.Errorf("input = %q, want %q", p.input, "loc")
	}
}

func TestUpdate_WhenBackspacePressed_ShouldRemoveLastCharacter(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "hello"

	p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if p.input != "hell" {
		t.Errorf("after backspace: input = %q, want %q", p.input, "hell")
	}

	// Backspace on empty does nothing
	p.input = ""
	p.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if p.input != "" {
		t.Errorf("backspace on empty: input = %q, want empty", p.input)
	}
}

func TestUpdate_WhenEnterWithInput_ShouldStartEvaluation(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "local.env"

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("enter with input: cmd = nil, want non-nil")
	}
	if p.status != StatusEvaluating {
		t.Errorf("status = %v, want StatusEvaluating", p.status)
	}
	if p.input != "" {
		t.Errorf("input = %q, want empty (cleared after enter)", p.input)
	}
	if len(p.pastInputs) != 1 {
		t.Errorf("len(pastInputs) = %d, want 1", len(p.pastInputs))
	}
	if p.pastInputs[0] != "local.env" {
		t.Errorf("pastInputs[0] = %q, want %q", p.pastInputs[0], "local.env")
	}
}

func TestUpdate_WhenEnterWithEmptyInput_ShouldReturnNil(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = ""

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("enter with empty input: cmd != nil, want nil")
	}
}

func TestUpdate_WhenEnterWithWhitespace_ShouldReturnNil(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "   "

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("enter with whitespace input: cmd != nil, want nil")
	}
}

func TestUpdate_WhenEnterDuringEvaluating_ShouldReturnNil(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating
	p.input = "something"

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("enter during evaluating: cmd != nil, want nil")
	}
}

func TestUpdate_WhenCtrlUPressed_ShouldClearInputAndResetHistory(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "some expr"
	p.historyIdx = 2

	p.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if p.input != "" {
		t.Errorf("after ctrl+u: input = %q, want empty", p.input)
	}
	if p.historyIdx != -1 {
		t.Errorf("after ctrl+u: historyIdx = %d, want -1", p.historyIdx)
	}
}

func TestUpdate_WhenEscPressed_ShouldEmitDeactivateMsg(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Error("esc: cmd = nil, want DeactivateMsg cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("esc cmd returned %T, want DeactivateMsg", msg)
	}
}

func TestUpdate_WhenEscDuringEvaluating_ShouldEmitDeactivateMsg(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("esc during evaluating: cmd = nil, want DeactivateMsg cmd")
	}
	if msg := cmd(); msg != (sdk.DeactivateMsg{}) {
		t.Errorf("esc cmd returned %T, want DeactivateMsg", msg)
	}
}

func TestHandleContextChanged_WhenEvaluating_ShouldDropTheResultAndAcceptInput(t *testing.T) {
	p := newTestPlugin()
	p.Activate()
	p.input = "1"
	_, evaluation := p.Update(tea.KeyMsg{Type: tea.KeyEnter})

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}})
	p.Update(evaluation())

	if p.HistoryLen() != 0 {
		t.Errorf("history has %d entries, want none from the previous context", p.HistoryLen())
	}
	if p.Status() != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.Status())
	}
}

func TestHandleContextChanged_GivenOnlyThePinsChanged_WhenEvaluating_ShouldKeepTheSession(t *testing.T) {
	for name, reason := range map[string]sdk.ContextChangeReason{
		"pins changed": sdk.ContextPinsChanged,
		"pins pruned":  sdk.ContextPinsPruned,
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin()
			p.Activate()
			p.input = "1"
			_, first := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
			p.Update(first())
			p.input = "2"
			_, second := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
			p.input = "typed"

			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/tmp/test"}, Reason: reason})
			p.Update(second())

			if p.HistoryLen() != 2 {
				t.Errorf("history has %d entries, want 2", p.HistoryLen())
			}
			if p.Input() != "typed" {
				t.Errorf("input = %q, want %q", p.Input(), "typed")
			}
			p.Update(tea.KeyMsg{Type: tea.KeyUp})
			if p.Input() != "2" {
				t.Errorf("recalled input = %q, want %q", p.Input(), "2")
			}
		})
	}
}

func TestUpdate_WhenReplResultSuccess_ShouldAddToHistory(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating

	result, cmd := p.Update(ReplResultMsg{Expr: "local.env", Output: "\"production\"\n", Err: nil})
	if cmd != nil {
		t.Errorf("ReplResultMsg success: cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.HistoryLen() != 1 {
		t.Errorf("len(history) = %d, want 1", updated.HistoryLen())
	}

	expr, res, errStr := updated.HistoryEntry(0)
	if expr != "local.env" {
		t.Errorf("history[0].Expr = %q, want %q", expr, "local.env")
	}
	if res != "\"production\"" {
		t.Errorf("history[0].Result = %q, want %q", res, "\"production\"")
	}
	if errStr != "" {
		t.Errorf("history[0].Error = %q, want empty", errStr)
	}
}

func TestUpdate_WhenReplResultError_ShouldAddErrorToHistory(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating

	result, cmd := p.Update(ReplResultMsg{Expr: "bad_expr", Output: "", Err: errors.New("eval failed")})
	if cmd != nil {
		t.Errorf("ReplResultMsg error: cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.HistoryLen() != 1 {
		t.Errorf("len(history) = %d, want 1", updated.HistoryLen())
	}

	expr, res, errStr := updated.HistoryEntry(0)
	if expr != "bad_expr" {
		t.Errorf("history[0].Expr = %q, want %q", expr, "bad_expr")
	}
	if res != "" {
		t.Errorf("history[0].Result = %q, want empty", res)
	}
	if errStr != "eval failed" {
		t.Errorf("history[0].Error = %q, want %q", errStr, "eval failed")
	}
}

func TestUpdate_WhenUpDownKeys_ShouldNavigateHistory(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.pastInputs = []string{"expr1", "expr2", "expr3"}
	p.input = "current"

	// Up arrow: recall last expression
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.input != "expr3" {
		t.Errorf("after first up: input = %q, want %q", p.input, "expr3")
	}
	if p.historyIdx != 2 {
		t.Errorf("after first up: historyIdx = %d, want 2", p.historyIdx)
	}

	// Up again
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.input != "expr2" {
		t.Errorf("after second up: input = %q, want %q", p.input, "expr2")
	}
	if p.historyIdx != 1 {
		t.Errorf("after second up: historyIdx = %d, want 1", p.historyIdx)
	}

	// Up again
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.input != "expr1" {
		t.Errorf("after third up: input = %q, want %q", p.input, "expr1")
	}
	if p.historyIdx != 0 {
		t.Errorf("after third up: historyIdx = %d, want 0", p.historyIdx)
	}

	// Up at boundary
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.input != "expr1" {
		t.Errorf("up at boundary: input = %q, want %q", p.input, "expr1")
	}

	// Down to go forward
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if p.input != "expr2" {
		t.Errorf("after down: input = %q, want %q", p.input, "expr2")
	}

	// Down more
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if p.input != "expr3" {
		t.Errorf("after second down: input = %q, want %q", p.input, "expr3")
	}

	// Down past end restores saved input
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if p.input != "current" {
		t.Errorf("down past end: input = %q, want %q", p.input, "current")
	}
	if p.historyIdx != -1 {
		t.Errorf("down past end: historyIdx = %d, want -1", p.historyIdx)
	}
}

func TestUpdate_WhenUpDownWithEmptyHistory_ShouldKeepCurrentInput(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.pastInputs = nil
	p.input = "current"

	// Up with no history does nothing
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.input != "current" {
		t.Errorf("up with no history: input = %q, want %q", p.input, "current")
	}

	// Down with no history idx does nothing
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if p.input != "current" {
		t.Errorf("down with no history: input = %q, want %q", p.input, "current")
	}
}

func TestUpdate_WhenMultipleResults_ShouldAccumulateHistory(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	// Simulate multiple evaluations
	p.Update(ReplResultMsg{Expr: "1+1", Output: "2\n", Err: nil})
	p.Update(ReplResultMsg{Expr: "2+2", Output: "4\n", Err: nil})
	p.Update(ReplResultMsg{Expr: "bad", Output: "", Err: errors.New("error")})

	if p.HistoryLen() != 3 {
		t.Errorf("len(history) = %d, want 3", p.HistoryLen())
	}

	expr, res, _ := p.HistoryEntry(0)
	if expr != "1+1" || res != "2" {
		t.Errorf("history[0] = (%q, %q), want (\"1+1\", \"2\")", expr, res)
	}

	expr, res, _ = p.HistoryEntry(1)
	if expr != "2+2" || res != "4" {
		t.Errorf("history[1] = (%q, %q), want (\"2+2\", \"4\")", expr, res)
	}

	expr, _, errStr := p.HistoryEntry(2)
	if expr != "bad" || errStr != "error" {
		t.Errorf("history[2] = (%q, err=%q), want (\"bad\", \"error\")", expr, errStr)
	}
}

func TestView_WhenLongHistory_ShouldNotPanicWithSmallHeight(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	// Add many entries to trigger scrolling
	for i := 0; i < 50; i++ {
		p.Update(ReplResultMsg{
			Expr:   "expr_" + string(rune('a'+i%26)),
			Output: "result_" + string(rune('a'+i%26)) + "\n",
			Err:    nil,
		})
	}

	if p.HistoryLen() != 50 {
		t.Errorf("len(history) = %d, want 50", p.HistoryLen())
	}

	// View should not panic with small height
	view := p.View(80, 10)
	if view == "" {
		t.Error("View with long history returned empty string")
	}
}

func TestView_WhenIdle_ShouldReturnNonEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusIdle) returned empty string")
	}
}

func TestView_WhenError_ShouldReturnNonEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusError
	p.errMsg = "something went wrong"

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusError) returned empty string")
	}
}

func TestView_WhenDone_ShouldReturnNonEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "local.env"

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone) returned empty string")
	}
}

func TestView_WhenNothingRan_ShouldSaySoInsteadOfShowingAResultOrAnError(t *testing.T) {
	svc := &sdktest.MockService{ConsoleFn: func(context.Context, string) (string, error) { return "", sdk.ErrNotRun }}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Activate()
	p.Update(p.Evaluate("1+1")())

	view := p.View(30, 10)

	if text := strings.ReplaceAll(view, "\n", ""); !strings.Contains(text, "> 1+1Not evaluated: this session only records terraform commands.") {
		t.Errorf("View() = %q, want the note that nothing ran", view)
	}
	if strings.Contains(view, "Error") {
		t.Errorf("View() = %q shows an error", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w > 30 {
			t.Errorf("line %q is %d cells wide, want at most 30", line, w)
		}
	}
}

type recordingService struct{ sdktest.MockService }

func (*recordingService) Commands() []sdk.Command { return nil }

func TestView_WhenTheServiceOnlyRecords_ShouldLabelThePromptWithinAnyWidth(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusDone, StatusEvaluating} {
		for _, input := range []string{"", "1", strings.Repeat("a", 60)} {
			svc := &recordingService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.Activate()
			p.status, p.input = status, input
			for width := 6; width <= 60; width++ {
				view := p.View(width, 1)
				label, _, _ := strings.Cut(view, ">")
				if !slices.Contains([]string{"not evaluated ", "not run ", "off"}, label) {
					t.Errorf("width %d: the prompt %q does not say that nothing is evaluated", width, view)
				}
				if got := lipgloss.Width(view); got > width || !strings.HasSuffix(view, "█") {
					t.Errorf("width %d: the prompt %q is %d cells wide, want the cursor on screen", width, view, got)
				}
			}
		}
	}
}

func TestView_WhenEvaluatingOnANarrowScreen_ShouldKeepThePromptWithinTheWidth(t *testing.T) {
	p := newTestPlugin()
	p.Activate()
	p.status = StatusEvaluating
	for width := 1; width <= 16; width++ {
		if got := lipgloss.Width(p.View(width, 5)); got > width {
			t.Errorf("the prompt is %d cells wide on a screen of %d", got, width)
		}
	}
	if view := p.View(15, 5); view != "> evaluating..." {
		t.Errorf("View(15) = %q, want the whole prompt", view)
	}
}

func TestView_WhenEvaluating_ShouldReturnNonEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(StatusEvaluating) returned empty string")
	}
}

func TestView_WhenHistoryPresent_ShouldReturnNonEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.history = []replEntry{
		{Expr: "local.env", Result: "\"production\""},
		{Expr: "bad", Error: "some error"},
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with history returned empty string")
	}
}

func TestView_WhenUnknownStatus_ShouldReturnEmpty(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfAndNil(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result.(*Plugin) != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestHistoryEntry_WhenOutOfBounds_ShouldReturnEmptyValues(t *testing.T) {
	p := newTestPlugin()

	expr, res, errStr := p.HistoryEntry(-1)
	if expr != "" || res != "" || errStr != "" {
		t.Error("HistoryEntry(-1) should return empty values")
	}

	expr, res, errStr = p.HistoryEntry(100)
	if expr != "" || res != "" || errStr != "" {
		t.Error("HistoryEntry(100) should return empty values")
	}
}

func TestFormatHistoryEntry_WhenCalled_ShouldFormatCorrectly(t *testing.T) {
	// Success entry
	entry := replEntry{Expr: "local.x", Result: "\"hello\""}
	formatted := FormatHistoryEntry(entry)
	if formatted != "> local.x\n\"hello\"" {
		t.Errorf("FormatHistoryEntry success = %q, want %q", formatted, "> local.x\n\"hello\"")
	}

	// Error entry
	entry = replEntry{Expr: "bad", Error: "not found"}
	formatted = FormatHistoryEntry(entry)
	if formatted != "> bad\nError: not found" {
		t.Errorf("FormatHistoryEntry error = %q, want %q", formatted, "> bad\nError: not found")
	}

	// Empty result
	entry = replEntry{Expr: "null_expr"}
	formatted = FormatHistoryEntry(entry)
	if formatted != "> null_expr" {
		t.Errorf("FormatHistoryEntry empty = %q, want %q", formatted, "> null_expr")
	}
}

func TestGetters_WhenFieldsSet_ShouldReturnCorrectValues(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "test"
	p.historyIdx = 2
	p.errMsg = "oops"
	p.pastInputs = []string{"x", "y"}

	if p.Status() != sdk.StatusDone {
		t.Errorf("Status() = %v, want sdk.StatusDone", p.Status())
	}
	if p.Input() != "test" {
		t.Errorf("Input() = %q, want %q", p.Input(), "test")
	}
	if p.HistoryIdx() != 2 {
		t.Errorf("HistoryIdx() = %d, want 2", p.HistoryIdx())
	}
	if p.ErrMsg() != "oops" {
		t.Errorf("ErrMsg() = %q, want %q", p.ErrMsg(), "oops")
	}
	if len(p.PastInputs()) != 2 {
		t.Errorf("len(PastInputs()) = %d, want 2", len(p.PastInputs()))
	}
}

func TestHandleContextChanged_WhenCalled_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.WorkingDir = "/old/ctx"
	p.Init(h.Deps)

	// Simulate state accumulation
	p.history = []replEntry{{Expr: "old", Result: "stale"}}
	p.pastInputs = []string{"old"}

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{
		WorkingDir: "/new/ctx",
		Service:    svc,
	}})

	if len(p.history) != 0 {
		t.Errorf("history should be reset on context change, got %d entries", len(p.history))
	}
	if len(p.pastInputs) != 0 {
		t.Errorf("pastInputs should be reset on context change, got %d entries", len(p.pastInputs))
	}
}

func TestHints_WhenStatusDone_ShouldReturnREPLHints(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone

	hints := p.Hints()
	if len(hints) != 5 {
		t.Fatalf("Hints() returned %d hints, want 5", len(hints))
	}
	if hints[0].Key != "Enter" || hints[0].Description != "evaluate" {
		t.Errorf("hints[0] = {%q, %q}, want {\"Enter\", \"evaluate\"}", hints[0].Key, hints[0].Description)
	}
	if hints[1].Key != "↑↓" || hints[1].Description != "history" {
		t.Errorf("hints[1] = {%q, %q}, want {\"↑↓\", \"history\"}", hints[1].Key, hints[1].Description)
	}
	if hints[2].Key != "PgUp/PgDn" || hints[2].Description != "scroll" {
		t.Errorf("hints[2] = {%q, %q}, want {\"PgUp/PgDn\", \"scroll\"}", hints[2].Key, hints[2].Description)
	}
	if hints[3].Key != "^U" || hints[3].Description != "clear" {
		t.Errorf("hints[3] = {%q, %q}, want {\"^U\", \"clear\"}", hints[3].Key, hints[3].Description)
	}
	if hints[4].Key != "esc" || hints[4].Description != "back" {
		t.Errorf("hints[4] = {%q, %q}, want {\"esc\", \"back\"}", hints[4].Key, hints[4].Description)
	}
}

func TestHints_WhenStatusEvaluating_ShouldReturnREPLHints(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating

	hints := p.Hints()
	if len(hints) != 5 {
		t.Fatalf("Hints() returned %d hints, want 5", len(hints))
	}
	if hints[0].Key != "Enter" {
		t.Errorf("hints[0].Key = %q, want \"Enter\"", hints[0].Key)
	}
}

func TestHints_GivenTheServiceEvaluatesOrOnlyRecords_ShouldNameWhatEnterDoes(t *testing.T) {
	cases := []struct {
		name string
		svc  sdk.Service
		want string
	}{
		{"evaluates", &sdktest.MockService{}, "evaluate"},
		{"only records", &recordingService{}, "record"},
	}
	for _, tc := range cases {
		for _, status := range []sdk.Status{sdk.StatusDone, StatusEvaluating} {
			p := New(tc.svc).(*Plugin)
			p.Init(sdktest.NewDeps(tc.svc).Deps)
			p.status = status

			if got, want := p.Hints()[0], (sdk.KeyHint{Key: "Enter", Description: tc.want}); got != want {
				t.Errorf("%s, status %v: Hints()[0] = %+v, want %+v", tc.name, status, got, want)
			}
		}
	}
}

func TestHints_WhenStatusError_ShouldReturnBackHints(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusError

	hints := p.Hints()
	expected := (sdk.HintSetQuit).Hints()
	if len(hints) != len(expected) {
		t.Fatalf("Hints() returned %d hints, want %d", len(hints), len(expected))
	}
	if hints[0].Key != "q" || hints[0].Description != "quit" {
		t.Errorf("hints[0] = {%q, %q}, want {\"q\", \"back\"}", hints[0].Key, hints[0].Description)
	}
}

func TestHints_WhenStatusIdle_ShouldReturnBackHints(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusIdle

	hints := p.Hints()
	expected := (sdk.HintSetQuit).Hints()
	if len(hints) != len(expected) {
		t.Fatalf("Hints() returned %d hints, want %d", len(hints), len(expected))
	}
}

func TestHistory_ShouldReturnHistorySlice(t *testing.T) {
	p := newTestPlugin()
	p.history = []replEntry{
		{Expr: "a", Result: "1"},
		{Expr: "b", Error: "fail"},
	}

	h := p.History()
	if len(h) != 2 {
		t.Fatalf("History() returned %d entries, want 2", len(h))
	}
	if h[0].Expr != "a" || h[0].Result != "1" {
		t.Errorf("History()[0] = {%q, %q}, want {\"a\", \"1\"}", h[0].Expr, h[0].Result)
	}
	if h[1].Expr != "b" || h[1].Error != "fail" {
		t.Errorf("History()[1] = {%q, err=%q}, want {\"b\", \"fail\"}", h[1].Expr, h[1].Error)
	}
}

func TestRenderREPL_WhenHeightVerySmall_ShouldUseMinHistoryLines(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.history = []replEntry{
		{Expr: "a", Result: "1"},
		{Expr: "b", Result: "2"},
		{Expr: "c", Result: "3"},
	}

	view := p.View(80, 2)
	if view == "" {
		t.Error("View with height=2 returned empty string")
	}
}

func TestRenderREPL_WhenHeightExactlyAtThreshold_ShouldNotPanic(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.history = []replEntry{
		{Expr: "x", Result: "y"},
	}

	view := p.View(80, 5)
	if view == "" {
		t.Error("View with height=5 returned empty string")
	}
}

func TestRenderREPL_WhenEntryHasEmptyResult_ShouldRenderWithoutResultLine(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.history = []replEntry{
		{Expr: "null_expr", Result: "", Error: ""},
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with empty result entry returned empty string")
	}
}

func TestRenderREPL_WhenHistoryHasMultilineResult_ShouldSplitLines(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.history = []replEntry{
		{Expr: "multiline", Result: "line1\nline2\nline3"},
	}

	view := p.View(80, 24)
	if !strings.Contains(view, "line1") {
		t.Error("View should contain first line of multiline result")
	}
	if !strings.Contains(view, "line3") {
		t.Error("View should contain last line of multiline result")
	}
}

func TestPlugin_WhenCapturesKeysInDone_ShouldReturnTrue(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	if !p.CapturesKeys() {
		t.Error("CapturesKeys() in Done should be true")
	}
}

func TestPlugin_WhenCapturesKeysInIdle_ShouldReturnFalse(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusIdle
	if p.CapturesKeys() {
		t.Error("CapturesKeys() in Idle should be false")
	}
}

func TestPlugin_WhenQKeyWithNonEmptyInput_ShouldAppendQ(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "hello"

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Error("q with non-empty input: cmd != nil, want nil")
	}
	if p.input != "helloq" {
		t.Errorf("input = %q, want %q", p.input, "helloq")
	}
	if p.historyIdx != -1 {
		t.Errorf("historyIdx = %d, want -1", p.historyIdx)
	}
}

func TestPlugin_WhenQKeyWithEmptyInputDuringEvaluating_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin()
	p.status = StatusEvaluating
	p.input = ""

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Error("q during evaluating: cmd != nil, want nil")
	}
	if p.input != "q" {
		t.Errorf("input = %q, want %q (appended since evaluating captures keys)", p.input, "q")
	}
}

func TestPlugin_WhenNonPrintableKey_ShouldNotAppend(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "hello"

	p.Update(tea.KeyMsg{Type: tea.KeyTab})
	if p.input != "hello" {
		t.Errorf("input = %q after tab, want %q (unchanged)", p.input, "hello")
	}
}

func TestPlugin_WhenCtrlHKey_ShouldBackspace(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = "hello"

	p.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	if p.input != "hell" {
		t.Errorf("input after ctrl+h = %q, want %q", p.input, "hell")
	}
}

func TestPlugin_WhenQKeyWithEmptyInputNotEvaluating_ShouldDeactivate(t *testing.T) {
	p := newTestPlugin()
	p.status = sdk.StatusDone
	p.input = ""

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q with empty input in Done: cmd = nil, want DeactivateMsg cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("q cmd returned %T, want DeactivateMsg", msg)
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.history = []replEntry{{Expr: "kept"}}
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
	if len(p.history) != 1 {
		t.Errorf("history = %v, want it kept on nil Next", p.history)
	}
}

func TestEvaluate_WhenServiceAnswers_ShouldCarryItsResult(t *testing.T) {
	failure := errors.New("terraform console:\nError: nope")
	tests := []struct {
		name string
		out  string
		err  error
	}{
		{"output", "2\n", nil},
		{"error", "", failure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{ConsoleFn: func(context.Context, string) (string, error) {
				return tt.out, tt.err
			}}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			msg := p.Evaluate("1+1")()

			if want := (ReplResultMsg{Expr: "1+1", Output: tt.out, Err: tt.err}); msg != want {
				t.Errorf("Evaluate() msg = %#v, want %#v", msg, want)
			}
			if !slices.Equal(svc.ConsoleCalls, []string{"1+1"}) {
				t.Errorf("ConsoleCalls = %v, want [1+1]", svc.ConsoleCalls)
			}
		})
	}
}

// startEvaluation runs an evaluation that lasts until its context is cancelled
// and returns that context.
func startEvaluation(t *testing.T, p *Plugin, svc *sdktest.MockService) context.Context {
	t.Helper()
	started := make(chan context.Context, 1)
	svc.ConsoleFn = func(ctx context.Context, _ string) (string, error) {
		started <- ctx
		<-ctx.Done()
		return "", ctx.Err()
	}
	cmd := p.Evaluate("1+1")
	done := make(chan struct{})
	go func() {
		defer close(done)
		cmd()
	}()
	t.Cleanup(func() {
		p.Cancel()
		<-done
	})
	select {
	case ctx := <-started:
		return ctx
	case <-time.After(2 * time.Second):
		t.Fatal("evaluation did not reach the service")
		return nil
	}
}

func TestPlugin_WhenStopped_ShouldCancelTheEvaluationInFlight(t *testing.T) {
	tests := []struct {
		name string
		stop func(p *Plugin)
	}{
		{"Cancel", func(p *Plugin) { p.Cancel() }},
		{"Shutdown", func(p *Plugin) { p.Shutdown() }},
		{"the next evaluation", func(p *Plugin) { p.Evaluate("2+2") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			tt.stop(p) // nothing in flight
			ctx := startEvaluation(t, p, svc)

			tt.stop(p)

			if !errors.Is(ctx.Err(), context.Canceled) {
				t.Errorf("evaluation context error = %v, want context.Canceled", ctx.Err())
			}
		})
	}
}

func TestEvaluate_WhenContextChanged_ShouldCallTheNewService(t *testing.T) {
	old, next := &sdktest.MockService{}, &sdktest.MockService{}
	p := New(old).(*Plugin)
	p.Init(sdktest.NewDeps(old).Deps)

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/next", Service: next}})
	p.Evaluate("1+1")()

	if len(old.ConsoleCalls) != 0 || !slices.Equal(next.ConsoleCalls, []string{"1+1"}) {
		t.Errorf("calls: old = %v, new = %v; want only the new service called", old.ConsoleCalls, next.ConsoleCalls)
	}
}

func TestView_WhenErrorHasManyLines_ShouldKeepTheInputLineOnScreen(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"short error shows every line", []string{"first", "second", "third"}, []string{"Error: first", "second", "third"}},
		{"long error keeps its start", []string{"first", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10", "l11", "last"}, []string{"Error: first", "l2", "l3"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin()
			p.Activate()
			p.input = "typed"
			p.Update(ReplResultMsg{Expr: "bad", Err: errors.New(strings.Join(tt.lines, "\n"))})

			view := p.View(80, 10)

			rows := strings.Split(view, "\n")
			if len(rows) > 10 {
				t.Errorf("View() has %d lines, want at most 10:\n%s", len(rows), view)
			}
			if !strings.Contains(rows[len(rows)-1], "typed") {
				t.Errorf("last line = %q, want the input line", rows[len(rows)-1])
			}
			for _, want := range tt.want {
				if !strings.Contains(view, want) {
					t.Errorf("View() misses %q:\n%s", want, view)
				}
			}
		})
	}
}

func numberedLines(prefix string, count int) string {
	lines := make([]string, count)
	for i := range lines {
		lines[i] = fmt.Sprintf("%s%02d.", prefix, i+1)
	}
	return strings.Join(lines, "\n")
}

func press(p *Plugin, keys ...tea.KeyType) {
	for _, key := range keys {
		p.Update(tea.KeyMsg{Type: key})
	}
}

func TestView_WhenPagingThroughTheHistory_ShouldReachEveryLineAndStopAtTheEnds(t *testing.T) {
	const height = 8
	p := newTestPlugin()
	p.Activate()
	p.Update(ReplResultMsg{Expr: "local.many", Output: numberedLines("r", 40)})

	bottom := p.View(80, height)
	if !strings.Contains(bottom, "r40.") {
		t.Fatalf("a new result is not in view:\n%s", bottom)
	}
	seen := bottom
	for range 10 {
		press(p, tea.KeyPgUp)
		seen += p.View(80, height)
	}
	for i := 1; i <= 40; i++ {
		if line := fmt.Sprintf("r%02d.", i); !strings.Contains(seen, line) {
			t.Errorf("paging up never showed %s", line)
		}
	}
	top := p.View(80, height)
	if !strings.Contains(top, "> local.many") {
		t.Errorf("paging up did not end at the first line:\n%s", top)
	}

	press(p, tea.KeyPgDown)
	if view := p.View(80, height); view == top {
		t.Error("one page down from the top moved nothing: paging up went past it")
	}
	for range 10 {
		press(p, tea.KeyPgDown)
	}
	if view := p.View(80, height); view != bottom {
		t.Errorf("paging down ended at\n%s\nwant\n%s", view, bottom)
	}
	press(p, tea.KeyPgUp)
	if view := p.View(80, height); view == bottom {
		t.Error("one page up from the bottom moved nothing: paging down went past it")
	}
}

func TestView_WhenAResultArrivesWhileScrolledUp_ShouldShowIt(t *testing.T) {
	p := newTestPlugin()
	p.Activate()
	p.Update(ReplResultMsg{Expr: "a", Output: numberedLines("r", 40)})
	p.View(80, 8)
	press(p, tea.KeyPgUp, tea.KeyPgUp)

	p.Update(ReplResultMsg{Expr: "b", Output: "fresh"})

	if view := p.View(80, 8); !strings.Contains(view, "fresh") {
		t.Errorf("the new result is out of view:\n%s", view)
	}
}

func TestUpdate_WhenPaging_ShouldKeepTheInputAndItsRecall(t *testing.T) {
	p := newTestPlugin()
	p.Activate()
	p.pastInputs = []string{"one", "two"}
	p.input = "typed"
	press(p, tea.KeyUp)

	press(p, tea.KeyPgUp, tea.KeyPgDown)

	if p.input != "two" || p.historyIdx != 1 {
		t.Errorf("input = %q, recall index = %d; paging changed them", p.input, p.historyIdx)
	}
	press(p, tea.KeyDown)
	if p.input != "typed" {
		t.Errorf("input = %q, want the draft back", p.input)
	}
}

func TestView_WhenALineIsWiderThanTheScreen_ShouldWrapItSoItsEndIsReachable(t *testing.T) {
	for _, msg := range []ReplResultMsg{
		{Expr: "x", Output: strings.Repeat("a", 100) + "END"},
		{Expr: "x", Err: errors.New(strings.Repeat("a", 100) + "END")},
		{Expr: strings.Repeat("a", 100) + "END", Output: "1"},
	} {
		p := newTestPlugin()
		p.Activate()
		p.Update(msg)

		if view := p.View(40, 12); !strings.Contains(view, "END") {
			t.Errorf("the end of a long line is cut off:\n%s", view)
		}
	}
}

func TestView_WhenAWarningPrecedesTheError_ShouldStartAtTheErrorHeading(t *testing.T) {
	warning := numberedLines("│ warning", 12)
	for _, heading := range []string{"Error: Error acquiring the state lock", "│ Error: Reference to undeclared input variable"} {
		p := newTestPlugin()
		p.Activate()
		p.Update(ReplResultMsg{Expr: "x", Err: errors.New("terraform console:\n" + warning + "\n" + heading + "\n" + numberedLines("detail", 12))})

		if view := p.View(80, 8); !strings.HasPrefix(view, heading) {
			t.Errorf("View() does not start at %q:\n%s", heading, view)
		}
		press(p, tea.KeyPgUp)
		if view := p.View(80, 8); !strings.Contains(view, "warning12.") {
			t.Errorf("the warning above the heading is out of reach:\n%s", view)
		}
	}
}
