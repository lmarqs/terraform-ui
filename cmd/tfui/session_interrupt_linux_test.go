//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
)

const shortConsoleGrace = 100 * time.Millisecond

// holdSignals gives the test the channel of the guard it starts next, in place
// of real signals, and sets whether terraform has its own process group.
func holdSignals(t *testing.T, ownProcessGroup bool) <-chan chan<- os.Signal {
	t.Helper()
	notify, own, grace := notifySignals, terraformHasOwnProcessGroup, tfexec.ConsoleGrace
	t.Cleanup(func() {
		notifySignals, terraformHasOwnProcessGroup, tfexec.ConsoleGrace = notify, own, grace
	})
	registered := make(chan chan<- os.Signal, 1)
	notifySignals = func(c chan<- os.Signal, _ ...os.Signal) { registered <- c }
	terraformHasOwnProcessGroup = ownProcessGroup
	tfexec.ConsoleGrace = shortConsoleGrace
	return registered
}

func fakeTerraform(t *testing.T, dir, body string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "terraform")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\ncd '"+dir+"'\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return binary
}

func waitForFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(time.Minute) // a loaded machine can take seconds to start the fake binary
	for time.Now().Before(deadline) {
		if content, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(content))
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s was not created", path)
	return ""
}

func TestRunApp_WhenSignalledWhileConsoleIgnoresTheInterrupt_ShouldKillItAndExitWithTheSignalsCode(t *testing.T) {
	for _, tc := range []struct {
		name            string
		sig             os.Signal
		ownProcessGroup bool
		wantCode        int
	}{
		{"SIGINT, shared process group", syscall.SIGINT, false, 130},
		{"SIGTERM, shared process group", syscall.SIGTERM, false, 143},
		{"SIGINT, own process group", syscall.SIGINT, true, 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := holdSignals(t, tc.ownProcessGroup)
			dir := t.TempDir()
			pidFile := filepath.Join(dir, "pid")
			binary := fakeTerraform(t, dir, `[ "$1" = console ] || exit 1
trap '' INT
echo $$ > pid.tmp && mv pid.tmp pid
exec sleep 30`)
			controller, terminal := openPTY(t)
			screen := &lockedBuffer{}
			go func() { _, _ = io.Copy(screen, controller) }()
			stdout := os.Stdout
			os.Stdout = terminal
			t.Cleanup(func() { os.Stdout = stdout })
			cfg := config.Config{Dir: dir}
			cfg.Terraform.Bin = binary
			session := &Session{cfg: cfg, effects: Effects{Stdin: terminal, Stdout: io.Discard, Stderr: io.Discard}}
			done := make(chan error, 1)
			go func() { done <- session.runApp() }()

			waitFor(t, screen, "Console")
			for _, key := range []string{"~", "1", "\r"} {
				if _, err := controller.WriteString(key); err != nil {
					t.Fatal(err)
				}
				time.Sleep(20 * time.Millisecond)
			}
			pid, err := strconv.Atoi(waitForFile(t, pidFile))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

			(<-registered) <- tc.sig

			select {
			case err := <-done:
				var exit *exitError
				if !errors.As(err, &exit) || exit.code != tc.wantCode {
					t.Errorf("runApp() error = %v, want exit code %d", err, tc.wantCode)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("tfui still waits for Console, whose kill never started")
			}
			if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("terraform (pid %d) is still running or was not reaped: %v", pid, err)
			}
		})
	}
}

// A terminal's Ctrl+C already reached terraform when it shares tfui's process
// group. The test signals tfui alone, so what terraform counts is what tfui sent.
func TestInterruptGuard_WhenSignalledWhileAnOrdinaryCommandRuns_ShouldSendNoDuplicateAndNeverKill(t *testing.T) {
	for _, tc := range []struct {
		name            string
		ownProcessGroup bool
		wantInterrupts  string
	}{
		{"shared process group", false, ""},
		{"own process group", true, "INT\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := holdSignals(t, tc.ownProcessGroup)
			dir := t.TempDir()
			// The output overfills the pipe, so started appears only once terraform-exec
			// reads it. A cancel before that makes it return an error that panics.
			binary := fakeTerraform(t, dir, `[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; exit 0; }
: > interrupts
trap 'echo INT >> interrupts' INT
head -c 200000 /dev/zero
: > started
while [ ! -e release ]; do sleep 0.02; done
: > finished`)
			svc := tfexec.NewExecService(dir, binary, terraform.NewServiceCache())
			guard, shutdown := startInterruptGuard(svc, io.Discard, func() {})
			defer shutdown()
			ended := make(chan struct{})
			guard.Watch(func() { close(ended) })
			refreshed := make(chan struct{})
			go func() {
				defer close(refreshed)
				_ = svc.Refresh(context.Background())
			}()
			waitForFile(t, filepath.Join(dir, "started"))

			(<-registered) <- syscall.SIGINT
			awaitInterrupt(t, ended, "the run to end")
			finished := make(chan os.Signal, 1)
			go func() {
				sig, _ := guard.Finish()
				finished <- sig
			}()

			select {
			case <-finished:
				t.Error("tfui did not wait for terraform")
			case <-time.After(4 * shortConsoleGrace):
			}
			if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if sig := awaitInterrupt(t, finished, "Finish"); sig != syscall.SIGINT {
				t.Errorf("Finish() signal = %v, want SIGINT", sig)
			}
			awaitInterrupt(t, refreshed, "Refresh to return")
			if _, err := os.Stat(filepath.Join(dir, "finished")); err != nil {
				t.Errorf("terraform was killed before it finished: %v", err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "interrupts"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.wantInterrupts {
				t.Errorf("terraform received %q from tfui, want %q", got, tc.wantInterrupts)
			}
		})
	}
}
