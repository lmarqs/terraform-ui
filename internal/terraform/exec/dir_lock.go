package exec

import (
	"context"
	"sync"
)

// DirLock serializes terraform CLI operations per working directory.
// Multiple ExecService instances (created via WithDir) share a single
// DirLock to prevent concurrent terraform processes in the same directory.
// It is not reentrant: a method that holds the lock must not call one that takes it.
type DirLock struct {
	mu    sync.Mutex
	locks map[string]chan struct{} // a full channel is a held lock
}

func NewDirLock() *DirLock {
	return &DirLock{locks: make(map[string]chan struct{})}
}

func (d *DirLock) Acquire(dir string) { d.forDir(dir) <- struct{}{} }
func (d *DirLock) Release(dir string) { <-d.forDir(dir) }

// AcquireContext is Acquire, except that it gives up when ctx ends first. The
// caller holds the lock only when the error is nil.
func (d *DirLock) AcquireContext(ctx context.Context, dir string) error {
	select {
	case d.forDir(dir) <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *DirLock) forDir(dir string) chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l, ok := d.locks[dir]; ok {
		return l
	}
	l := make(chan struct{}, 1)
	d.locks[dir] = l
	return l
}
