package exec

import (
	"context"
	"sync"
)

// Runs tracks the terraform calls a session started, so shutdown can
// interrupt every one of them and wait for each to return.
type Runs struct {
	mu          sync.Mutex
	idle        *sync.Cond
	outstanding int
	nextID      int
	tracked     map[int]trackedRun
	interrupted bool
	// killableInterrupted is interrupted for the killable calls alone.
	killableInterrupted bool
}

type trackedRun struct {
	cancel   context.CancelFunc
	killable bool
}

// NewRuns creates an empty tracker.
func NewRuns() *Runs {
	r := &Runs{tracked: make(map[int]trackedRun)}
	r.idle = sync.NewCond(&r.mu)
	return r
}

// Track registers a terraform call. The returned context is cancelled when ctx
// is, or when Interrupt runs (immediately, if it already has). The caller
// must call done when the call returns.
func (r *Runs) Track(ctx context.Context) (context.Context, func()) {
	return r.track(ctx, false)
}

// TrackKillable is Track for a call that kills terraform when it outlasts a
// grace period after its context is cancelled. InterruptKillable reaches it too.
func (r *Runs) TrackKillable(ctx context.Context) (context.Context, func()) {
	return r.track(ctx, true)
}

func (r *Runs) track(ctx context.Context, killable bool) (context.Context, func()) {
	tracked, cancel := context.WithCancel(ctx)

	r.mu.Lock()
	id := r.nextID
	r.nextID++
	r.outstanding++
	r.tracked[id] = trackedRun{cancel: cancel, killable: killable}
	if r.interrupted || killable && r.killableInterrupted {
		cancel()
	}
	r.mu.Unlock()

	var once sync.Once
	return tracked, func() {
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
