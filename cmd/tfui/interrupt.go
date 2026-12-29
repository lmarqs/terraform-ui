package main

import (
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/lmarqs/terraform-ui/internal/editor"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const (
	forcedExitMessage  = "terraform was stopped without finishing\n"
	leftRunningMessage = "tfui stopped without waiting for terraform, which may still be running\n"
	waitingMessage     = "Waiting for terraform to stop… (Ctrl+C again to force)\n"
)

// terraformRuns is what the guard needs from exec.Runs.
type terraformRuns interface {
	Interrupt()
	InterruptKillable()
	KillKillable() bool
	Wait()
	Running() bool
}

// interruptGuard owns SIGINT, SIGTERM and SIGHUP for one run: the first signal
// interrupts terraform and ends the run, a later SIGINT or SIGTERM forces the exit.
type interruptGuard struct {
	runs            terraformRuns
	signals         <-chan os.Signal
	ownProcessGroup bool
	// terraformHasTerminal is set, before Watch, when terraform reads the terminal
	// itself: the terminal sends it Ctrl+C, and a SIGTERM reaches tfui alone.
	terraformHasTerminal bool
	terminalHeld         func() bool
	stderr               io.Writer
	shutdown             func()
	exit                 func(int)
	done                 chan struct{}
	quit                 chan struct{}
	watching             bool

	mu           sync.Mutex
	received     os.Signal
	finishing    bool
	finished     bool
	shutdownDone sync.Once
}

// newInterruptGuard builds a guard. runs may be a no-op tracker (macro runs);
// signals is the channel signal.Notify feeds; ownProcessGroup is
// exec.TerraformHasOwnProcessGroup; terminalHeld is editor.HoldsTerminal;
// shutdown is registry.Shutdown; exit is os.Exit in production.
func newInterruptGuard(runs terraformRuns, signals <-chan os.Signal, ownProcessGroup bool,
	terminalHeld func() bool, stderr io.Writer, shutdown func(), exit func(int)) *interruptGuard {
	return &interruptGuard{
		runs:            runs,
		signals:         signals,
		ownProcessGroup: ownProcessGroup,
		terminalHeld:    terminalHeld,
		stderr:          stderr,
		shutdown:        shutdown,
		exit:            exit,
		done:            make(chan struct{}),
		quit:            make(chan struct{}),
	}
}

// Watch reads signals until stop. A signal while an editor holds the terminal
// is dropped: it is the user's Ctrl+C for the editor. A SIGHUP is not, since
// that terminal is gone. The first other signal is recorded, interrupts
// terraform and calls endRun. When terraform shares tfui's process group, the
// terminal already sent it a SIGINT, and only the killable calls are
// interrupted, to bound their stop. A SIGHUP always interrupts terraform: a
// closed terminal has already ended it, and a SIGHUP sent to tfui alone has not
// reached it. So does a SIGTERM when terraformHasTerminal is set.
// A later signal, or any signal while Finish runs, forces the exit, unless it
// is a SIGHUP: closing one terminal sends several, and terraform must still get
// to stop. A SIGHUP after another signal never changes the exit code.
// A signal after Finish returned, when terraform has finished, exits after
// plugin cleanup without the forced-exit note. Watch closes done when it
// stops reading.
func (g *interruptGuard) Watch(endRun func()) {
	g.watching = true
	go func() {
		defer close(g.done)
		for {
			select {
			case <-g.quit:
				return
			case sig := <-g.signals:
				if sig != syscall.SIGHUP && g.terminalHeld() {
					continue
				}
				switch g.record(sig) {
				case firstSignal:
					if g.ownProcessGroup || sig == syscall.SIGHUP || g.terraformHasTerminal && sig == syscall.SIGTERM {
						g.runs.Interrupt()
					} else {
						g.runs.InterruptKillable()
					}
					// The TUI takes the quit only after an open editor ends, and
					// meanwhile the watcher must drop that editor's Ctrl+C.
					go endRun()
				case ignoredHangup:
				case signalWhileTerraformMayRun:
					g.forceExit(sig)
					return
				case signalAfterTerraform:
					g.exitBy(sig)
					return
				}
			}
		}
	}()
}

type signalState int

const (
	firstSignal signalState = iota
	ignoredHangup
	signalWhileTerraformMayRun
	signalAfterTerraform
)

func (g *interruptGuard) record(sig os.Signal) signalState {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case g.received != nil && sig == syscall.SIGHUP:
		return ignoredHangup
	case g.finished:
		return signalAfterTerraform
	case g.finishing && sig == syscall.SIGHUP:
		g.received = sig
		return ignoredHangup
	case g.received != nil || g.finishing:
		return signalWhileTerraformMayRun
	}
	g.received = sig
	return firstSignal
}

func (g *interruptGuard) exitBy(sig os.Signal) {
	g.shutdownOnce()
	g.exit(interruptExitCode(sig))
}

// forceExit exits without waiting for terraform. It first kills the killable
// calls: exiting drops their kill timers, and where terraform shares tfui's
// process group nothing else would end them. There, other calls run on.
func (g *interruptGuard) forceExit(sig os.Signal) {
	message := forcedExitMessage
	if othersRunning := g.runs.KillKillable(); othersRunning && !g.ownProcessGroup {
		message = leftRunningMessage
	}
	_, _ = io.WriteString(g.stderr, message)
	g.exitBy(sig)
}

// shutdownOnce runs plugin cleanup the first time it is called; a concurrent
// call waits for that run to end.
func (g *interruptGuard) shutdownOnce() {
	g.shutdownDone.Do(g.shutdown)
}

// stop runs plugin cleanup unless a signal already ran it, then ends the
// watcher and waits for it. The signals stay registered with the runtime and
// their channel stays open: Late reports one that arrives from here on, so the
// process exit code can still reflect it. A signal the watcher already took
// exits the process during that wait. Without a watcher, as after a panic
// before Watch, it does not wait. A stderr that is never drained can stall the
// wait, as it stalls the TUI.
func (g *interruptGuard) stop() {
	g.shutdownOnce()
	close(g.quit)
	if g.watching {
		<-g.done
	}
}

// Late returns a signal that arrived after stop ended the watcher, or nil. It
// skips a SIGHUP when an earlier signal chose the exit code.
func (g *interruptGuard) Late() os.Signal {
	g.mu.Lock()
	defer g.mu.Unlock()
	for {
		select {
		case sig := <-g.signals:
			if sig == syscall.SIGHUP && g.received != nil {
				continue
			}
			return sig
		default:
			return nil
		}
	}
}

// Finish runs once the program or headless driver returned. Without a prior
// signal it interrupts terraform; if terraform still runs, it says so on
// stderr and waits for it. resultDropped says that a quit ended the run before
// it took terraform's result, although terraform may have ended since. Finish
// returns the first signal received, or nil, and cutShort when the run ended
// without a signal while terraform still ran or its result was dropped: the run
// must not report the plugin's result.
func (g *interruptGuard) Finish(resultDropped bool) (sig os.Signal, cutShort bool) {
	g.mu.Lock()
	g.finishing = true
	received := g.received
	g.mu.Unlock()

	if received == nil {
		g.runs.Interrupt()
	}
	running := g.runs.Running()
	if running {
		_, _ = io.WriteString(g.stderr, waitingMessage)
		g.runs.Wait()
	}

	g.mu.Lock()
	g.finished = true
	received = g.received // a hangup while tfui waited
	cutShort = received == nil && (running || resultDropped)
	if cutShort {
		g.received = os.Interrupt // the run exits as for SIGINT, and a hangup must not change that
	}
	g.mu.Unlock()
	return received, cutShort
}

// interruptExitCode maps SIGHUP to 129, SIGINT to 130 and SIGTERM to 143.
func interruptExitCode(sig os.Signal) int {
	switch sig {
	case syscall.SIGHUP:
		return 129
	case syscall.SIGTERM:
		return 143
	default:
		return 130
	}
}

// noTerraformRuns is the tracker of a run that starts no terraform process.
type noTerraformRuns struct{}

func (noTerraformRuns) Interrupt()         {}
func (noTerraformRuns) InterruptKillable() {}
func (noTerraformRuns) KillKillable() bool { return false }
func (noTerraformRuns) Wait()              {}
func (noTerraformRuns) Running() bool      { return false }

func terraformRunsOf(svc sdk.Service) terraformRuns {
	if execSvc, ok := svc.(*tfexec.ExecService); ok {
		return execSvc.Runs()
	}
	return noTerraformRuns{}
}

// notifySignals registers the guard's channel. Tests replace it: the guard never
// releases the signals, so a test binary would stop reacting to Ctrl+C.
var notifySignals = signal.Notify

// terraformHasOwnProcessGroup is a variable so that tests on Linux can cover the
// platforms where terraform shares tfui's process group.
var terraformHasOwnProcessGroup = tfexec.TerraformHasOwnProcessGroup

// exitProcess ends tfui on a forced exit. Tests replace it.
var exitProcess = os.Exit

// startInterruptGuard makes tfui the owner of SIGINT, SIGTERM and SIGHUP for one
// run, except a SIGHUP that nohup made tfui ignore.
// The returned shutdown runs plugin cleanup unless a signal already ran it and
// ends the watcher; a run defers it. The signals are never given back: the
// process exits right after the run, and a signal handed back earlier would be
// dropped when it was inherited as ignored, so the exit code could miss it.
func startInterruptGuard(svc sdk.Service, stderr io.Writer, cleanup func()) (*interruptGuard, func()) {
	signals := make(chan os.Signal, 2)
	owned := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		owned = append(owned, syscall.SIGHUP)
	}
	notifySignals(signals, owned...)
	guard := newInterruptGuard(terraformRunsOf(svc), signals, terraformHasOwnProcessGroup,
		editor.HoldsTerminal, stderr, cleanup, exitProcess)
	return guard, guard.stop
}
