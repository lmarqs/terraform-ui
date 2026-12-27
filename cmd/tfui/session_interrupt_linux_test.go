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
	"github.com/lmarqs/terraform-ui/pkg/sdk"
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

// namesWorkspace answers what tfui asks before it runs anything else.
const namesWorkspace = `case "$1" in
  version) echo '{"terraform_version":"1.14.0"}'; exit ;;
  workspace) echo default; exit ;;
esac
`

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

// consoleIgnoringInterrupts is a fake terraform that only answers console, with
// an evaluation that only a kill ends. It writes its process ID to the file pid.
const consoleIgnoringInterrupts = namesWorkspace + `[ "$1" = console ] || exit 1
trap '' INT
echo $$ > pid.tmp && mv pid.tmp pid
exec sleep 30`

// evaluateInConsole runs the TUI on a terminal, starts an evaluation in Console
// and returns once terraform runs, with its process ID.
func evaluateInConsole(t *testing.T, dir, binary string, stderr io.Writer) (<-chan error, int) {
	t.Helper()
	controller, terminal := openPTY(t)
	screen := &lockedBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()
	stdout := os.Stdout
	os.Stdout = terminal
	t.Cleanup(func() { os.Stdout = stdout })
	cfg := config.Config{Dir: dir}
	cfg.Terraform.Bin = binary
	session := &Session{cfg: cfg, effects: Effects{Stdin: terminal, Stdout: io.Discard, Stderr: stderr}}
	done := make(chan error, 1)
	go func() { done <- session.runApp() }()

	waitFor(t, screen, "Press a key")
	for _, key := range []string{"~", "1", "\r"} {
		if _, err := controller.WriteString(key); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	pid, err := strconv.Atoi(waitForFile(t, filepath.Join(dir, "pid")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return done, pid
}

func TestRunApp_WhenSignalledTwiceWhileConsoleIgnoresTheInterrupt_ShouldKillItBeforeExiting(t *testing.T) {
	for _, tc := range []struct {
		name            string
		second          os.Signal
		ownProcessGroup bool
		wantCode        int
	}{
		{"SIGINT, shared process group", syscall.SIGINT, false, 130},
		{"SIGTERM, shared process group", syscall.SIGTERM, false, 143},
		{"SIGINT, own process group", syscall.SIGINT, true, 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := holdSignals(t, tc.ownProcessGroup)
			tfexec.ConsoleGrace = time.Minute // only the forced exit can end the evaluation
			exit := exitProcess
			t.Cleanup(func() { exitProcess = exit })
			exited := make(chan int, 1)
			exitProcess = func(code int) { exited <- code }
			dir := t.TempDir()
			stderr := &lockedBuffer{}
			done, pid := evaluateInConsole(t, dir, fakeTerraform(t, dir, consoleIgnoringInterrupts), stderr)
			signals := <-registered

			signals <- syscall.SIGINT
			waitFor(t, stderr, "Waiting for terraform to stop")
			signals <- tc.second

			select {
			case code := <-exited:
				if code != tc.wantCode {
					t.Errorf("exit code = %d, want %d", code, tc.wantCode)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the second signal did not end tfui")
			}
			select {
			case <-done: // Console returned, so its process was reaped
			case <-time.After(5 * time.Second):
				t.Fatal("terraform console outlived the forced exit, holding the state lock")
			}
			if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("terraform (pid %d) is still running or was not reaped: %v", pid, err)
			}
			if !strings.Contains(stderr.String(), forcedExitNote) {
				t.Errorf("stderr = %q, want %q", stderr.String(), forcedExitNote)
			}
		})
	}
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
		{"SIGHUP, shared process group", syscall.SIGHUP, false, 129},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := holdSignals(t, tc.ownProcessGroup)
			dir := t.TempDir()
			binary := fakeTerraform(t, dir, consoleIgnoringInterrupts)
			done, pid := evaluateInConsole(t, dir, binary, io.Discard)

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
// group; a SIGHUP sent to tfui did not. The test signals tfui alone, so what terraform counts is what tfui sent.
func TestInterruptGuard_WhenSignalledWhileAnOrdinaryCommandRuns_ShouldSendNoDuplicateAndNeverKill(t *testing.T) {
	for _, tc := range []struct {
		name            string
		sig             os.Signal
		ownProcessGroup bool
		wantInterrupts  string
	}{
		{"SIGINT, shared process group", syscall.SIGINT, false, ""},
		{"SIGINT, own process group", syscall.SIGINT, true, "INT\n"},
		{"SIGHUP, shared process group", syscall.SIGHUP, false, "INT\n"},
		{"SIGHUP, own process group", syscall.SIGHUP, true, "INT\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registered := holdSignals(t, tc.ownProcessGroup)
			dir := t.TempDir()
			binary := fakeTerraform(t, dir, `[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; exit 0; }
: > interrupts
trap 'echo INT >> interrupts' INT
: > started
while [ ! -e release ]; do sleep 0.02; done
: > finished`)
			svc := tfexec.NewExecService(dir, binary, terraform.NewServiceCache())
			guard, shutdown := startInterruptGuard(svc, io.Discard, func() {})
			defer shutdown()
			ended := make(chan struct{})
			guard.Watch(func() { close(ended) })
			initialized := make(chan struct{})
			go func() {
				defer close(initialized)
				_ = svc.Init(context.Background(), sdk.InitOptions{})
			}()
			waitForFile(t, filepath.Join(dir, "started"))

			signals := <-registered
			signals <- tc.sig
			if tc.sig == syscall.SIGHUP {
				signals <- tc.sig // a closed terminal sends several
			}
			awaitInterrupt(t, ended, "the run to end")
			finished := make(chan os.Signal, 1)
			go func() {
				sig, _ := guard.Finish(false)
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
			if sig := awaitInterrupt(t, finished, "Finish"); sig != tc.sig {
				t.Errorf("Finish() signal = %v, want %v", sig, tc.sig)
			}
			awaitInterrupt(t, initialized, "Init to return")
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

func TestRoot_GivenASignalWhileTheWorkspaceIsRead_ShouldExitWithItsCode(t *testing.T) {
	for _, sig := range []struct {
		signal os.Signal
		code   int
	}{{syscall.SIGINT, 130}, {syscall.SIGTERM, 143}, {syscall.SIGHUP, 129}} {
		for _, run := range []struct {
			name     string
			args     []string
			terminal bool
		}{
			{"apply --ci", []string{"apply", "--ci", "--auto-approve"}, false},
			{"apply --json", []string{"apply", "--ci", "--json", "--auto-approve"}, false},
			{"apply", []string{"apply", "--auto-approve"}, true},
			{"the TUI", nil, true},
		} {
			t.Run(sig.signal.String()+"/"+run.name, func(t *testing.T) {
				registered := holdSignals(t, true)
				s := newSeededApply(t, sessionPlanJSON)
				reading := filepath.Join(s.dir, "reading")
				script := "#!/bin/sh\necho \"$@\" >> '" + s.ran + "'\n" +
					"case \"$1\" in version) echo '{\"terraform_version\":\"1.14.0\"}' ;; workspace) : > '" + reading + "'; exec sleep 30 ;; esac\n"
				if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
				go func() {
					signals := <-registered
					for {
						if _, err := os.Stat(reading); err == nil {
							signals <- sig.signal
							return
						}
						time.Sleep(5 * time.Millisecond)
					}
				}()

				code, message, stdout, _ := runRoot(t, s, run.terminal, run.args...)

				if code != sig.code || strings.Contains(message, "Error") || stdout != "" {
					t.Errorf("exit %d, message %q, stdout %q; want exit %d alone", code, message, stdout, sig.code)
				}
				if calls := s.calls(t); strings.Contains(calls, "apply") {
					t.Errorf("terraform ran %q", calls)
				}
			})
		}
	}
}
