//go:build unix

package exec

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// callsThatWait are the operations that wait for terraform after a cancel.
var callsThatWait = map[string]func(context.Context, *ExecService) error{
	"plan": func(ctx context.Context, s *ExecService) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err },
	"plan json": func(ctx context.Context, s *ExecService) error {
		_, _, err := s.PlanJSON(ctx, sdk.PlanOptions{})
		return err
	},
	"apply":         func(ctx context.Context, s *ExecService) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
	"state":         func(ctx context.Context, s *ExecService) error { _, err := s.StateList(ctx); return err },
	"validate":      func(ctx context.Context, s *ExecService) error { _, err := s.Validate(ctx); return err },
	"output":        func(ctx context.Context, s *ExecService) error { _, err := s.Output(ctx); return err },
	"validate json": func(ctx context.Context, s *ExecService) error { _, err := s.ValidateJSON(ctx); return err },
	"output json":   func(ctx context.Context, s *ExecService) error { _, err := s.OutputJSON(ctx); return err },
	"passthrough": func(ctx context.Context, s *ExecService) error {
		_, err := s.Passthrough(ctx, []string{"output"}, []string{"-raw", "url"}, false)
		return err
	},
	"version json": func(ctx context.Context, s *ExecService) error { _, err := s.VersionJSON(ctx); return err },
	"init":         func(ctx context.Context, s *ExecService) error { return s.Init(ctx, sdk.InitOptions{}) },
	"version":      func(ctx context.Context, s *ExecService) error { _, err := s.Version(ctx); return err },
	"force-unlock": func(ctx context.Context, s *ExecService) error {
		return s.ForceUnlock(ctx, "id", sdk.ForceUnlockOptions{Force: true})
	},
	"state rm":         func(ctx context.Context, s *ExecService) error { return s.StateRm(ctx, "a.b") },
	"state mv":         func(ctx context.Context, s *ExecService) error { return s.StateMove(ctx, "a.b", "a.c") },
	"import":           func(ctx context.Context, s *ExecService) error { return s.Import(ctx, "a.b", "id") },
	"taint":            func(ctx context.Context, s *ExecService) error { return s.Taint(ctx, "a.b") },
	"untaint":          func(ctx context.Context, s *ExecService) error { return s.Untaint(ctx, "a.b") },
	"workspace show":   func(ctx context.Context, s *ExecService) error { _, err := s.Workspace(ctx); return err },
	"workspace list":   func(ctx context.Context, s *ExecService) error { _, err := s.WorkspaceList(ctx); return err },
	"workspace select": func(ctx context.Context, s *ExecService) error { return s.WorkspaceSelect(ctx, "dev") },
	"workspace new": func(ctx context.Context, s *ExecService) error {
		return s.WorkspaceNew(ctx, "dev")
	},
	"workspace delete": func(ctx context.Context, s *ExecService) error {
		return s.WorkspaceDelete(ctx, "dev", sdk.WorkspaceDeleteOptions{})
	},
}

// overfillingTerraform overfills the pipe, so a terraform that nothing reads from or
// waits for never ends. Otherwise it ends with exitCode.
func overfillingTerraform(t *testing.T, exitCode int) (dir, binary string) {
	t.Helper()
	dir = t.TempDir()
	binary = filepath.Join(dir, "terraform")
	script := `#!/bin/sh
[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; exit 0; }
head -c 200000 /dev/zero
exit ` + strconv.Itoa(exitCode) + "\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, binary
}

func requireNoChildProcess(t *testing.T) {
	t.Helper()
	if pid, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil); !errors.Is(err, syscall.ECHILD) {
		t.Fatalf("terraform is still running or was not reaped (wait4 = %d, %v)", pid, err)
	}
}

// cancelDuringStart runs call and cancels it while its nth process starts: after the
// last check of the context before the start, and before the first one after it. It
// returns how many processes started. With nth 0 it cancels nothing.
//
// A start needs syscall.ForkLock, so while the test holds that lock for reading, the
// start waits there, and TryRLock fails because of it.
func cancelDuringStart(call func(context.Context) error, nth int) (starts int, err error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	returned := make(chan error, 1)
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	go func() { returned <- call(ctx) }()
	for {
		select {
		case err := <-returned:
			return starts, err
		case <-time.After(100 * time.Microsecond):
		}
		if syscall.ForkLock.TryRLock() {
			syscall.ForkLock.RUnlock()
			continue
		}
		starts++
		if starts == nth {
			cancel()
			time.Sleep(time.Millisecond) // the cancel reaches the call's own context
		}
		syscall.ForkLock.RUnlock()
		syscall.ForkLock.RLock() // granted once this start is over
	}
}

var logEnvsThatChangeWhatStarts = map[string]map[string]string{
	"without a log":                   nil,
	"with a log, so version is first": {"TF_LOG": "DEBUG", "TF_LOG_PATH": os.DevNull},
}

func TestExecService_WhenCancelledRightAfterAStart_ShouldReturnACancellationAndReapTerraform(t *testing.T) {
	for name, vars := range logEnvsThatChangeWhatStarts {
		t.Run(name, func(t *testing.T) {
			setOnlyLogVariables(t, vars)
			testCancelRightAfterEachStart(t)
		})
	}
}

func testCancelRightAfterEachStart(t *testing.T) {
	dir, binary := overfillingTerraform(t, 1)
	for name, call := range callsThatWait {
		t.Run(name, func(t *testing.T) {
			run := func(ctx context.Context) error {
				return call(ctx, NewExecService(dir, binary, terraform.NewServiceCache()))
			}
			starts, _ := cancelDuringStart(run, 0)
			if starts == 0 {
				t.Fatal("setup: the operation started no process")
			}

			for nth := 1; nth <= starts; nth++ {
				started, err := cancelDuringStart(run, nth)

				if started != nth {
					t.Errorf("%d processes started, want none after the cancelled one, number %d", started, nth)
				}
				if !errors.Is(err, context.Canceled) {
					t.Errorf("error = %v, want a cancellation", err)
				}
				if err != nil && strings.Contains(err.Error(), "PANIC") {
					t.Errorf("error = %q, want one that can be formatted", err)
				}
				requireNoChildProcess(t)
			}
		})
	}
}

func TestExecService_WhenCancelledAtAnyMoment_ShouldReturnAnErrorThatCanBeFormattedAndLeaveNoProcess(t *testing.T) {
	for name, vars := range logEnvsThatChangeWhatStarts {
		t.Run(name, func(t *testing.T) {
			setOnlyLogVariables(t, vars)
			testCancelAtAnyMoment(t)
		})
	}
}

func testCancelAtAnyMoment(t *testing.T) {
	dir, binary := overfillingTerraform(t, 0)
	for name, call := range callsThatWait {
		t.Run(name, func(t *testing.T) {
			svc := NewExecService(dir, binary, terraform.NewServiceCache())
			start := time.Now()
			_ = call(context.Background(), svc)
			whole := time.Since(start)

			for range 40 {
				ctx, cancel := context.WithCancel(context.Background())
				timer := time.AfterFunc(time.Duration(rand.Int63n(int64(whole))), cancel)
				err := call(ctx, NewExecService(dir, binary, terraform.NewServiceCache()))
				timer.Stop()
				if err != nil && strings.Contains(err.Error(), "PANIC") {
					t.Fatalf("error = %q, want one that can be formatted", err)
				}
				cancel()
				requireNoChildProcess(t)
			}
		})
	}
}
