package main

import (
	"bytes"
	"io"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	forcedExitNote = "terraform was stopped without finishing\n"
	waitingNotice  = "Waiting for terraform to stop… (Ctrl+C again to force)\n"
	interruptWait  = 2 * time.Second
)

// TestMain leaves the signals with the runtime, so Ctrl+C ends the test
// binary. A test that sends itself a signal calls catchSignals. It also gives the
// package its own temp folder, for the plans that tests start and never shut down.
func TestMain(m *testing.M) {
	unsetDeveloperLogVariables()
	notifySignals = func(chan<- os.Signal, ...os.Signal) {}
	temp, err := os.MkdirTemp("", "tfui-test-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("TMPDIR", temp)
	code := m.Run()
	_ = os.RemoveAll(temp)
	os.Exit(code)
}

func unsetDeveloperLogVariables() {
	for _, name := range []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER", "TF_LOG_PATH"} {
		_ = os.Unsetenv(name)
	}
}

// catchSignals makes the guards t starts receive real signals until t ends. It
// also holds SIGINT itself, so one that no guard takes cannot kill the binary.
func catchSignals(t *testing.T) {
	t.Helper()
	previous := notifySignals
	var mu sync.Mutex
	registered := []chan<- os.Signal{make(chan os.Signal, 1)}
	signal.Notify(registered[0], syscall.SIGINT)
	notifySignals = func(c chan<- os.Signal, sig ...os.Signal) {
		mu.Lock()
		defer mu.Unlock()
		registered = append(registered, c)
		signal.Notify(c, sig...)
	}
	t.Cleanup(func() {
		notifySignals = previous
		mu.Lock()
		defer mu.Unlock()
		for _, c := range registered {
			signal.Stop(c)
		}
	})
}

type interruptHarness struct {
	mu     sync.Mutex
	events []string
	stderr bytes.Buffer

	running       bool
	othersRunning bool
	terminalHeld  atomic.Bool
	heldChecks    chan struct{}
	heldGate      chan struct{}

	shutdownBlock   chan struct{}
	shutdownStarted chan struct{}
	waitBlock       chan struct{}
	releaseOnce     sync.Once
	waitStarted     chan struct{}
	waitOnce        sync.Once
	endRunCalls     chan struct{}
	exitCalls       chan int
	signals         chan os.Signal
	guard           *interruptGuard
}

func (h *interruptHarness) record(event string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, event)
}

func (h *interruptHarness) snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.events...)
}

func (h *interruptHarness) Interrupt() { h.record("interrupt") }

func (h *interruptHarness) InterruptKillable() { h.record("interruptKillable") }

func (h *interruptHarness) KillKillable() bool {
	h.record("killKillable")
	return h.othersRunning
}

func (h *interruptHarness) Running() bool { return h.running }

func (h *interruptHarness) Wait() {
	h.record("wait")
	h.waitOnce.Do(func() { close(h.waitStarted) })
	if h.waitBlock != nil {
		<-h.waitBlock
	}
}

func (h *interruptHarness) releaseWait() {
	h.releaseOnce.Do(func() { close(h.waitBlock) })
}

func (h *interruptHarness) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, "stderr:"+string(p))
	return h.stderr.Write(p)
}

func (h *interruptHarness) stderrText() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stderr.String()
}

func (h *interruptHarness) endRun() {
	h.record("endRun")
	h.endRunCalls <- struct{}{}
}

// held reports terminalHeld and, while it is set, tells the test that a
// signal was checked against it. With heldGate set, it tells the test and
// holds the signal until the gate closes, then reports the terminal free.
func (h *interruptHarness) held() bool {
	if h.heldGate != nil {
		h.heldChecks <- struct{}{}
		<-h.heldGate
		return false
	}
	if !h.terminalHeld.Load() {
		return false
	}
	h.heldChecks <- struct{}{}
	return true
}

func (h *interruptHarness) shutdown() {
	h.record("shutdown")
	if h.shutdownBlock != nil {
		close(h.shutdownStarted)
		<-h.shutdownBlock
	}
}

func (h *interruptHarness) exit(code int) {
	h.record("exit:" + strconv.Itoa(code))
	h.exitCalls <- code
}

func newInterruptHarness(t *testing.T, ownProcessGroup, running, blockWait bool) *interruptHarness {
	t.Helper()
	h := &interruptHarness{
		running:     running,
		waitStarted: make(chan struct{}),
		endRunCalls: make(chan struct{}, 4),
		exitCalls:   make(chan int, 4),
		heldChecks:  make(chan struct{}, 4),
		signals:     make(chan os.Signal, 4),
	}
	if blockWait {
		h.waitBlock = make(chan struct{})
		t.Cleanup(h.releaseWait)
	}
	h.guard = newInterruptGuard(h, h.signals, ownProcessGroup, h.held, h, h.shutdown, h.exit)
	h.guard.Watch(h.endRun)
	return h
}

func awaitInterrupt[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(interruptWait):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

func (h *interruptHarness) firstSignal(t *testing.T, sig os.Signal) {
	t.Helper()
	h.signals <- sig
	awaitInterrupt(t, h.endRunCalls, "endRun after first signal")
}

func TestInterruptGuard_FirstSignal_ShouldInterruptWhatTheTerminalDidNotAndEndRun(t *testing.T) {
	tests := []struct {
		name            string
		sig             os.Signal
		ownProcessGroup bool
		want            []string
	}{
		{"SIGINT with own process group", syscall.SIGINT, true, []string{"interrupt", "endRun"}},
		{"SIGINT without own process group", syscall.SIGINT, false, []string{"interruptKillable", "endRun"}},
		{"SIGTERM with own process group", syscall.SIGTERM, true, []string{"interrupt", "endRun"}},
		{"SIGTERM without own process group", syscall.SIGTERM, false, []string{"interruptKillable", "endRun"}},
		{"SIGHUP with own process group", syscall.SIGHUP, true, []string{"interrupt", "endRun"}},
		{"SIGHUP without own process group", syscall.SIGHUP, false, []string{"interrupt", "endRun"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, tt.ownProcessGroup, true, false)

			h.firstSignal(t, tt.sig)

			if got := h.snapshot(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("events = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInterruptGuard_FirstSignalWhileTerraformHasTheTerminal_ShouldForwardAllButSIGINT(t *testing.T) {
	for _, tc := range []struct {
		sig  syscall.Signal
		want string
	}{{syscall.SIGINT, "interruptKillable"}, {syscall.SIGTERM, "interrupt"}, {syscall.SIGHUP, "interrupt"}} {
		t.Run(tc.sig.String(), func(t *testing.T) {
			h := newInterruptHarness(t, false, true, false)
			h.guard.terraformHasTerminal = true

			h.firstSignal(t, tc.sig)

			if got, want := h.snapshot(), []string{tc.want, "endRun"}; !reflect.DeepEqual(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
		})
	}
}

func TestInterruptGuard_SignalWhileTerminalHeldByEditor_ShouldHaveNoEffect(t *testing.T) {
	tests := []struct {
		name string
		sig  os.Signal
	}{
		{"SIGINT", syscall.SIGINT},
		{"SIGTERM", syscall.SIGTERM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, true, false)
			h.terminalHeld.Store(true)
			h.signals <- tt.sig
			h.signals <- tt.sig
			awaitInterrupt(t, h.heldChecks, "first signal checked while held")
			awaitInterrupt(t, h.heldChecks, "second signal checked while held")
			h.terminalHeld.Store(false)

			h.firstSignal(t, tt.sig)

			want := []string{"interrupt", "endRun"}
			if got := h.snapshot(); !reflect.DeepEqual(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
		})
	}
}

func TestInterruptGuard_SecondSignal_ShouldNoteShutdownThenExit(t *testing.T) {
	tests := []struct {
		name     string
		first    os.Signal
		sig      os.Signal
		wantCode int
		wantExit string
	}{
		{"SIGINT exits 130", syscall.SIGINT, syscall.SIGINT, 130, "exit:130"},
		{"SIGTERM exits 143", syscall.SIGTERM, syscall.SIGTERM, 143, "exit:143"},
		{"SIGINT then SIGTERM exits 143", syscall.SIGINT, syscall.SIGTERM, 143, "exit:143"},
		{"SIGHUP then SIGTERM exits 143", syscall.SIGHUP, syscall.SIGTERM, 143, "exit:143"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, true, false)
			h.firstSignal(t, tt.first)

			h.signals <- tt.sig

			if got := awaitInterrupt(t, h.exitCalls, "forced exit"); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			want := []string{"interrupt", "endRun", "killKillable", "stderr:" + forcedExitNote, "shutdown", tt.wantExit}
			if got := h.snapshot(); !reflect.DeepEqual(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
		})
	}
}

func TestInterruptGuard_SignalWhileFinishWaits_ShouldForceExit(t *testing.T) {
	tests := []struct {
		name     string
		sig      os.Signal
		wantCode int
		wantExit string
	}{
		{"SIGINT exits 130", syscall.SIGINT, 130, "exit:130"},
		{"SIGTERM exits 143", syscall.SIGTERM, 143, "exit:143"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, true, true)
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				h.guard.Finish(false)
			}()
			awaitInterrupt(t, h.waitStarted, "Wait to start")

			h.signals <- tt.sig

			if got := awaitInterrupt(t, h.exitCalls, "forced exit"); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			want := []string{
				"interrupt", "stderr:" + waitingNotice, "wait",
				"killKillable", "stderr:" + forcedExitNote, "shutdown", tt.wantExit,
			}
			if got := h.snapshot(); !reflect.DeepEqual(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
			h.releaseWait()
			awaitInterrupt(t, finished, "Finish to return")
		})
	}
}

// Closing one terminal sends several SIGHUPs, and the TUI can end on the dead
// terminal before the first one is read. Neither is a user forcing the exit.
func TestInterruptGuard_HangupWhileTerraformStops_ShouldKeepWaiting(t *testing.T) {
	tests := []struct {
		name  string
		first os.Signal
		want  os.Signal
		code  int
	}{
		{"after a hangup", syscall.SIGHUP, syscall.SIGHUP, 129},
		{"after a SIGINT", syscall.SIGINT, syscall.SIGINT, 130},
		{"after the TUI ended without a signal", nil, syscall.SIGHUP, 129},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, true, true)
			if tt.first != nil {
				h.firstSignal(t, tt.first)
			}
			type result struct {
				sig      os.Signal
				cutShort bool
			}
			finished := make(chan result, 1)
			go func() {
				sig, cutShort := h.guard.Finish(false)
				finished <- result{sig, cutShort}
			}()
			awaitInterrupt(t, h.waitStarted, "Wait to start")

			h.signals <- syscall.SIGHUP
			h.signals <- syscall.SIGHUP

			select {
			case code := <-h.exitCalls:
				t.Fatalf("exit(%d) while terraform still stops", code)
			case <-time.After(50 * time.Millisecond):
			}
			h.releaseWait()
			got := awaitInterrupt(t, finished, "Finish to return")
			if got.sig != tt.want || got.cutShort || interruptExitCode(got.sig) != tt.code {
				t.Errorf("Finish() = %v, cutShort %v; want %v, exit code %d", got.sig, got.cutShort, tt.want, tt.code)
			}
		})
	}
}

// The terminal that an editor holds is gone as well.
func TestInterruptGuard_HangupWhileTerminalHeldByEditor_ShouldEndTheRunWithoutBlockingTheWatcher(t *testing.T) {
	h := newInterruptHarness(t, true, true, false)
	h.terminalHeld.Store(true)
	h.endRunCalls = make(chan struct{}) // the TUI cannot quit before the editor ends

	h.signals <- syscall.SIGHUP
	h.signals <- syscall.SIGINT

	awaitInterrupt(t, h.heldChecks, "the editor's Ctrl+C to be read")
	awaitInterrupt(t, h.endRunCalls, "endRun")
	if got, want := h.snapshot(), []string{"interrupt", "endRun"}; !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestStartInterruptGuard_ShouldTakeAHangupUnlessItIsIgnored(t *testing.T) {
	for _, tt := range []struct {
		name    string
		ignored bool
	}{{"started in a terminal", false}, {"started with nohup", true}} {
		t.Run(tt.name, func(t *testing.T) {
			unignore := func() { // signal.Reset keeps a signal ignored
				c := make(chan os.Signal, 1)
				signal.Notify(c, syscall.SIGHUP)
				signal.Stop(c)
			}
			unignore()
			if tt.ignored {
				signal.Ignore(syscall.SIGHUP)
				t.Cleanup(unignore)
			}
			previous := notifySignals
			t.Cleanup(func() { notifySignals = previous })
			var taken []os.Signal
			notifySignals = func(_ chan<- os.Signal, sig ...os.Signal) { taken = sig }

			_, shutdown := startInterruptGuard(nil, io.Discard, func() {})
			shutdown()

			want := []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}
			if tt.ignored {
				want = want[:2]
			}
			if !reflect.DeepEqual(taken, want) {
				t.Errorf("signals taken = %v, want %v", taken, want)
			}
		})
	}
}

func TestInterruptGuard_Finish_WithoutSignal_ShouldInterruptAndWaitOnlyWhenRunning(t *testing.T) {
	tests := []struct {
		name         string
		running      bool
		dropped      bool
		want         []string
		wantStderr   string
		wantCutShort bool
	}{
		{"nothing running", false, false, []string{"interrupt"}, "", false},
		{"terraform finished, its result dropped", false, true, []string{"interrupt"}, "", true},
		{
			"terraform running",
			true,
			false,
			[]string{"interrupt", "stderr:" + waitingNotice, "wait"},
			waitingNotice,
			true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, tt.running, false)

			got, cutShort := h.guard.Finish(tt.dropped)

			if got != nil {
				t.Errorf("Finish() signal = %v, want nil", got)
			}
			if cutShort != tt.wantCutShort {
				t.Errorf("Finish() cutShort = %v, want %v", cutShort, tt.wantCutShort)
			}
			if events := h.snapshot(); !reflect.DeepEqual(events, tt.want) {
				t.Errorf("events = %v, want %v", events, tt.want)
			}
			if gotErr := h.stderrText(); gotErr != tt.wantStderr {
				t.Errorf("stderr = %q, want %q", gotErr, tt.wantStderr)
			}
		})
	}
}

func TestInterruptGuard_Finish_AfterSignal_ShouldReturnSignalWithoutSecondInterrupt(t *testing.T) {
	tests := []struct {
		name    string
		sig     os.Signal
		running bool
		want    []string
	}{
		{"SIGINT, nothing running", syscall.SIGINT, false, []string{"interrupt", "endRun"}},
		{"SIGTERM, nothing running", syscall.SIGTERM, false, []string{"interrupt", "endRun"}},
		{
			"SIGINT, terraform running",
			syscall.SIGINT,
			true,
			[]string{"interrupt", "endRun", "stderr:" + waitingNotice, "wait"},
		},
		{
			"SIGTERM, terraform running",
			syscall.SIGTERM,
			true,
			[]string{"interrupt", "endRun", "stderr:" + waitingNotice, "wait"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, tt.running, false)
			h.firstSignal(t, tt.sig)

			got, cutShort := h.guard.Finish(false)

			if got != tt.sig {
				t.Errorf("Finish() signal = %v, want %v", got, tt.sig)
			}
			if cutShort {
				t.Errorf("Finish() cutShort = true, want false after a signal")
			}
			if events := h.snapshot(); !reflect.DeepEqual(events, tt.want) {
				t.Errorf("events = %v, want %v", events, tt.want)
			}
		})
	}
}

func TestInterruptExitCode_ShouldMapSignalToConventionalCode(t *testing.T) {
	tests := []struct {
		sig  os.Signal
		want int
	}{
		{syscall.SIGINT, 130},
		{os.Interrupt, 130},
		{syscall.SIGTERM, 143},
		{syscall.SIGHUP, 129},
	}
	for _, tt := range tests {
		t.Run(tt.sig.String(), func(t *testing.T) {
			if got := interruptExitCode(tt.sig); got != tt.want {
				t.Errorf("interruptExitCode(%v) = %d, want %d", tt.sig, got, tt.want)
			}
		})
	}
}

func TestInterruptGuard_SignalAfterFinish_ShouldShutdownThenExitWithoutNote(t *testing.T) {
	tests := []struct {
		name     string
		first    os.Signal
		sig      os.Signal
		wantCode int
		want     []string
	}{
		{"SIGINT, no prior signal", nil, syscall.SIGINT, 130, []string{"interrupt", "shutdown", "exit:130"}},
		{"SIGTERM, no prior signal", nil, syscall.SIGTERM, 143, []string{"interrupt", "shutdown", "exit:143"}},
		{"SIGHUP, no prior signal", nil, syscall.SIGHUP, 129, []string{"interrupt", "shutdown", "exit:129"}},
		{
			"SIGTERM after a first SIGINT",
			syscall.SIGINT, syscall.SIGTERM, 143,
			[]string{"interrupt", "endRun", "shutdown", "exit:143"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, false, false)
			if tt.first != nil {
				h.firstSignal(t, tt.first)
			}
			h.guard.Finish(false)

			h.signals <- tt.sig

			if got := awaitInterrupt(t, h.exitCalls, "exit"); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			if got := h.snapshot(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("events = %v, want %v", got, tt.want)
			}
			if got := h.stderrText(); got != "" {
				t.Errorf("stderr = %q, want empty", got)
			}
		})
	}
}

// The first signal, or the quit that cut terraform off, has chosen the exit code by then.
func TestInterruptGuard_HangupAfterTheExitCodeWasChosen_ShouldKeepIt(t *testing.T) {
	for _, tt := range []struct {
		name    string
		first   os.Signal
		running bool // without a signal, a quit cuts terraform off
	}{
		{"after a SIGINT", syscall.SIGINT, false},
		{"after a SIGTERM", syscall.SIGTERM, false},
		{"after a hangup", syscall.SIGHUP, false},
		{"after a quit that cut terraform off", nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, tt.running, false)
			if tt.first != nil {
				h.firstSignal(t, tt.first)
			}
			sig, cutShort := h.guard.Finish(false)
			if sig != tt.first || cutShort != tt.running {
				t.Fatalf("Finish() = (%v, %v), want (%v, %v)", sig, cutShort, tt.first, tt.running)
			}

			h.signals <- syscall.SIGHUP

			select {
			case code := <-h.exitCalls:
				t.Fatalf("the watcher exited with %d", code)
			case <-time.After(50 * time.Millisecond):
			}
			h.guard.stop()
			h.signals <- syscall.SIGHUP
			if sig := h.guard.Late(); sig != nil {
				t.Errorf("Late() = %v after a hangup, want nil", sig)
			}
			h.signals <- syscall.SIGHUP
			h.signals <- syscall.SIGTERM
			if sig := h.guard.Late(); sig != syscall.SIGTERM {
				t.Errorf("Late() = %v, want the SIGTERM behind the hangup", sig)
			}
		})
	}
}

func TestInterruptGuard_SignalDuringShutdown_ShouldExitAfterShutdownWithoutRunningItAgain(t *testing.T) {
	h := newInterruptHarness(t, true, false, false)
	h.shutdownBlock = make(chan struct{})
	h.shutdownStarted = make(chan struct{})
	h.guard.Finish(false)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		h.guard.shutdownOnce()
	}()
	awaitInterrupt(t, h.shutdownStarted, "shutdown to start")

	h.signals <- syscall.SIGINT
	select {
	case code := <-h.exitCalls:
		t.Fatalf("exit(%d) before shutdown returned", code)
	case <-time.After(50 * time.Millisecond):
	}
	close(h.shutdownBlock)

	if got := awaitInterrupt(t, h.exitCalls, "exit"); got != 130 {
		t.Errorf("exit code = %d, want 130", got)
	}
	awaitInterrupt(t, shutdownDone, "shutdown to return")
	want := []string{"interrupt", "shutdown", "exit:130"}
	if got := h.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestInterruptGuard_ShutdownAfterForcedExit_ShouldNotRunShutdownAgain(t *testing.T) {
	h := newInterruptHarness(t, true, true, false)
	h.firstSignal(t, syscall.SIGINT)
	h.signals <- syscall.SIGINT
	awaitInterrupt(t, h.exitCalls, "forced exit")

	h.guard.shutdownOnce()

	want := []string{"interrupt", "endRun", "killKillable", "stderr:" + forcedExitNote, "shutdown", "exit:130"}
	if got := h.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestInterruptGuard_SignalPendingWhenStopRuns_ShouldExitBeforeStopReturns(t *testing.T) {
	tests := []struct {
		name     string
		sig      os.Signal
		wantCode int
		wantExit string
	}{
		{"SIGINT exits 130", syscall.SIGINT, 130, "exit:130"},
		{"SIGTERM exits 143", syscall.SIGTERM, 143, "exit:143"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, true, false, false)
			h.heldGate = make(chan struct{})
			h.guard.Finish(false)
			h.signals <- tt.sig
			awaitInterrupt(t, h.heldChecks, "watcher to take the signal")

			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				h.guard.stop()
				h.record("stopped")
			}()
			select {
			case <-stopped:
				t.Fatal("stop returned before the watcher handled the pending signal")
			case <-time.After(50 * time.Millisecond):
			}
			close(h.heldGate)

			awaitInterrupt(t, stopped, "stop to return")
			want := []string{"interrupt", "shutdown", tt.wantExit, "stopped"}
			if got := h.snapshot(); !reflect.DeepEqual(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
		})
	}
}

func TestInterruptGuard_StopWithoutWatch_ShouldRunShutdownAndReturn(t *testing.T) {
	signals := make(chan os.Signal, 1)
	shutdowns := 0
	guard := newInterruptGuard(noTerraformRuns{}, signals, false, func() bool { return false }, io.Discard,
		func() { shutdowns++ }, func(code int) { t.Errorf("exit(%d) without a signal", code) })
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		guard.stop()
	}()

	awaitInterrupt(t, stopped, "stop to return without a watcher")
	if shutdowns != 1 {
		t.Errorf("shutdown ran %d times, want 1", shutdowns)
	}
}

func TestInterruptGuard_SignalAfterStop_ShouldBeReportedLateWithoutClosingTheChannel(t *testing.T) {
	tests := []struct {
		name  string
		sig   os.Signal
		watch bool
	}{
		{"SIGINT after a watched run", syscall.SIGINT, true},
		{"SIGTERM after a watched run", syscall.SIGTERM, true},
		{"SIGINT after an unwatched run", syscall.SIGINT, false},
		{"SIGHUP after a watched run", syscall.SIGHUP, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signals := make(chan os.Signal, 2)
			guard := newInterruptGuard(noTerraformRuns{}, signals, false, func() bool { return false }, io.Discard,
				func() {}, func(code int) { t.Errorf("exit(%d): a late signal is for exitCode, not the watcher", code) })
			if tt.watch {
				guard.Watch(func() {})
			}
			guard.Finish(false)
			guard.stop()

			if sig := guard.Late(); sig != nil {
				t.Fatalf("Late() = %v before any signal, want nil", sig)
			}
			signals <- tt.sig // a closed channel panics here, as signal.Notify's send would
			if sig := guard.Late(); sig != tt.sig {
				t.Errorf("Late() = %v, want %v", sig, tt.sig)
			}
			if sig := guard.Late(); sig != nil {
				t.Errorf("second Late() = %v, want nil: a signal is reported once", sig)
			}
		})
	}
}

func TestSession_ExitCode_WhenASignalArrivesAfterTheRunReturned_ShouldBeTheSignalsCode(t *testing.T) {
	tests := []struct {
		name string
		sig  os.Signal
		code int
		want int
	}{
		{"SIGINT over success", syscall.SIGINT, 0, 130},
		{"SIGINT over a failed run", syscall.SIGINT, 1, 130},
		{"SIGTERM over success", syscall.SIGTERM, 0, 143},
		{"SIGHUP over success", syscall.SIGHUP, 0, 129},
		{"no signal keeps the run's code", nil, 3, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signals := make(chan os.Signal, 2)
			guard := newInterruptGuard(noTerraformRuns{}, signals, false, func() bool { return false }, io.Discard,
				func() {}, func(int) {})
			guard.stop()
			s := &Session{guard: guard}
			if tt.sig != nil {
				signals <- tt.sig
			}

			if got := s.exitCode(tt.code); got != tt.want {
				t.Errorf("exitCode(%d) = %d, want %d", tt.code, got, tt.want)
			}
		})
	}
}

func TestSession_ExitCode_WithoutARun_ShouldKeepTheCode(t *testing.T) {
	if got := (&Session{}).exitCode(7); got != 7 {
		t.Errorf("exitCode(7) = %d, want 7", got)
	}
}

// TestStartInterruptGuard_AfterShutdown_ShouldStillCatchSIGINT: the guard must
// not give the signal back before the process exits, or an inherited ignore
// would drop it.
func TestStartInterruptGuard_AfterShutdown_ShouldStillCatchSIGINT(t *testing.T) {
	catchSignals(t)

	guard, shutdown := startInterruptGuard(nil, io.Discard, func() {})
	guard.Watch(func() {})
	guard.Finish(false)
	shutdown()

	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("kill: %v", err)
	}
	deadline := time.After(interruptWait)
	for {
		if sig := guard.Late(); sig == syscall.SIGINT {
			return
		}
		select {
		case <-deadline:
			t.Fatal("the guard did not catch a SIGINT sent after shutdown")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestInterruptGuard_ForcedExit_ShouldSayWhetherTerraformStopped(t *testing.T) {
	const leftRunning = "tfui stopped without waiting for terraform, which may still be running\n"
	tests := []struct {
		name            string
		ownProcessGroup bool
		othersRunning   bool
		want            string
	}{
		{"Console alone, shared process group", false, false, forcedExitNote},
		{"an ordinary command, shared process group", false, true, leftRunning},
		{"an ordinary command, own process group", true, true, forcedExitNote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newInterruptHarness(t, tt.ownProcessGroup, true, false)
			h.othersRunning = tt.othersRunning
			h.firstSignal(t, syscall.SIGINT)

			h.signals <- syscall.SIGINT

			awaitInterrupt(t, h.exitCalls, "forced exit")
			if got := h.stderrText(); got != tt.want {
				t.Errorf("stderr = %q, want %q", got, tt.want)
			}
		})
	}
}
