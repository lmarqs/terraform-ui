package apply

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "apply" {
		t.Errorf("ID() = %q, want %q", p.ID(), "apply")
	}
	if p.Name() != "Apply" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Apply")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(sdktest.NewDeps(svc).Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before activation")
	}
}

func TestRequestApply_WhenCalled_ShouldEnterConfirmingState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	p.SetPlanFile("/tmp/foo.tfplan")
	p.RequestApply()

	if p.status != StatusConfirming {
		t.Errorf("status = %v, want StatusConfirming", p.status)
	}
	if p.confirmed {
		t.Error("confirmed = true, want false")
	}
	if !p.IsConfirming() {
		t.Error("IsConfirming() = false, want true")
	}
}

func TestSetPlanFile_WhenSet_ShouldBeStaged(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.SetPlanFile("/tmp/staged.tfplan")
	if p.PlanFile() != "/tmp/staged.tfplan" {
		t.Errorf("PlanFile() = %q, want /tmp/staged.tfplan", p.PlanFile())
	}
}

func TestConfirm_WhenCalled_ShouldRunApplyWithStagedPlanFile(t *testing.T) {
	var got sdk.ApplyOptions
	svc := &sdktest.MockService{
		ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
			got = opts
			return nil
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.SetPlanFile("/tmp/foo.tfplan")
	p.status = StatusConfirming

	cmd := p.Confirm()
	if cmd == nil {
		t.Fatal("Confirm() returned nil cmd")
	}
	drainBatchUntilApplyResult(t, cmd)

	if got.PlanFile != "/tmp/foo.tfplan" {
		t.Errorf("ApplyOptions.PlanFile = %q, want /tmp/foo.tfplan", got.PlanFile)
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want StatusLoading", p.status)
	}
	if !p.confirmed {
		t.Error("confirmed = false, want true")
	}
}

// drainBatchUntilApplyResult fans out the cmds from a (possibly nested)
// tea.Batch, runs each in a goroutine, and returns once the apply leaf has
// produced ApplyResultMsg. We can't run cmds sequentially because the batch
// pairs the service call with a WaitForLine that blocks until the writer
// closes — bubbletea only sees them concurrently in a real run loop.
func drainBatchUntilApplyResult(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	done := make(chan ApplyResultMsg, 1)
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		go func() {
			msg := c()
			if r, ok := msg.(ApplyResultMsg); ok {
				select {
				case done <- r:
				default:
				}
				return
			}
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					run(sub)
				}
			}
		}()
	}
	run(cmd)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for ApplyResultMsg")
	}
}

func TestAbort_WhenCalled_ShouldResetToIdle(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming
	p.confirmed = true

	p.Abort()
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle", p.status)
	}
	if p.confirmed {
		t.Error("confirmed = true after abort, want false")
	}
}

// flattenCmd executes cmd, expanding any tea.Batch into its leaf messages.
func flattenCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, flattenCmd(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func hasMsg[T tea.Msg](msgs []tea.Msg) bool {
	for _, m := range msgs {
		if _, ok := m.(T); ok {
			return true
		}
	}
	return false
}

func TestUpdate_WhenApplyResultSuccess_ShouldClearPins(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	h := sdktest.NewDeps(&sdktest.MockService{})
	p.Init(h.Deps)
	p.status = sdk.StatusLoading
	p.planFile = "/tmp/foo.tfplan"
	p.timer.Start()

	result, cmd := p.Update(ApplyResultMsg{Err: nil, Duration: 5 * time.Second})
	if cmd == nil {
		t.Fatal("Update(ApplyResultMsg) cmd = nil, want the pin clear")
	}
	msgs := flattenCmd(cmd)
	if !hasMsg[sdk.PinClearRequestMsg](msgs) {
		t.Errorf("terminal cmd should clear pins on apply success, got %v", msgs)
	}
	if h.ClearPinsCount != 1 {
		t.Errorf("ClearPinsCount = %d, want 1 (pins cleared on apply success)", h.ClearPinsCount)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.timer.Running() {
		t.Error("timer still running after result, want stopped")
	}
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
	if updated.planFile != "" {
		t.Errorf("planFile = %q, want cleared after consumed", updated.planFile)
	}
}

func TestUpdate_WhenApplyResultError_ShouldTransitionToErrorAndClearPins(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	h := sdktest.NewDeps(&sdktest.MockService{})
	p.Init(h.Deps)
	p.status = sdk.StatusLoading

	result, cmd := p.Update(ApplyResultMsg{Err: errors.New("apply failed"), Duration: 3 * time.Second})
	msgs := flattenCmd(cmd)
	if !hasMsg[sdk.PinClearRequestMsg](msgs) {
		t.Errorf("terminal cmd should clear pins on apply error, got %v", msgs)
	}
	if h.ClearPinsCount != 1 {
		t.Errorf("ClearPinsCount = %d, want 1 (pins cleared on apply error)", h.ClearPinsCount)
	}
	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "apply failed" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "apply failed")
	}
}

func TestUpdate_WhenTimerTickWhileRunning_ShouldReturnNextTickCmd(t *testing.T) {
	t.Parallel()
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd == nil {
		t.Error("Update(TimerTickMsg) while timer running: cmd = nil, want non-nil (next tick)")
	}
}

func TestUpdate_WhenTimerTickWhileStopped_ShouldReturnNilCmd(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd != nil {
		t.Error("Update(TimerTickMsg) while timer stopped: cmd != nil, want nil")
	}
}

func TestUpdate_WhenEnterInIdleWithoutPlanFile_ShouldStayIdle(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.status != sdk.StatusIdle {
		t.Errorf("after enter in idle without a plan file: status = %v, want StatusIdle", p.status)
	}
}

func TestUpdate_WhenYInConfirming_ShouldStartApply(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = StatusConfirming

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Error("after y in confirming: cmd = nil, want non-nil")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after y: status = %v, want sdk.StatusLoading", p.status)
	}
}

func TestUpdate_WhenUpperYInConfirming_ShouldStartApply(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = StatusConfirming

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}})
	if cmd == nil {
		t.Error("after Y in confirming: cmd = nil, want non-nil")
	}
}

func TestUpdate_WhenEnterInConfirming_ShouldWaitForY(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = StatusConfirming

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("after enter in confirming: cmd != nil, want nil")
	}
	if !p.IsConfirming() {
		t.Fatalf("after enter: status = %v, want StatusConfirming", p.status)
	}

	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Error("after y: cmd = nil, want non-nil")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after y: status = %v, want sdk.StatusLoading", p.status)
	}
}

func TestUpdate_WhenNInConfirming_ShouldAbort(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if p.status != sdk.StatusIdle {
		t.Errorf("after n in confirming: status = %v, want sdk.StatusIdle", p.status)
	}
}

func TestUpdate_WhenUpperNInConfirming_ShouldAbort(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'N'}})
	if p.status != sdk.StatusIdle {
		t.Errorf("after N in confirming: status = %v, want sdk.StatusIdle", p.status)
	}
}

func TestUpdate_WhenEscInConfirming_ShouldAbort(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.status != sdk.StatusIdle {
		t.Errorf("after esc in confirming: status = %v, want sdk.StatusIdle", p.status)
	}
}

func TestUpdate_WhenCtrlRInError_ShouldRetry(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = sdk.StatusError

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after r in error: cmd = nil, want non-nil (retry)")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after r in error: status = %v, want sdk.StatusLoading", p.status)
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfWithNoCmd(t *testing.T) {
	p := New(&sdktest.MockService{})

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestView_WhenIdle_ShouldShowReadyMessage(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if !strings.Contains(view, "plan") || !strings.Contains(view, "apply") {
		t.Errorf("view should indicate run plan first then apply, got %q", view)
	}
}

func TestView_WhenConfirming_ShouldShowConfirmationPrompt(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	view := p.View(80, 24)
	if !strings.Contains(view, "apply") {
		t.Errorf("view should ask about applying changes, got %q", view)
	}
	if !strings.Contains(view, "y") || !strings.Contains(view, "n") {
		t.Errorf("view should show y/n prompt options, got %q", view)
	}
}

func TestView_WhenLoading_ShouldShowRunningState(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading
	p.timer.Start()

	view := p.View(80, 24)
	if !strings.Contains(view, "Applying") {
		t.Errorf("view should indicate applying changes, got %q", view)
	}
}

func TestView_WhenDone_ShouldShowTerraformCounts(t *testing.T) {
	tests := []struct {
		name   string
		counts *sdk.ApplyCounts
		width  int
		want   string
	}{
		{
			name:   "tally from terraform is shown",
			counts: &sdk.ApplyCounts{Added: 1},
			width:  80,
			want:   "Apply complete. Resources: 1 added, 0 changed, 0 destroyed.",
		},
		{name: "no tally shows no numbers", width: 80, want: "Apply complete."},
		{
			name:   "narrow view wraps the sentence",
			counts: &sdk.ApplyCounts{Added: 1},
			width:  30,
			want:   "Apply complete. Resources: 1 added, 0 changed, 0 destroyed.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
			p.Update(ApplyResultMsg{Counts: tt.counts})

			rows := strings.Split(ansi.Strip(p.View(tt.width, 24)), "\n")

			for _, row := range rows {
				if ansi.StringWidth(row) > tt.width {
					t.Errorf("row %q is wider than %d", row, tt.width)
				}
			}
			last := len(rows) - 1
			if got := strings.Join(rows[:last], ""); got != tt.want {
				t.Errorf("view says %q, want %q", got, tt.want)
			}
			if !strings.HasPrefix(rows[last], "Duration: ") {
				t.Errorf("last row = %q, want the duration", rows[last])
			}
		})
	}
}

func TestView_WhenError_ShouldShowErrorMessage(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError
	p.errMsg = "something failed"

	view := p.View(80, 24)
	if !strings.Contains(view, "Apply failed") || !strings.Contains(view, "something failed") {
		t.Errorf("view should show error message 'Apply failed: something failed', got %q", view)
	}
}

func TestView_WhenInvalidStatus_ShouldReturnEmptyString(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestConfirm_WhenCalled_ShouldStartTimer(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = StatusConfirming

	p.Confirm()
	if !p.timer.Running() {
		t.Error("timer not running after Confirm(), want running")
	}
}

func TestElapsed_WhenTimerRunning_ShouldReturnPositiveDuration(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.timer.Start()
	time.Sleep(10 * time.Millisecond)
	if p.Elapsed() == 0 {
		t.Error("Elapsed() = 0 while timer running, want > 0")
	}
}

func TestIsConfirming_GivenStatus_ShouldReturnCorrectBool(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	if p.IsConfirming() {
		t.Error("IsConfirming() = true in idle, want false")
	}
	p.status = StatusConfirming
	if !p.IsConfirming() {
		t.Error("IsConfirming() = false in confirming, want true")
	}
}

func TestStatus_WhenNew_ShouldReturnIdle(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want sdk.StatusIdle", p.Status())
	}
}

func TestRunApply_WhenServiceSucceeds_ShouldReturnSuccessMsg(t *testing.T) {
	var captured ApplyResultMsg
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.planFile = "/tmp/foo.tfplan"

	cmd := p.runApply()
	captured = collectApplyResult(t, cmd)
	if captured.Err != nil {
		t.Errorf("ApplyResultMsg.Err = %v, want nil", captured.Err)
	}
}

func TestRunApply_WhenServiceFails_ShouldReturnErrorMsg(t *testing.T) {
	svc := &sdktest.MockService{
		ApplyFn: func(_ context.Context, _ sdk.ApplyOptions) error {
			return errors.New("apply failed")
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.planFile = "/tmp/foo.tfplan"

	cmd := p.runApply()
	result := collectApplyResult(t, cmd)
	if result.Err == nil {
		t.Error("ApplyResultMsg.Err = nil, want error")
	}
}

func TestRunApply_WhenOptionsResolved_ShouldPassVarsAndVarFiles(t *testing.T) {
	var got sdk.ApplyOptions
	svc := &sdktest.MockService{
		ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
			got = opts
			return nil
		},
	}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.VarFiles = []string{"prod.tfvars"}
	h.Ctx.Vars = map[string]string{"env": "prod"}
	h.Ctx.ExtraArgs = []string{"-no-color"}
	p.Init(h.Deps)
	p.planFile = "/tmp/x.tfplan"

	cmd := p.runApply()
	collectApplyResult(t, cmd)

	if len(got.VarFiles) != 1 || got.VarFiles[0] != "prod.tfvars" {
		t.Errorf("VarFiles = %v, want [prod.tfvars]", got.VarFiles)
	}
	if got.Vars["env"] != "prod" {
		t.Errorf("Vars[env] = %q, want prod", got.Vars["env"])
	}
	if len(got.ExtraArgs) != 1 || got.ExtraArgs[0] != "-no-color" {
		t.Errorf("ExtraArgs = %v, want [-no-color]", got.ExtraArgs)
	}
	if got.PlanFile != "/tmp/x.tfplan" {
		t.Errorf("PlanFile = %q, want /tmp/x.tfplan", got.PlanFile)
	}
}

func collectApplyResult(t *testing.T, cmd tea.Cmd) ApplyResultMsg {
	t.Helper()
	done := make(chan ApplyResultMsg, 1)
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		go func() {
			msg := c()
			if r, ok := msg.(ApplyResultMsg); ok {
				select {
				case done <- r:
				default:
				}
				return
			}
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					run(sub)
				}
			}
		}()
	}
	run(cmd)
	select {
	case r := <-done:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("runApply did not produce ApplyResultMsg")
		return ApplyResultMsg{}
	}
}

func TestUpdate_WhenUnhandledKeyInIdle_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if cmd != nil {
		t.Error("after x in idle: cmd != nil, want nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("after x in idle: status = %v, want sdk.StatusIdle", p.status)
	}
}

func TestUpdate_WhenUnhandledKeyInError_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if cmd != nil {
		t.Error("after x in error: cmd != nil, want nil")
	}
}

func TestUpdate_WhenUnhandledKeyInConfirming_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if cmd != nil {
		t.Error("after x in confirming: cmd != nil, want nil")
	}
	if p.status != StatusConfirming {
		t.Errorf("after x in confirming: status changed to %v", p.status)
	}
}

func TestUpdate_WhenKeyInLoading_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("after r in running: cmd != nil, want nil")
	}
}

// Apply's result has nothing to reload, and ctrl+r never navigates (tui-ux.md,
// Standalone navigation rules).
func TestUpdate_WhenCtrlRInDone_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Errorf("after ctrl+r in success: cmd emits %T, want nil", cmd())
	}
	if p.status != sdk.StatusDone {
		t.Errorf("after ctrl+r in success: status = %v, want StatusDone", p.status)
	}
}

func TestBusy_GivenStatus_ShouldReturnTrueOnlyWhenLoading(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	if p.Busy() {
		t.Error("Busy() = true in idle, want false")
	}
	p.status = sdk.StatusLoading
	if !p.Busy() {
		t.Error("Busy() = false in loading, want true")
	}
	p.status = sdk.StatusDone
	if p.Busy() {
		t.Error("Busy() = true in done, want false")
	}
}

func TestHints_WhenIdleWithoutPlanFile_ShouldNotOfferConfirm(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	for _, h := range p.Hints() {
		if h.Key == "Enter" {
			t.Errorf("Hints() = %v, want no Enter without a staged plan file", p.Hints())
		}
	}
}

func TestHints_WhenConfirming_ShouldReturnYNAndCancel(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	hints := p.Hints()
	if len(hints) != 2 {
		t.Fatalf("Hints() in confirming: len = %d, want 2", len(hints))
	}
	if hints[0].Key != "y/n" {
		t.Errorf("Hints()[0].Key = %q, want y/n", hints[0].Key)
	}
	if hints[1] != sdk.HintCancel {
		t.Errorf("Hints()[1] = %v, want HintCancel", hints[1])
	}
}

func TestHints_WhenLoading_ShouldReturnCancel(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice in loading state")
	}
	if hints[0].Key != "Esc" {
		t.Errorf("Hints()[0].Key = %q, want Esc", hints[0].Key)
	}
}

func TestHints_WhenDone_ShouldReturnCancelOnly(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	hints := p.Hints()
	if len(hints) != 1 || hints[0] != sdk.HintCancel {
		t.Errorf("Hints() = %v, want [%v]", hints, sdk.HintCancel)
	}
}

func TestHints_WhenError_ShouldReturnRetryAndCancel(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError

	hints := p.Hints()
	hasRetry := false
	for _, h := range hints {
		if h.Key == "^r" {
			hasRetry = true
		}
	}
	if !hasRetry {
		t.Error("Hints() in error missing '^r retry'")
	}
}

func TestHints_WhenUnknownStatus_ShouldReturnQuit(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.Status(99)

	hints := p.Hints()
	if len(hints) == 0 || hints[0].Key != "q" {
		t.Errorf("Hints() unknown status = %v, want first key 'q'", hints)
	}
}

func TestHandleContextChanged_WhenChdirChanges_ShouldClearPlanFileAndReset(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	p.errMsg = "boom"
	p.planFile = "/tmp/from_old_chdir.tfplan"
	p.confirmed = true

	prev := &sdk.Context{Workspace: "default"}
	next := &sdk.Context{Service: svc}

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: next})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.planFile != "" {
		t.Errorf("planFile = %q, want empty after chdir change (the leak bug ADR-0018 fixes)", p.planFile)
	}
	if p.confirmed {
		t.Error("confirmed should be reset to false on chdir change")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want StatusIdle", p.status)
	}
}

func TestHandleContextChanged_WhenOnlyPinsChange_ShouldBeNoOp(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.confirmed = true
	p.planFile = "/tmp/foo.tfplan"

	prev := &sdk.Context{Pins: []string{"a"}}
	next := &sdk.Context{Pins: []string{"a", "b"}}

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: next, Reason: sdk.ContextPinsChanged})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.planFile != "/tmp/foo.tfplan" {
		t.Error("planFile cleared on pure target change, want preserved")
	}
	if !p.confirmed {
		t.Error("confirmed should be preserved when only targets change")
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.planFile = "/tmp/x.tfplan"

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
	if p.planFile == "" {
		t.Error("planFile cleared on nil Next, want preserved")
	}
}

func TestHandleContextChanged_WhenNextHasService_ShouldRebindService(t *testing.T) {
	oldSvc := &sdktest.MockService{}
	newSvc := &sdktest.MockService{}
	p := New(oldSvc).(*Plugin)
	p.Svc = oldSvc

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{Service: newSvc},
	})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.Svc != newSvc {
		t.Error("svc not rebound to next.Service after chdir change")
	}
}

func TestActivate_WhenAutoApprove_ShouldStartApplyImmediately(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{AutoApprove: true})
	if cmd == nil {
		t.Fatal("Activate(AutoApprove:true) cmd = nil, want non-nil")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want StatusLoading", p.status)
	}
	if !p.confirmed {
		t.Error("confirmed = false, want true after AutoApprove")
	}
}

// TUI pipeline path: the plan plugin already showed the diff and staged a plan
// file, so apply goes straight to the confirmation.
func TestActivate_WhenPlanFileStaged_ShouldEnterConfirming(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	p.SetPlanFile("/tmp/staged.tfplan")
	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Errorf("Activate(staged plan) cmd = %v, want nil", cmd)
	}
	if p.status != StatusConfirming {
		t.Errorf("status = %v, want StatusConfirming", p.status)
	}
}

// Plan owns all planning (ADR-0019): with no reviewed plan file staged there is
// nothing to confirm, so apply neither plans nor asks — `y` would otherwise run
// an unreviewed one-shot apply.
func TestActivate_WhenNoAutoApproveAndNoPlanFile_ShouldStayIdleWithoutPlanning(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	flattenCmd(p.Activate(Input{}))

	if p.IsConfirming() {
		t.Error("IsConfirming() = true, want false without a staged plan file")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want StatusIdle", p.status)
	}
	if len(svc.PlanCalls) != 0 {
		t.Errorf("Service.Plan called %d times, want 0", len(svc.PlanCalls))
	}
}

// TestApplyPlan_WhenApplyConfirmed_ShouldOverrideTheResolvedMode covers
// the CLI's --lock/--lock-timeout reaching apply through the plan handoff
// (ADR-0019: data flows Plan → Apply).
func TestApplyPlan_WhenApplyConfirmed_ShouldOverrideTheResolvedMode(t *testing.T) {
	tests := []struct {
		name        string
		ctxLock     sdk.LockMode
		ctxTimeout  sdk.LockTimeout
		lock        sdk.LockMode
		timeout     sdk.LockTimeout
		wantLock    sdk.LockMode
		wantTimeout sdk.LockTimeout
	}{
		{
			name:        "overrides replace an enabled default",
			ctxLock:     sdk.LockEnabled,
			ctxTimeout:  sdk.LockTimeout("5s"),
			lock:        sdk.LockDisabled,
			timeout:     sdk.LockTimeout("30s"),
			wantLock:    sdk.LockDisabled,
			wantTimeout: sdk.LockTimeout("30s"),
		},
		{
			name:     "lock override enables against a disabled default",
			ctxLock:  sdk.LockDisabled,
			lock:     sdk.LockEnabled,
			wantLock: sdk.LockEnabled,
		},
		{
			name:        "zero overrides keep the resolved default",
			ctxLock:     sdk.LockDisabled,
			ctxTimeout:  sdk.LockTimeout("5s"),
			wantLock:    sdk.LockDisabled,
			wantTimeout: sdk.LockTimeout("5s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got sdk.ApplyOptions
			svc := &sdktest.MockService{
				ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
					got = opts
					return nil
				},
			}
			p := New(svc).(*Plugin)
			h := sdktest.NewDeps(svc)
			h.Ctx.Lock = tt.ctxLock
			h.Ctx.LockTimeout = tt.ctxTimeout
			p.Init(h.Deps)

			p.ApplyPlan("/tmp/staged.tfplan", Input{Lock: tt.lock, LockTimeout: tt.timeout})
			collectApplyResult(t, p.Confirm())

			if got.Lock != tt.wantLock {
				t.Errorf("ApplyOptions.Lock = %v, want %v", got.Lock, tt.wantLock)
			}
			if got.LockTimeout != tt.wantTimeout {
				t.Errorf("ApplyOptions.LockTimeout = %q, want %q", got.LockTimeout, tt.wantTimeout)
			}
		})
	}
}

// TestApplyPlan_WhenPlanHandedOver_ShouldStageThePlanAndActivate covers the
// plan plugin's handoff: staging the plan file and activating apply is one step
// (ADR-0019: data flows Plan → Apply).
func TestApplyPlan_WhenPlanHandedOver_ShouldStageThePlanAndActivate(t *testing.T) {
	tests := []struct {
		name         string
		planFile     string
		input        Input
		wantStatus   sdk.Status
		wantPlanFile string
		wantApplied  bool
	}{
		{
			name:         "without auto-approve it asks for confirmation",
			planFile:     "/tmp/handed.tfplan",
			input:        Input{},
			wantStatus:   StatusConfirming,
			wantPlanFile: "/tmp/handed.tfplan",
		},
		{
			name:         "with auto-approve it applies the plan file",
			planFile:     "/tmp/handed.tfplan",
			input:        Input{AutoApprove: true},
			wantStatus:   sdk.StatusLoading,
			wantPlanFile: "/tmp/handed.tfplan",
			wantApplied:  true,
		},
		{
			name:         "without a plan file and auto-approve it stays idle",
			planFile:     "",
			input:        Input{},
			wantStatus:   sdk.StatusIdle,
			wantPlanFile: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var applyOpts sdk.ApplyOptions
			svc := &sdktest.MockService{
				ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
					applyOpts = opts
					return nil
				},
			}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			cmd := p.ApplyPlan(tt.planFile, tt.input)

			if p.Status() != tt.wantStatus {
				t.Errorf("status = %v, want %v", p.Status(), tt.wantStatus)
			}
			if p.PlanFile() != tt.wantPlanFile {
				t.Errorf("PlanFile() = %q, want %q", p.PlanFile(), tt.wantPlanFile)
			}
			if tt.wantApplied {
				collectApplyResult(t, cmd)
				if applyOpts.PlanFile != tt.wantPlanFile {
					t.Errorf("ApplyOptions.PlanFile = %q, want %q", applyOpts.PlanFile, tt.wantPlanFile)
				}
			}
		})
	}
}

// TestStderr_WhenApplyReportedATally_ShouldReportTheCounts covers the headless
// outcome line: an agent that just changed infrastructure needs to know what
// changed, and terraform's own tally is the authoritative answer
// (lmarqs/terraform-ui#54).
func TestStderr_WhenApplyReportedATally_ShouldReportTheCounts(t *testing.T) {
	tests := []struct {
		name   string
		result ApplyResultMsg
		want   string
	}{
		{
			name:   "tally from terraform is reported",
			result: ApplyResultMsg{Counts: &sdk.ApplyCounts{Added: 1}, Applied: sdk.ApplyCounts{Added: 1}},
			want:   "Apply complete. Resources: 1 added, 0 changed, 0 destroyed.\n",
		},
		{
			name:   "destroy tally reports the destroyed count",
			result: ApplyResultMsg{Counts: &sdk.ApplyCounts{Destroyed: 2}},
			want:   "Apply complete. Resources: 0 added, 0 changed, 2 destroyed.\n",
		},
		{
			name:   "no tally falls back to the bare outcome",
			result: ApplyResultMsg{},
			want:   "Apply complete.\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)

			updated, _ := p.Update(tt.result)

			if got := string(updated.(*Plugin).Stderr()); got != tt.want {
				t.Errorf("Stderr() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestRunApply_ShouldTallyTheStreamedOutput proves the tally is read at the
// writer boundary: in headless mode the streamed lines reach the message loop
// after the result message, too late to describe the run.
func TestRunApply_ShouldTallyTheStreamedOutput(t *testing.T) {
	svc := &sdktest.MockService{
		ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
			fmt.Fprint(opts.Writer, "terraform_data.a: Creation complete after 0s\n")
			fmt.Fprint(opts.Writer, "Apply complete! Resources: 1 added, 0 changed, 0 destroyed.\n")
			return nil
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	msg := collectApplyResult(t, p.runApply())
	if msg.Counts == nil {
		t.Fatal("ApplyResultMsg.Counts = nil, want terraform's tally")
	}
	if *msg.Counts != (sdk.ApplyCounts{Added: 1}) {
		t.Errorf("ApplyResultMsg.Counts = %+v, want 1 added", *msg.Counts)
	}
	if msg.Applied != (sdk.ApplyCounts{Added: 1}) {
		t.Errorf("ApplyResultMsg.Applied = %+v, want 1 added", msg.Applied)
	}
}

// TestStderr_WhenApplyFailedPartway_ShouldReportWhatGotApplied covers the
// retry-safety half of the outcome contract: terraform prints no tally when a
// run fails, so "nothing happened" and "half applied" would otherwise look the
// same to the caller (lmarqs/terraform-ui#54).
func TestStderr_WhenApplyFailedPartway_ShouldReportWhatGotApplied(t *testing.T) {
	tests := []struct {
		name    string
		applied sdk.ApplyCounts
		want    string
	}{
		{
			name:    "resources completed before the failure",
			applied: sdk.ApplyCounts{Added: 1, Destroyed: 1},
			want:    "boom\nApplied before the failure: 1 added, 0 changed, 1 destroyed.\n",
		},
		{
			name: "nothing completed leaves the error alone",
			want: "boom\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)

			p.Update(ApplyResultMsg{Err: errors.New("boom"), Applied: tt.applied})

			if got := string(p.Stderr()); got != tt.want {
				t.Errorf("Stderr() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestRunApply_WhenRerun_ShouldDropThePreviousTally keeps a retry from
// reporting the counts of the run before it.
func TestRunApply_WhenRerun_ShouldDropThePreviousTally(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)

	p.Update(ApplyResultMsg{Counts: &sdk.ApplyCounts{Added: 1}})
	p.runApply()
	p.Update(ApplyResultMsg{})

	if got := string(p.Stderr()); got != "Apply complete.\n" {
		t.Errorf("Stderr() = %q, want the bare outcome after a fresh run", got)
	}
}

func TestActivate_WhenTargetsProvided_ShouldPassThroughToApply(t *testing.T) {
	var got sdk.ApplyOptions
	svc := &sdktest.MockService{
		ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
			got = opts
			return nil
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{AutoApprove: true, Targets: []string{"aws_instance.web"}})
	collectApplyResult(t, cmd)

	if len(got.Targets) != 1 || got.Targets[0] != "aws_instance.web" {
		t.Errorf("ApplyOptions.Targets = %v, want [aws_instance.web]", got.Targets)
	}
}

// TestApply_WhenInputCarriesLock_ShouldOverrideTheResolvedMode covers the
// per-invocation lock flags on a one-shot apply (lmarqs/terraform-ui#58).
func TestApply_WhenInputCarriesLock_ShouldOverrideTheResolvedMode(t *testing.T) {
	tests := []struct {
		name        string
		ctxLock     sdk.LockMode
		ctxTimeout  sdk.LockTimeout
		input       Input
		wantLock    sdk.LockMode
		wantTimeout sdk.LockTimeout
	}{
		{
			name:     "flag disables locking against an enabled default",
			ctxLock:  sdk.LockEnabled,
			input:    Input{Lock: sdk.LockDisabled},
			wantLock: sdk.LockDisabled,
		},
		{
			name:     "no flag keeps the resolved default",
			ctxLock:  sdk.LockDisabled,
			input:    Input{},
			wantLock: sdk.LockDisabled,
		},
		{
			name:        "timeout flag overrides the resolved timeout",
			ctxTimeout:  sdk.LockTimeout("30s"),
			input:       Input{LockTimeout: sdk.LockTimeout("5s")},
			wantTimeout: sdk.LockTimeout("5s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var applyOpts sdk.ApplyOptions
			svc := &sdktest.MockService{
				ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
					applyOpts = opts
					return nil
				},
			}
			p := New(svc).(*Plugin)
			h := sdktest.NewDeps(svc)
			h.Ctx.Lock = tt.ctxLock
			h.Ctx.LockTimeout = tt.ctxTimeout
			p.Init(h.Deps)

			collectApplyResult(t, p.Activate(withAutoApprove(tt.input)))

			if applyOpts.Lock != tt.wantLock {
				t.Errorf("ApplyOptions.Lock = %v, want %v", applyOpts.Lock, tt.wantLock)
			}
			if applyOpts.LockTimeout != tt.wantTimeout {
				t.Errorf("ApplyOptions.LockTimeout = %q, want %q", applyOpts.LockTimeout, tt.wantTimeout)
			}
		})
	}
}

func withAutoApprove(in Input) Input {
	in.AutoApprove = true
	return in
}

// TestApply_WhenConfigDeclaresTargets_ShouldIgnoreThem keeps one source for a
// project's default scope: `plugin "plan" { targets }`, which the cmd boundary
// resolves into Input.Targets. Apply reading a second list could drift from the
// reviewed scope (ADR-0019, lmarqs/terraform-ui#96).
func TestApply_WhenConfigDeclaresTargets_ShouldIgnoreThem(t *testing.T) {
	tests := []struct {
		name  string
		input Input
		want  []string
	}{
		{name: "no --target applies without targets", input: Input{}, want: nil},
		{
			name:  "an explicit --target is applied as given",
			input: Input{Targets: []string{"aws_instance.web"}},
			want:  []string{"aws_instance.web"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var applyOpts sdk.ApplyOptions
			svc := &sdktest.MockService{
				ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
					applyOpts = opts
					return nil
				},
			}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			if err := p.Configure(map[string]interface{}{"targets": []interface{}{"module.networking"}}); err != nil {
				t.Fatalf("Configure() error = %v", err)
			}

			collectApplyResult(t, p.Activate(withAutoApprove(tt.input)))

			assertStrings(t, "ApplyOptions.Targets", applyOpts.Targets, tt.want)
		})
	}
}

func assertStrings(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %q, want %q", label, got, want)
		}
	}
}

func TestActivate_WhenInputJSONSet_ShouldStoreOnPlugin(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	p.Activate(Input{JSON: true})
	if !p.input.JSON {
		t.Error("input.JSON = false, want true after Activate(Input{JSON: true})")
	}
}

func TestPlugin_WhenCancelWithNilCancelFn_ShouldNotPanic(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.cancelFn = nil
	p.Cancel()
}

func TestPlugin_WhenCancelWithCancelFn_ShouldCallIt(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	called := false
	p.cancelFn = func() { called = true }
	p.Cancel()
	if !called {
		t.Error("Cancel() should call cancelFn")
	}
	if p.cancelFn != nil {
		t.Error("Cancel() should set cancelFn to nil")
	}
}

func TestPlugin_WhenAutoApply_ShouldEnterLoadingAndStartTimer(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.SetPlanFile("/tmp/x.tfplan")

	cmd := p.AutoApply()
	if cmd == nil {
		t.Fatal("AutoApply() should return non-nil cmd")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want StatusLoading", p.status)
	}
	if !p.confirmed {
		t.Error("confirmed = false, want true")
	}
	if !p.timer.Running() {
		t.Error("timer not running after AutoApply")
	}
}

func TestPlugin_WhenKeyInLoadingStatus_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd != nil {
		t.Error("key in loading: cmd != nil, want nil")
	}

	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		t.Error("esc in loading: cmd != nil, want nil")
	}
}

func TestPlugin_WhenEscInDone_ShouldEmitDeactivateMsg(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("esc in done should return cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("cmd() = %T, want DeactivateMsg", msg)
	}
}

func TestPlugin_WhenEscInError_ShouldEmitDeactivateMsg(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("esc in error should return cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("cmd() = %T, want DeactivateMsg", msg)
	}
}

func TestPlugin_WhenNoInConfirming_ShouldEmitDeactivateMsg(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = StatusConfirming

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Fatal("n in confirming: cmd = nil, want DeactivateMsg cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("cmd() = %T, want DeactivateMsg", msg)
	}
}

func TestPlugin_WhenOtherKeyInDone_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if cmd != nil {
		t.Error("unhandled key in done: cmd != nil, want nil")
	}
}

func TestExitCode_WhenStatusError_ShouldReturn1(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError

	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
}

func TestExitCode_WhenStatusDone_ShouldReturn0(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	if got := p.ExitCode(); got != 0 {
		t.Errorf("ExitCode() = %d, want 0", got)
	}
}

func TestStderr_WhenApplyFailed_ShouldEmitErrMsg(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = sdk.StatusLoading

	result, _ := p.Update(ApplyResultMsg{Err: errors.New("apply failed"), Duration: 3 * time.Second})
	updated := result.(*Plugin)

	if got := string(updated.Stderr()); got != "apply failed\n" {
		t.Errorf("Stderr() = %q, want %q", got, "apply failed\n")
	}
}

func TestStderr_WhenApplySucceeded_ShouldEmitApplyComplete(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.status = sdk.StatusLoading

	result, _ := p.Update(ApplyResultMsg{Err: nil, Duration: 5 * time.Second})
	updated := result.(*Plugin)

	if got := string(updated.Stderr()); got != "Apply complete.\n" {
		t.Errorf("Stderr() = %q, want %q", got, "Apply complete.\n")
	}
}

func TestStderr_WhenIdle_ShouldReturnNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	if got := p.Stderr(); got != nil {
		t.Errorf("Stderr() when idle = %q, want nil", got)
	}
}

func TestStack_WhenCalled_ShouldReturnInternalStack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	if p.Stack() == nil {
		t.Fatal("Stack() = nil, want non-nil")
	}
	if p.Stack() != p.stack {
		t.Error("Stack() should return the internal stack field")
	}
}

func TestHints_WhenStackHasFrame_ShouldDelegateToTopFrame(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.stack.Push(frames.NewStreamFrame("test", ch, nil))

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() with frame on stack should delegate to top frame, got empty")
	}
}

func TestHints_WhenDoneWithLastStream_ShouldIncludeLHint(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("test", ch, nil)

	hints := p.Hints()
	hasL := false
	for _, h := range hints {
		if h.Key == "l" {
			hasL = true
		}
	}
	if !hasL {
		t.Error("Hints() when Done with lastStream should include 'l' hint")
	}
}

func TestHints_WhenErrorWithLastStream_ShouldIncludeLHint(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("test", ch, nil)

	hints := p.Hints()
	hasL := false
	for _, h := range hints {
		if h.Key == "l" {
			hasL = true
		}
	}
	if !hasL {
		t.Error("Hints() when Error with lastStream should include 'l' hint")
	}
}

func TestUpdate_WhenTheLogOfAFailedApplyEndsDuringTheRetry_ShouldKeepTheRunningLogOpen(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Confirm()
	failed := p.lastStream
	p.Update(ApplyResultMsg{Err: errors.New("failed")})
	oldWriter, oldCh := frames.NewLineWriter()
	oldWriter.Close()
	p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if p.lastStream == failed {
		t.Fatal("setup: the retry did not open its own log")
	}

	p.Update(frames.WaitForLine(oldCh)())
	p.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if p.stack.Peek() != p.lastStream {
		t.Error("the end of the first run's log closed the log of the retry")
	}
}

func TestUpdate_WhenLogLinesArriveAfterTheResult_ShouldKeepThemInTheLog(t *testing.T) {
	svc := &sdktest.MockService{ApplyFn: func(_ context.Context, opts sdk.ApplyOptions) error {
		fmt.Fprintln(opts.Writer, "aws_instance.web: Creating...")
		return nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	batch := p.runApply()().(tea.BatchMsg)
	p.Update(batch[0]())

	for read := batch[1]; read != nil; {
		_, read = p.Update(read())
	}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if view := p.View(80, 24); !strings.Contains(view, "aws_instance.web: Creating...") {
		t.Errorf("want the late line in the log:\n%s", view)
	}
	if p.Update(tea.KeyMsg{Type: tea.KeyEsc}); !p.Stack().IsEmpty() {
		t.Error("Esc should close the finished log")
	}
}

func TestUpdate_WhenALogLineArrivesBeforeAnyApply_ShouldIgnoreIt(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	if _, cmd := p.Update(frames.StreamLineMsg{Line: "Refreshing..."}); cmd != nil || !p.Stack().IsEmpty() {
		t.Errorf("another plugin's log line changed Apply")
	}
}

func TestUpdate_WhenKeyMsgAndStackHasFrame_ShouldRouteToStack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.stack.Push(frames.NewStreamFrame("test", ch, nil))

	next, _ := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next != p {
		t.Fatal("Update(KeyMsg) with stack frame should route to stack and return same plugin")
	}
}

func TestHandleKey_WhenDoneAndLKey_ShouldPushLastStreamOnStack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	lw, ch := frames.NewLineWriter()
	lw.Close()
	sf := frames.NewStreamFrame("test", ch, nil)
	p.lastStream = sf
	depthBefore := p.stack.Depth()

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore+1 {
		t.Errorf("stack depth = %d, want %d after l key in Done", p.stack.Depth(), depthBefore+1)
	}
}

func TestHandleKey_WhenErrorAndLKey_ShouldPushLastStreamOnStack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError
	lw, ch := frames.NewLineWriter()
	lw.Close()
	sf := frames.NewStreamFrame("test", ch, nil)
	p.lastStream = sf
	depthBefore := p.stack.Depth()

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore+1 {
		t.Errorf("stack depth = %d, want %d after l key in Error", p.stack.Depth(), depthBefore+1)
	}
}

func TestHandleKey_WhenDoneAndLKey_NoLastStream_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	depthBefore := p.stack.Depth()

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore {
		t.Errorf("stack depth changed without lastStream; got %d, want %d", p.stack.Depth(), depthBefore)
	}
}

func TestHandleKey_WhenErrorAndLKey_NoLastStream_ShouldDoNothing(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError
	depthBefore := p.stack.Depth()

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore {
		t.Errorf("stack depth changed without lastStream; got %d, want %d", p.stack.Depth(), depthBefore)
	}
}

func TestView_WhenStackHasFrame_ShouldDelegateToTopFrame(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.stack.Push(frames.NewStreamFrame("test", ch, nil))
	_ = p.View(80, 24)
}

// failPlanFileApply runs a reviewed plan-file apply that terraform rejects and
// feeds the result back, leaving the plugin in StatusError.
func failPlanFileApply(t *testing.T, svc *sdktest.MockService) *Plugin {
	t.Helper()
	svc.ApplyFn = func(_ context.Context, _ sdk.ApplyOptions) error { return errors.New("apply failed") }
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.SetPlanFile("/tmp/reviewed.tfplan")
	p.RequestApply()
	drainBatchUntilApplyResult(t, p.Confirm())
	p.Update(ApplyResultMsg{Err: errors.New("apply failed")})
	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want StatusError", p.status)
	}
	return p
}

// A retry after a failed plan-file apply would run a one-shot apply of
// everything nobody reviewed; the user re-plans instead.
func TestUpdate_WhenCtrlRAfterFailedPlanFileApply_ShouldNotRetry(t *testing.T) {
	svc := &sdktest.MockService{}
	p := failPlanFileApply(t, svc)

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

	if cmd != nil {
		t.Errorf("ctrl+r after failed plan-file apply: cmd = %v, want nil", cmd)
	}
	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
	if len(svc.ApplyCalls) != 1 {
		t.Errorf("Service.Apply called %d times, want 1", len(svc.ApplyCalls))
	}
}

func TestHints_WhenPlanFileApplyFailed_ShouldNotOfferRetry(t *testing.T) {
	p := failPlanFileApply(t, &sdktest.MockService{})

	for _, h := range p.Hints() {
		if h.Key == "^r" {
			t.Errorf("Hints() = %v, want no ^r after a failed plan-file apply", p.Hints())
		}
	}
}

func TestUpdate_WhenCtrlRAfterFailedOneShotApply_ShouldRetry(t *testing.T) {
	svc := &sdktest.MockService{ApplyFn: func(_ context.Context, _ sdk.ApplyOptions) error { return errors.New("apply failed") }}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	drainBatchUntilApplyResult(t, p.Activate(Input{AutoApprove: true}))
	p.Update(ApplyResultMsg{Err: errors.New("apply failed")})

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

	if cmd == nil {
		t.Fatal("ctrl+r after failed one-shot apply: cmd = nil, want retry")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want StatusLoading", p.status)
	}
}

// The confirmation is for the plan just reviewed; a previous apply's log is
// not part of it.
func TestRequestApply_WhenAPreviousApplyStreamed_ShouldNotOfferItsLog(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.SetPlanFile("/tmp/first.tfplan")
	p.RequestApply()
	drainBatchUntilApplyResult(t, p.Confirm())
	p.Update(ApplyResultMsg{})

	p.SetPlanFile("/tmp/second.tfplan")
	p.RequestApply()
	depthBefore := p.stack.Depth()
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore {
		t.Errorf("stack depth = %d after l on confirmation, want %d (no previous log)", p.stack.Depth(), depthBefore)
	}
	for _, h := range p.Hints() {
		if h.Key == "l" {
			t.Errorf("Hints() = %v, want no l on confirmation", p.Hints())
		}
	}
}

func TestApplyPlan_GivenThePreviousLogOpen_ShouldShowTheConfirmationAndTakeItsKeys(t *testing.T) {
	for _, result := range []ApplyResultMsg{{}, {Err: errors.New("apply failed")}} {
		t.Run(fmt.Sprintf("err=%v", result.Err), func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.ApplyPlan("/tmp/first.tfplan", Input{})
			drainBatchUntilApplyResult(t, p.Confirm())
			p.Update(result)
			p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
			if p.stack.IsEmpty() {
				t.Fatal("setup: l did not open the log")
			}

			p.ApplyPlan("/tmp/second.tfplan", Input{})

			if view := p.View(80, 24); !strings.Contains(view, "Are you sure you want to apply these changes?") {
				t.Errorf("view should show the confirmation, got:\n%s", view)
			}
			p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
			if !p.Busy() {
				t.Error("y on the confirmation should start the apply")
			}
		})
	}
}

// Plan can delete the plan file once the confirmation closes, so nothing of the
// request may stay. A result that ended a run stays on screen.
func TestCancel_GivenEachStatus_ShouldDropOnlyAnUnansweredRequest(t *testing.T) {
	input := Input{Plan: planDeleting(1, "r"), Risk: "Overall risk: HIGH", Targeted: true}
	tests := []struct {
		name     string
		arrange  func(t *testing.T, p *Plugin)
		want     sdk.Status
		planFile string
	}{
		{"confirming", func(*testing.T, *Plugin) {}, sdk.StatusIdle, ""},
		{"running", func(_ *testing.T, p *Plugin) { p.Confirm() }, sdk.StatusLoading, "/tmp/reviewed.tfplan"},
		{"done", func(t *testing.T, p *Plugin) {
			drainBatchUntilApplyResult(t, p.Confirm())
			p.Update(ApplyResultMsg{})
		}, sdk.StatusDone, ""},
		{"failed", func(t *testing.T, p *Plugin) {
			drainBatchUntilApplyResult(t, p.Confirm())
			p.Update(ApplyResultMsg{Err: errors.New("apply failed")})
		}, sdk.StatusError, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.ApplyPlan("/tmp/reviewed.tfplan", input)
			tt.arrange(t, p)
			log, view := p.lastStream, p.View(80, 24)

			p.Cancel()

			if p.Status() != tt.want || p.PlanFile() != tt.planFile {
				t.Errorf("Status() = %v, PlanFile() = %q; want %v, %q", p.Status(), p.PlanFile(), tt.want, tt.planFile)
			}
			if tt.want == sdk.StatusIdle {
				if p.input.Plan != nil || p.input.Risk != "" || p.input.Targeted {
					t.Errorf("input = %+v, want none", p.input)
				}
				return
			}
			if p.lastStream != log || p.View(80, 24) != view {
				t.Errorf("Cancel changed the view from\n%s\nto\n%s", view, p.View(80, 24))
			}
		})
	}
}
