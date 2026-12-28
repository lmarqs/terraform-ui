package sdk

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// runResult drains the batch returned by Start (or Retry) and returns the
// single actionResultMsg it carries, mirroring how the framework would deliver
// the async result back into Update.
func runResult(t *testing.T, cmd tea.Cmd) actionResultMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("Start() returned nil cmd")
	}
	msg := cmd()
	if r, ok := msg.(actionResultMsg); ok {
		return r // an earlier Start's tick Cmd was never run, so Start reuses it and returns only the work
	}
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Start() cmd produced %T, want tea.BatchMsg", msg)
	}
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if r, ok := sub().(actionResultMsg); ok {
			return r
		}
	}
	t.Fatal("batch did not contain an actionResultMsg")
	return actionResultMsg{}
}

// landTick runs cmd, descending into batches, until a tick comes back: a Timer
// ignores a TimerTickMsg while its own tick Cmd is outstanding. It waits the
// tick's real second.
func landTick(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	var land func(tea.Cmd) bool
	land = func(c tea.Cmd) bool {
		if c == nil {
			return false
		}
		switch msg := c().(type) {
		case ui.TimerTickMsg:
			return true
		case tea.BatchMsg:
			landed := false
			for _, child := range msg {
				landed = land(child) || landed
			}
			return landed
		}
		return false
	}
	if !land(cmd) {
		t.Fatal("cmd produced no ui.TimerTickMsg")
	}
}

func taintLikeSpec(run func(ctx context.Context) ([]string, error)) ActionSpec {
	return ActionSpec{
		Name:       "taint",
		Run:        run,
		OnSuccess:  []tea.Msg{PlanInvalidatedEvent{}},
		Idle:       "Waiting for confirmation...",
		Running:    func() string { return "Tainting 1 resource" },
		Done:       func(done []string) string { return "✓ Tainted " + strings.Join(done, ", ") },
		ErrorLabel: "Taint failed",
		OfferPlan:  true,
	}
}

func newRunner(spec ActionSpec) *ActionRunner {
	a := &ActionRunner{}
	a.InitRunner(nil) // nil → discard logger, must not panic
	a.Arm(spec)
	return a
}

// Import and Force Unlock run on values the user typed, which their errors quote.
func TestActionRunner_WhenTheActionFails_ShouldLogItWithoutTheErrorText(t *testing.T) {
	var log strings.Builder
	a := &ActionRunner{}
	a.InitRunner(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	spec := taintLikeSpec(func(context.Context) ([]string, error) { return nil, errors.New("no such id: s3cr3t") })
	a.Arm(spec)

	runResult(t, a.Start())

	if !strings.Contains(log.String(), spec.Name+".error") || strings.Contains(log.String(), "s3cr3t") {
		t.Errorf("log = %q, want the failure without its text", log.String())
	}
}

func TestActionRunner_WhenArmed_ShouldBeIdle(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
	if a.Status() != StatusIdle {
		t.Errorf("Status() = %v, want StatusIdle", a.Status())
	}
	if a.Busy() {
		t.Error("Busy() = true when idle, want false")
	}
	if a.Ready() {
		t.Error("Ready() = true when idle, want false")
	}
}

func TestActionRunner_WhenStarted_ShouldRunAndComplete(t *testing.T) {
	var gotCtx context.Context
	a := newRunner(taintLikeSpec(func(ctx context.Context) ([]string, error) {
		gotCtx = ctx
		return []string{"aws_instance.web"}, nil
	}))

	cmd := a.Start()
	if a.Status() != StatusLoading {
		t.Fatalf("Status() = %v after Start, want StatusLoading", a.Status())
	}
	if !a.Busy() {
		t.Error("Busy() = false while loading, want true")
	}

	result := runResult(t, cmd)
	if gotCtx == nil {
		t.Error("spec.Run must receive a non-nil context (cancellable, not Background)")
	}
	if gotCtx.Done() == nil {
		t.Error("spec.Run context must be cancellable (Done() channel non-nil)")
	}

	handled, eventCmd := a.Update(result)
	if !handled {
		t.Error("Update(actionResultMsg) should report handled")
	}
	if a.Status() != StatusDone {
		t.Errorf("Status() = %v after success, want StatusDone", a.Status())
	}
	if !a.Ready() {
		t.Error("Ready() = false after Done, want true")
	}
	if eventCmd == nil {
		t.Fatal("success should emit OnSuccess events")
	}
	if _, ok := eventCmd().(PlanInvalidatedEvent); !ok {
		t.Errorf("OnSuccess event = %T, want PlanInvalidatedEvent", eventCmd())
	}
}

func TestActionRunner_WhenRunFails_ShouldEnterErrorWithMessage(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) {
		return nil, errors.New("boom")
	}))

	result := runResult(t, a.Start())
	_, eventCmd := a.Update(result)

	if a.Status() != StatusError {
		t.Errorf("Status() = %v, want StatusError", a.Status())
	}
	if a.ErrMessage() != "boom" {
		t.Errorf("ErrMessage() = %q, want %q", a.ErrMessage(), "boom")
	}
	if eventCmd != nil {
		t.Error("failure must not emit success events")
	}
}

func TestActionRunner_WhenMultipleOnSuccess_ShouldBatchAll(t *testing.T) {
	spec := taintLikeSpec(func(context.Context) ([]string, error) { return []string{"a"}, nil })
	spec.OnSuccess = []tea.Msg{StateRefreshedEvent{}, PlanInvalidatedEvent{}}
	a := newRunner(spec)

	result := runResult(t, a.Start())
	_, eventCmd := a.Update(result)
	if eventCmd == nil {
		t.Fatal("expected batched success events")
	}
	batch, ok := eventCmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("multiple OnSuccess should batch, got %T", eventCmd())
	}
	if len(batch) != 2 {
		t.Errorf("batch len = %d, want 2", len(batch))
	}
}

func TestActionRunner_WhenNoOnSuccess_ShouldReturnNilOnDone(t *testing.T) {
	spec := taintLikeSpec(func(context.Context) ([]string, error) { return []string{"a"}, nil })
	spec.OnSuccess = nil
	a := newRunner(spec)

	result := runResult(t, a.Start())
	if _, eventCmd := a.Update(result); eventCmd != nil {
		t.Error("no OnSuccess should yield nil cmd on Done")
	}
}

func TestActionRunner_WhenTimerTicks_ShouldHandleAndContinue(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
	landTick(t, a.Start()) // starts the timer; its tick lands before the message does

	handled, cmd := a.Update(ui.TimerTickMsg{})
	if !handled {
		t.Error("TimerTickMsg should be handled by the runner")
	}
	if cmd == nil {
		t.Error("TimerTickMsg while running should return the next tick cmd")
	}
}

func TestActionRunner_WhenUnknownMsg_ShouldNotHandle(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
	if handled, cmd := a.Update(struct{}{}); handled || cmd != nil {
		t.Errorf("unknown msg: handled=%v cmd=%v, want false/nil", handled, cmd)
	}
}

func TestActionRunner_Cancel_ShouldCancelContext(t *testing.T) {
	var capturedCtx context.Context
	a := newRunner(taintLikeSpec(func(ctx context.Context) ([]string, error) {
		capturedCtx = ctx
		return nil, nil
	}))

	// Draining the batch runs the work func, which captures the context.
	// Start stores the cancel func; it is not cleared until Cancel runs.
	runResult(t, a.Start())
	if capturedCtx == nil {
		t.Fatal("spec.Run did not receive a context")
	}

	a.Cancel()
	select {
	case <-capturedCtx.Done():
		// cancelled as expected
	default:
		t.Error("Cancel() did not cancel the in-flight context")
	}

	// Cancel again with no in-flight op must be a no-op (not panic).
	a.Cancel()
}

func TestActionRunner_StandardKeys(t *testing.T) {
	keyP := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	keyEsc := tea.KeyMsg{Type: tea.KeyEsc}
	keyCtrlR := tea.KeyMsg{Type: tea.KeyCtrlR}

	t.Run("Done+OfferPlan+p navigates to plan", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Update(runResult(t, a.Start()))
		cmd := a.StandardKeys(keyP)
		if cmd == nil {
			t.Fatal("p in Done should return a cmd")
		}
		nav, ok := cmd().(NavigateMsg)
		if !ok || nav.PluginID != "plan" {
			t.Errorf("got %#v, want NavigateMsg{plan}", cmd())
		}
	})

	t.Run("Done without OfferPlan ignores p", func(t *testing.T) {
		spec := taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil })
		spec.OfferPlan = false
		a := newRunner(spec)
		a.Update(runResult(t, a.Start()))
		if cmd := a.StandardKeys(keyP); cmd != nil {
			t.Error("p without OfferPlan should be ignored")
		}
	})

	t.Run("Done+esc deactivates", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Update(runResult(t, a.Start()))
		cmd := a.StandardKeys(keyEsc)
		if cmd == nil {
			t.Fatal("esc should return a cmd")
		}
		if _, ok := cmd().(DeactivateMsg); !ok {
			t.Errorf("got %T, want DeactivateMsg", cmd())
		}
	})

	t.Run("Error+ctrl+r retries (re-runs spec, back to loading)", func(t *testing.T) {
		calls := 0
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) {
			calls++
			return nil, errors.New("fail")
		}))
		a.Update(runResult(t, a.Start()))
		if a.Status() != StatusError {
			t.Fatalf("precondition: want StatusError, got %v", a.Status())
		}
		cmd := a.StandardKeys(keyCtrlR)
		if cmd == nil {
			t.Fatal("ctrl+r in Error should return retry cmd")
		}
		if a.Status() != StatusLoading {
			t.Errorf("after retry Status() = %v, want StatusLoading", a.Status())
		}
		runResult(t, cmd) // drains the retry's work; must re-invoke spec.Run
		if calls != 2 {
			t.Errorf("spec.Run called %d times, want 2 (initial + retry)", calls)
		}
	})

	t.Run("Error+esc deactivates", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, errors.New("x") }))
		a.Update(runResult(t, a.Start()))
		if cmd := a.StandardKeys(keyEsc); cmd == nil {
			t.Error("esc in Error should deactivate")
		}
	})

	t.Run("Idle+esc deactivates", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		cmd := a.StandardKeys(keyEsc)
		if cmd == nil {
			t.Fatal("esc in Idle should deactivate")
		}
		if _, ok := cmd().(DeactivateMsg); !ok {
			t.Errorf("got %T, want DeactivateMsg", cmd())
		}
	})

	t.Run("Loading ignores keys", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Start()
		if cmd := a.StandardKeys(keyP); cmd != nil {
			t.Error("keys during Loading should be ignored")
		}
	})

	t.Run("unrecognized key returns nil", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Update(runResult(t, a.Start()))
		if cmd := a.StandardKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}}); cmd != nil {
			t.Error("unrecognized key should return nil")
		}
	})
}

func TestActionRunner_View(t *testing.T) {
	makeRunner := func() *ActionRunner {
		return newRunner(taintLikeSpec(func(context.Context) ([]string, error) {
			return []string{"aws_instance.web"}, nil
		}))
	}

	t.Run("Idle shows the idle text", func(t *testing.T) {
		a := makeRunner()
		if !strings.Contains(a.View(), "Waiting for confirmation") {
			t.Errorf("Idle view = %q, want idle text", a.View())
		}
	})

	t.Run("Loading shows running phrase", func(t *testing.T) {
		a := makeRunner()
		a.Start()
		if !strings.Contains(a.View(), "Tainting") {
			t.Errorf("Loading view = %q, want running phrase", a.View())
		}
	})

	t.Run("Done shows done label and duration", func(t *testing.T) {
		a := makeRunner()
		a.Update(runResult(t, a.Start()))
		view := a.View()
		if !strings.Contains(view, "✓ Tainted") {
			t.Errorf("Done view = %q, want done label", view)
		}
		if !strings.Contains(view, "Duration:") {
			t.Errorf("Done view = %q, want duration line", view)
		}
	})

	t.Run("Error shows error label and message", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) {
			return nil, errors.New("permission denied")
		}))
		a.Update(runResult(t, a.Start()))
		view := a.View()
		if !strings.Contains(view, "Taint failed") || !strings.Contains(view, "permission denied") {
			t.Errorf("Error view = %q, want label + message", view)
		}
	})
}

func TestActionRunner_Hints(t *testing.T) {
	t.Run("Done with OfferPlan offers plan and cancel", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Update(runResult(t, a.Start()))
		hints := a.Hints()
		if len(hints) != 2 || hints[0].Key != "p" || hints[1].Description != "cancel" {
			t.Errorf("Done hints = %+v, want [{p plan} {Esc cancel}]", hints)
		}
	})

	t.Run("Done without OfferPlan shows back", func(t *testing.T) {
		spec := taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil })
		spec.OfferPlan = false
		a := newRunner(spec)
		a.Update(runResult(t, a.Start()))
		hints := a.Hints()
		if len(hints) != 1 || hints[0].Description != "back" {
			t.Errorf("Done hints (no plan) = %+v, want [{Esc back}]", hints)
		}
	})

	t.Run("Error shows retry", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, errors.New("x") }))
		a.Update(runResult(t, a.Start()))
		found := false
		for _, h := range a.Hints() {
			if h.Description == "retry" {
				found = true
			}
		}
		if !found {
			t.Error("Error hints should contain retry")
		}
	})

	t.Run("Loading offers only quit", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		a.Start()
		if hints := a.Hints(); !slices.Equal(hints, []KeyHint{HintQuit}) {
			t.Errorf("Loading hints = %+v, want [{q quit}]", hints)
		}
	})

	t.Run("default shows back", func(t *testing.T) {
		a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
		hints := a.Hints() // idle
		if len(hints) == 0 || hints[len(hints)-1].Description != "back" {
			t.Errorf("idle hints = %+v, want back", hints)
		}
	})
}

func TestActionRunner_Reset_ShouldReturnToIdle(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) {
		return nil, errors.New("x")
	}))
	a.Update(runResult(t, a.Start()))
	if a.Status() != StatusError || a.ErrMessage() == "" {
		t.Fatal("precondition: expected error state with message")
	}

	a.Reset()
	if a.Status() != StatusIdle {
		t.Errorf("Status() = %v after Reset, want StatusIdle", a.Status())
	}
	if a.ErrMessage() != "" {
		t.Error("Reset should clear the error message")
	}
}

func TestActionRunner_InitRunner_AcceptsExplicitLogger(t *testing.T) {
	a := &ActionRunner{}
	a.InitRunner(slog.New(slog.NewTextHandler(io.Discard, nil)))
	a.Arm(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
	// A real (non-nil) logger must drive the run without panicking.
	a.Update(runResult(t, a.Start()))
	if !a.Ready() {
		t.Error("run with explicit logger should reach Done")
	}
}

func TestActionRunner_Elapsed_ShouldBeFormatted(t *testing.T) {
	a := newRunner(taintLikeSpec(func(context.Context) ([]string, error) { return nil, nil }))
	a.Start()
	if a.Elapsed() == "" {
		t.Error("Elapsed() should be non-empty while/after running")
	}
}

func TestActionRunner_Start_AfterAPartialFailure_ShouldKeepItsCountUntilArmed(t *testing.T) {
	spec := taintLikeSpec(func(context.Context) ([]string, error) {
		return []string{"a"}, errors.New("b: lock held")
	})
	spec.Operands, spec.Changed = 2, "untainted"
	a := newRunner(spec)
	a.Update(runResult(t, a.Start()))

	a.Start()

	view := a.View()
	count, running := strings.Index(view, "1 of 2 untainted\n"), strings.Index(view, "Tainting")
	if count < 0 || running < count {
		t.Errorf("retry view = %q, want the count above the running phrase", view)
	}

	a.Arm(spec)
	a.Start()
	if view := a.View(); strings.Contains(view, "1 of 2") {
		t.Errorf("view of a new run = %q, want no count of the earlier one", view)
	}
}

// succeed / fail are canned Run funcs for the lifecycle tables below.
func succeed(addrs ...string) func(context.Context) ([]string, error) {
	return func(context.Context) ([]string, error) { return addrs, nil }
}

func fail(msg string) func(context.Context) ([]string, error) {
	return func(context.Context) ([]string, error) { return nil, errors.New(msg) }
}

// zeroSpecDoneRunner arms a runner with a zero rendering spec (forceunlock shape:
// no Done/Running/Idle labels) and drives it to completion.
func zeroSpecDoneRunner(t *testing.T) *ActionRunner {
	t.Helper()
	a := &ActionRunner{}
	a.InitRunner(nil)
	a.Arm(ActionSpec{Name: "forceunlock", Run: succeed("lock-id")})
	a.Update(runResult(t, a.Start()))
	return a
}

func TestActionRunner_Status_ShouldReflectLifecycle(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) *ActionRunner
		want  Status
	}{
		{
			name: "ShouldBeIdleWhenArmed",
			setup: func(*testing.T) *ActionRunner {
				return newRunner(taintLikeSpec(succeed()))
			},
			want: StatusIdle,
		},
		{
			name: "ShouldBeLoadingAfterStart",
			setup: func(*testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(succeed()))
				a.Start()
				return a
			},
			want: StatusLoading,
		},
		{
			name: "ShouldBeDoneAfterSuccessfulRun",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(succeed("local_file.a")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: StatusDone,
		},
		{
			name: "ShouldBeErrorAfterFailedRun",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(fail("boom")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: StatusError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := tt.setup(t)
			if got := a.Status(); got != tt.want {
				t.Errorf("Status() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestActionRunner_Stderr_ShouldReportOutcome(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) *ActionRunner
		want    string
		wantNil bool
	}{
		{
			name: "ShouldEmitDoneMessageWithNewlineWhenDone",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(succeed("local_file.a")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: "✓ Tainted local_file.a\n",
		},
		{
			name:    "ShouldBeNilWhenDoneWithZeroSpec",
			setup:   zeroSpecDoneRunner,
			wantNil: true,
		},
		{
			name: "ShouldEmitErrorMessageWithNewlineWhenError",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(fail("boom")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: "boom\n",
		},
		{
			name: "ShouldBeNilWhenIdle",
			setup: func(*testing.T) *ActionRunner {
				return newRunner(taintLikeSpec(succeed()))
			},
			wantNil: true,
		},
		{
			name: "ShouldBeNilWhenLoading",
			setup: func(*testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(succeed()))
				a.Start()
				return a
			},
			wantNil: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.setup(t).Stderr()
			if tt.wantNil {
				if got != nil {
					t.Errorf("Stderr() = %q, want nil", got)
				}
				return
			}
			if string(got) != tt.want {
				t.Errorf("Stderr() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestActionRunner_ExitCode_ShouldReflectFailure(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) *ActionRunner
		want  int
	}{
		{
			name: "ShouldBeOneWhenError",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(fail("boom")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: 1,
		},
		{
			name: "ShouldBeZeroWhenDone",
			setup: func(t *testing.T) *ActionRunner {
				a := newRunner(taintLikeSpec(succeed("local_file.a")))
				a.Update(runResult(t, a.Start()))
				return a
			},
			want: 0,
		},
		{
			name: "ShouldBeZeroWhenIdle",
			setup: func(*testing.T) *ActionRunner {
				return newRunner(taintLikeSpec(succeed()))
			},
			want: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.setup(t).ExitCode(); got != tt.want {
				t.Errorf("ExitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestActionRunner_GivenARunInProgress_WhenAnotherRunnerEnds_ShouldStayBusy(t *testing.T) {
	spec := ActionSpec{Run: func(context.Context) ([]string, error) { return nil, nil }}
	var other, runner ActionRunner
	other.InitRunner(nil)
	other.Arm(spec)
	runner.InitRunner(nil)
	runner.Arm(spec)
	runner.Start()

	handled, cmd := runner.Update(runResult(t, other.Start()))

	if !handled || cmd != nil || !runner.Busy() {
		t.Errorf("handled = %t, command = %t, Busy() = %t; want the result ignored", handled, cmd != nil, runner.Busy())
	}
}

func TestActionRunner_WhenRunFailsAfterSomeAddresses_ShouldCountThemAndEmitSuccessEvents(t *testing.T) {
	refusal := errors.New("web[1]: refused")
	spec := taintLikeSpec(func(context.Context) ([]string, error) { return []string{"web[0]"}, refusal })
	spec.Operands, spec.Changed = 2, "tainted"
	a := newRunner(spec)
	a.Start()

	_, cmd := a.Update(actionResultMsg{done: []string{"web[0]"}, err: refusal, run: a.run})

	if cmd == nil {
		t.Fatal("a partial failure emitted no event")
	}
	if _, ok := cmd().(PlanInvalidatedEvent); !ok {
		t.Error("a partial failure should emit the spec's success events")
	}
	if a.Status() != StatusError || a.ExitCode() != 1 {
		t.Errorf("status = %v, exit code = %d, want an error", a.Status(), a.ExitCode())
	}
	if view := a.View(); !strings.HasPrefix(view, "1 of 2 tainted\n") || !strings.Contains(view, "Taint failed: web[1]: refused") {
		t.Errorf("View() = %q, want the count above the unchanged error", view)
	}
	if got, want := string(a.Stderr()), "1 of 2 tainted\nweb[1]: refused\n"; got != want {
		t.Errorf("Stderr() = %q, want %q", got, want)
	}

	a.Start()
	_, cmd = a.Update(actionResultMsg{err: refusal, run: a.run})

	if cmd != nil {
		t.Error("a retry that changed nothing emitted an event")
	}
	if got, want := string(a.Stderr()), "web[1]: refused\n"; got != want {
		t.Errorf("Stderr() after the retry = %q, want %q", got, want)
	}
}
