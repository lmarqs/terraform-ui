package exec

import (
	"context"
	"os"
	"os/exec"
	"sync"
)

// Runs tracks the terraform calls a session started, so shutdown can
// interrupt every one of them and wait for each to return.
type Runs struct {
	mu          sync.Mutex
	idle        *sync.Cond
	outstanding int
	nextID      int
	tracked     map[int]*trackedRun
	interrupted bool
	// killableInterrupted is interrupted for the killable calls alone.
	killableInterrupted bool
	killed              bool // by KillKillable
}

type trackedRun struct {
	cancel   context.CancelFunc
	killable bool
	process  *os.Process // of a killable call, once started
}

// NewRuns creates an empty tracker.
func NewRuns() *Runs {
	r := &Runs{tracked: make(map[int]*trackedRun)}
	r.idle = sync.NewCond(&r.mu)
	return r
}

// Track registers a terraform call. The returned context is cancelled when ctx
// is, or when Interrupt runs (immediately, if it already has). The caller
// must call done when the call returns.
func (r *Runs) Track(ctx context.Context) (context.Context, func()) {
	tracked, _, done := r.track(ctx, false)
	return tracked, done
}

// TrackKillable is Track for a call that kills terraform when it outlasts a
// grace period after its context is cancelled. InterruptKillable and KillKillable
// reach it too. The caller must start terraform with start.
func (r *Runs) TrackKillable(ctx context.Context) (tracked context.Context, start func(*exec.Cmd) error, done func()) {
	tracked, run, done := r.track(ctx, true)
	start = func(cmd *exec.Cmd) error {
		// Under the lock, so KillKillable never misses a process that is starting.
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.killed {
			return context.Canceled
		}
		err := cmd.Start()
		run.process = cmd.Process
		return err
	}
	return tracked, start, done
}

func (r *Runs) track(ctx context.Context, killable bool) (context.Context, *trackedRun, func()) {
	tracked, cancel := context.WithCancel(ctx)

	r.mu.Lock()
	id := r.nextID
	r.nextID++
	r.outstanding++
	run := &trackedRun{cancel: cancel, killable: killable}
	r.tracked[id] = run
	if r.interrupted || killable && r.killableInterrupted {
		cancel()
	}
	r.mu.Unlock()

	var once sync.Once
	return tracked, run, func() {
		once.Do(func() {
			cancel()
			r.mu.Lock()
			delete(r.tracked, id)
			r.outstanding--
			if r.outstanding == 0 {
				r.idle.Broadcast()
			}
			r.mu.Unlock()
		})
	}
}

// Interrupt cancels every tracked context, including any tracked later.
func (r *Runs) Interrupt() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.interrupted = true
	for _, run := range r.tracked {
		run.cancel()
	}
}

// InterruptKillable is Interrupt for the TrackKillable calls alone. It is for a
// signal that terraform received without tfui: the other calls must not get a
// second interrupt, but only a cancelled context starts a killable call's grace
// period.
func (r *Runs) InterruptKillable() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.killableInterrupted = true
	for _, run := range r.tracked {
		if run.killable {
			run.cancel()
		}
	}
}

// KillKillable kills the terraform of every TrackKillable call at once and lets
// none start later. It reports whether other calls still run.
func (r *Runs) KillKillable() (othersRunning bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.killed = true
	for _, run := range r.tracked {
		if !run.killable {
			othersRunning = true
		}
		if run.process != nil {
			_ = run.process.Kill() // fails only when it already ended
		}
	}
	return othersRunning
}

// Wait blocks until every tracked call has called done.
func (r *Runs) Wait() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.outstanding > 0 {
		r.idle.Wait()
	}
}

// Running reports whether a tracked call has not yet called done.
func (r *Runs) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.outstanding > 0
}
