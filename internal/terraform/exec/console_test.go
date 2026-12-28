package exec

import (
	"context"
	"errors"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/logging"
)

const (
	consoleTimeout = 5 * time.Second
	startTimeout   = time.Minute // a loaded machine can take seconds to start the fake binary
)

type consoleResult struct {
	out string
	err error
}

// newConsoleService returns a service whose binary is a shell script with body.
func newConsoleService(t *testing.T, body string) (*ExecService, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "fake-terraform")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return NewExecService(dir, binary, nil), dir
}

func startConsole(ctx context.Context, svc *ExecService, expression string) <-chan consoleResult {
	result := make(chan consoleResult, 1)
	go func() {
		out, err := svc.Console(ctx, expression)
		result <- consoleResult{out, err}
	}()
	return result
}

func awaitConsole(t *testing.T, result <-chan consoleResult) consoleResult {
	t.Helper()
	select {
	case r := <-result:
		return r
	case <-time.After(consoleTimeout):
		t.Fatal("Console did not return")
		return consoleResult{}
	}
}

func awaitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not created", path)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// cancelOnceStarted runs call and cancels it when the fake terraform creates started in dir.
func cancelOnceStarted(t *testing.T, svc *ExecService, dir string, call func(context.Context, *ExecService) error) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- call(ctx, svc) }()
	awaitFile(t, filepath.Join(dir, "started"))
	cancel()
	return <-result
}

func TestExecServiceConsole_WhenEvaluationSucceeds_ShouldRunInWorkingDirWithExpressionOnStdin(t *testing.T) {
	svc, dir := newConsoleService(t, `[ "$*" = "console -no-color" ] || { echo "args: $*" >&2; exit 2; }
pwd
cat`)

	out, err := svc.Console(context.Background(), "1+1")

	if err != nil {
		t.Fatalf("Console() error = %v", err)
	}
	if want := dir + "\n1+1\n"; out != want {
		t.Errorf("Console() = %q, want %q", out, want)
	}
}

func TestExecServiceConsole_WhenTerraformFails_ShouldReportWhy(t *testing.T) {
	t.Run("with stderr, every line of it and no exit status", func(t *testing.T) {
		svc, _ := newConsoleService(t, `printf '\nError: Reference to undeclared input variable\n\n  on <console-input> line 1:\n' >&2
exit 1`)

		_, err := svc.Console(context.Background(), "var.nope")

		want := "terraform console:\nError: Reference to undeclared input variable\n\n  on <console-input> line 1:"
		if err == nil || err.Error() != want {
			t.Errorf("Console() error = %q, want %q", err, want)
		}
	})

	t.Run("without stderr, the exit status", func(t *testing.T) {
		svc, _ := newConsoleService(t, `exit 3`)

		_, err := svc.Console(context.Background(), "1")

		var exitErr *osexec.ExitError
		if !errors.As(err, &exitErr) || err.Error() != "terraform console: exit status 3" {
			t.Errorf("Console() error = %v, want the wrapped exit status 3", err)
		}
	})

	t.Run("with a missing binary, the binary's path", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no-such-terraform")
		svc := NewExecService(t.TempDir(), missing, nil)

		_, err := svc.Console(context.Background(), "1")

		if err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("Console() error = %v, want it to name %s", err, missing)
		}
	})
}

func TestExecServiceConsole_WhenCancelled_ShouldReturnPromptly(t *testing.T) {
	tests := []struct {
		name string
		stop func(svc *ExecService, cancel context.CancelFunc)
	}{
		{"by the caller's context", func(_ *ExecService, cancel context.CancelFunc) { cancel() }},
		{"by Runs().Interrupt()", func(svc *ExecService, _ context.CancelFunc) { svc.Runs().Interrupt() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, dir := newConsoleService(t, `: > started
exec sleep 30`)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			result := startConsole(ctx, svc, "1")
			awaitFile(t, filepath.Join(dir, "started"))

			tt.stop(svc, cancel)

			if r := awaitConsole(t, result); r.err == nil {
				t.Error("Console() error = nil after cancellation")
			}
		})
	}
}

func TestExecServiceConsole_WhenCancelled_ShouldInterruptRatherThanKill(t *testing.T) {
	svc, dir := newConsoleService(t, `trap 'echo interrupted > trapped; exit 1' INT
: > started
while :; do sleep 0.05; done`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := startConsole(ctx, svc, "1")
	awaitFile(t, filepath.Join(dir, "started"))

	cancel()

	awaitConsole(t, result)
	if _, err := os.Stat(filepath.Join(dir, "trapped")); err != nil {
		t.Errorf("terraform did not receive SIGINT: %v", err)
	}
}

func TestExecServiceConsole_WhenTerraformIgnoresTheInterrupt_ShouldKillReapAndFreeTheDirectory(t *testing.T) {
	svc, dir := newConsoleService(t, `[ -e pid ] && { echo again; exit 0; }
trap '' INT
echo $$ > pid.tmp && mv pid.tmp pid
exec sleep 30`)
	grace := ConsoleGrace
	ConsoleGrace = 50 * time.Millisecond
	t.Cleanup(func() { ConsoleGrace = grace })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := startConsole(ctx, svc, "1")
	awaitFile(t, filepath.Join(dir, "pid"))

	cancel()

	if r := awaitConsole(t, result); r.err == nil {
		t.Error("Console() error = nil after the kill")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if child, err := os.FindProcess(pid); err == nil && child.Signal(syscall.Signal(0)) == nil {
		t.Errorf("terraform (pid %d) is still running or was not reaped", pid)
	}
	if svc.Runs().Running() {
		t.Error("the killed evaluation is still tracked, so quitting would wait for it")
	}
	if r := awaitConsole(t, startConsole(context.Background(), svc, "1")); r.err != nil || r.out != "again\n" {
		t.Errorf("next Console() = %q, %v; want the directory usable again", r.out, r.err)
	}
}

func TestExecServiceConsole_WhenCancelledWhileQueued_ShouldReturnWithoutStartingTerraform(t *testing.T) {
	svc, dir := newConsoleService(t, `: > started`)
	svc.dirLock.Acquire(dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := startConsole(ctx, svc, "1")
	select {
	case <-result:
		t.Fatal("Console returned while the directory was locked")
	case <-time.After(50 * time.Millisecond):
	}

	cancel()

	if r := awaitConsole(t, result); !errors.Is(r.err, context.Canceled) {
		t.Errorf("Console() error = %v, want context.Canceled", r.err)
	}
	svc.dirLock.Release(dir)
	if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
		t.Error("the cancelled evaluation started terraform")
	}
	if r := awaitConsole(t, startConsole(context.Background(), svc, "1")); r.err != nil {
		t.Errorf("next Console() error = %v, want the directory usable", r.err)
	}
}

func TestExecServiceConsole_WhenOnLinux_ShouldRunTerraformInItsOwnProcessGroup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("tfui sets Setpgid only on linux")
	}
	// Field 5 of /proc/<pid>/stat is the process group.
	svc, _ := newConsoleService(t, `read -r _ _ _ _ pgrp _ < /proc/$$/stat
echo "$$ $pgrp"`)

	out, err := svc.Console(context.Background(), "1")

	if err != nil {
		t.Fatalf("Console() error = %v", err)
	}
	if ids := strings.Fields(out); len(ids) != 2 || ids[0] != ids[1] {
		t.Errorf("pid and process group = %q, want them equal", out)
	}
}

func TestExecServiceConsole_WhenDirectoryLocked_ShouldWaitBeforeStartingTerraform(t *testing.T) {
	svc, dir := newConsoleService(t, `: > started`)
	started := filepath.Join(dir, "started")
	svc.dirLock.Acquire(dir)

	result := startConsole(context.Background(), svc, "1")

	select {
	case <-result:
		t.Error("Console returned while the directory was locked")
	case <-time.After(200 * time.Millisecond):
	}
	if _, err := os.Stat(started); err == nil {
		t.Error("terraform started while the directory was locked")
	}

	svc.dirLock.Release(dir)
	if r := awaitConsole(t, result); r.err != nil {
		t.Fatalf("Console() error = %v", r.err)
	}
	awaitFile(t, started)
}

func TestExecServiceConsole_WhenDebugLogging_ShouldNeverLogTheExpression(t *testing.T) {
	logDir := t.TempDir()
	logging.Init(true, "test", "", "", logDir)
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })
	// Terraform's diagnostics quote the expression.
	svc, _ := newConsoleService(t, `cat >&2
exit 1`)

	if _, err := svc.Console(context.Background(), `"s3cr3t"`); err == nil {
		t.Fatal("Console() error = nil")
	}

	log, err := os.ReadFile(filepath.Join(logDir, "session.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"cmd":"console"`) {
		t.Errorf("log does not mention the console run: %s", log)
	}
	if strings.Contains(string(log), "s3cr3t") {
		t.Errorf("log holds the expression: %s", log)
	}
}
