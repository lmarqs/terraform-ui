package exec

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// causelessError is what terraform-exec returns when a context ends just as
// terraform exits with success.
type causelessError struct{ err error }

func (e causelessError) Is(target error) bool { return target == context.Canceled }
func (e causelessError) Unwrap() error        { return e.err }
func (e causelessError) Error() string        { return e.err.Error() }

func TestWithCause_ShouldReplaceOnlyAnErrorThatCannotBeFormatted(t *testing.T) {
	failure := errors.New("exit status 1")
	cancelled := fmt.Errorf("terraform: %w", context.Canceled)
	interrupted := causelessError{failure}
	for _, tc := range []struct {
		name string
		in   error
		want error
	}{
		{"success", nil, nil},
		{"failure", failure, failure},
		{"cancelled before it started", cancelled, cancelled},
		{"interrupted", interrupted, interrupted},
		{"cancelled as it succeeded", causelessError{}, context.Canceled},
		{"wrapped", fmt.Errorf("needs 0.15: %w", causelessError{}), context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := withCause(tc.in); got != tc.want {
				t.Errorf("withCause() = %v, want %v", got, tc.want)
			}
		})
	}
}

func hasEnded(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(20 * time.Millisecond):
		return false
	}
}

func TestStartContext_WhenCancelledWhileACommandStarts_ShouldEndOnlyOnceItHasStarted(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := newStartContext(parent)
	defer ctx.release()
	for range 2 { // an operation may start several commands
		ctx.Printf("starting")
		if err := ctx.Err(); err != nil {
			t.Fatalf("Err() = %v without a cancel", err)
		}
	}
	ctx.Printf("starting")

	cancel()

	if hasEnded(ctx) {
		t.Fatal("the context ended while the command was starting")
	}
	if err := ctx.Err(); err != nil {
		t.Errorf("Err() right after the start = %v, want nil", err)
	}
	if !hasEnded(ctx) || !errors.Is(ctx.Err(), context.Canceled) {
		t.Errorf("Err() = %v once the command started, want an ended context", ctx.Err())
	}
}

func TestStartContext_WhenCancelledOutsideAStart_ShouldEndAtOnce(t *testing.T) {
	for name, before := range map[string]func(*startContext){
		"before any command": func(*startContext) {},
		"while a command runs": func(ctx *startContext) {
			ctx.Printf("starting")
			_ = ctx.Err()
		},
	} {
		t.Run(name, func(t *testing.T) {
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := newStartContext(parent)
			defer ctx.release()
			before(ctx)

			cancel()

			if !hasEnded(ctx) || !errors.Is(ctx.Err(), context.Canceled) {
				t.Errorf("Err() = %v, want an ended context", ctx.Err())
			}
			ctx.Printf("starting")
			if ctx.Err() == nil {
				t.Error("a command built after the cancel would start")
			}
		})
	}
}
