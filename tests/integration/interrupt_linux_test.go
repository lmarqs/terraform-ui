//go:build integration && linux

package integration

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// slowTerraform is a terraform whose command SLOW logs its interrupts to the file
// signals and ends, with success, only once the file release exists.
const slowTerraform = `#!/bin/sh
cd "$(dirname "$0")"
echo "$*" >> calls
case "$*" in
"$SLOW"*) ;;
"workspace show"*) echo default; exit ;;
"workspace list"*) echo '* default'; exit ;;
*) exit ;;
esac
: > signals
trap 'echo INT >> signals' INT
trap 'echo TERM >> signals' TERM
trap 'echo HUP >> signals' HUP
: > started
while [ ! -e release ]; do sleep 0.02; done
echo default
`

type slowRun struct {
	t      *testing.T
	dir    string
	cmd    *exec.Cmd
	exited chan struct{}
}

// startSlow is startTfui, and returns once its terraform runs the command slow.
func startSlow(t *testing.T, slow string, streams func(*exec.Cmd), args ...string) *slowRun {
	t.Helper()
	r := startTfui(t, slow, streams, args...)
	r.await("terraform to start", func() bool { return r.read("started") != "missing" })
	return r
}

func startTfui(t *testing.T, slow string, streams func(*exec.Cmd), args ...string) *slowRun {
	t.Helper()
	dir := t.TempDir()
	terraform := filepath.Join(dir, "terraform")
	if err := os.WriteFile(terraform, []byte(slowTerraform), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binaryPath, append(args, "-project", dir, "-terraform-bin", terraform)...)
	cmd.Env = append(os.Environ(), "SLOW="+slow, "TERM=screen") // for which tfui does not ask the terminal its colors
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	streams(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := &slowRun{t: t, dir: dir, cmd: cmd, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(r.exited)
	}()
	t.Cleanup(func() {
		r.release()
		_ = cmd.Process.Kill()
		<-r.exited
	})
	return r
}

func (r *slowRun) read(name string) string {
	data, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		return "missing"
	}
	return string(data)
}

func (r *slowRun) await(what string, ok func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func (r *slowRun) signal(sig syscall.Signal) {
	r.t.Helper()
	if err := r.cmd.Process.Signal(sig); err != nil {
		r.t.Fatal(err)
	}
}

func (r *slowRun) release() {
	_ = os.WriteFile(filepath.Join(r.dir, "release"), nil, 0o600)
}

func (r *slowRun) exitCode() int {
	r.t.Helper()
	select {
	case <-r.exited:
	case <-time.After(10 * time.Second):
		r.t.Fatal("tfui did not exit")
	}
	return r.cmd.ProcessState.ExitCode()
}

// assertWaits fails unless tfui interrupted terraform once and is still there.
func (r *slowRun) assertWaits(stderr func() string) {
	r.t.Helper()
	r.await("the note about the wait", func() bool { return strings.Contains(stderr(), "Waiting for terraform to stop") })
	r.await("the interrupt", func() bool { return r.read("signals") != "" })
	select {
	case <-r.exited:
		r.t.Fatal("tfui exited while terraform ran")
	case <-time.After(300 * time.Millisecond):
	}
	if got := r.read("signals"); got != "INT\n" {
		r.t.Errorf("terraform got the signals %q, want one interrupt", got)
	}
}

func TestDirectCommands_GivenASignal_ShouldInterruptTerraformOnceAndWait(t *testing.T) {
	for _, tc := range []struct {
		slow string
		sig  syscall.Signal
		code int
		args []string
	}{
		{"workspace show", syscall.SIGINT, 130, []string{"workspace", "show"}},
		{"workspace list", syscall.SIGINT, 130, []string{"workspace", "list"}},
		{"workspace select", syscall.SIGINT, 130, []string{"workspace", "select", "blue"}},
		{"workspace new", syscall.SIGINT, 130, []string{"workspace", "new", "blue"}},
		{"workspace new", syscall.SIGTERM, 143, []string{"workspace", "new", "blue"}},
		{"workspace new", syscall.SIGHUP, 129, []string{"workspace", "new", "blue"}},
		{"workspace delete", syscall.SIGINT, 130, []string{"workspace", "delete", "blue"}},
		{"force-unlock", syscall.SIGINT, 130, []string{"force-unlock", "-force", "abc"}},
		{"workspace show", syscall.SIGINT, 130, []string{"workspace", "delete", "blue"}}, // reads its settings
	} {
		t.Run(strings.Join(tc.args, " ")+" in "+tc.slow+" "+tc.sig.String(), func(t *testing.T) {
			t.Parallel()
			var stdout, stderr syncBuffer
			r := startSlow(t, tc.slow, func(cmd *exec.Cmd) { cmd.Stdout, cmd.Stderr = &stdout, &stderr }, tc.args...)

			r.signal(tc.sig)
			r.assertWaits(stderr.String)
			r.release()

			if got := r.exitCode(); got != tc.code {
				t.Errorf("exit code %d, want %d", got, tc.code)
			}
			if stdout.String() != "" {
				t.Errorf("stdout = %q, want nothing", stdout.String())
			}
			for _, success := range []string{"Switched", "Created", "Deleted", "removed successfully", "does not say"} {
				if strings.Contains(stderr.String(), success) {
					t.Errorf("stderr says %q:\n%s", success, stderr.String())
				}
			}
			if calls := strings.TrimSpace(r.read("calls")); !strings.HasPrefix(calls[strings.LastIndexByte(calls, '\n')+1:], tc.slow) {
				t.Errorf("terraform started again after the signal:\n%s", calls)
			}
		})
	}
}

func TestDirectCommands_GivenASecondSignal_ShouldExitAtOnce(t *testing.T) {
	var stderr syncBuffer
	r := startSlow(t, "workspace new", func(cmd *exec.Cmd) { cmd.Stderr = &stderr }, "workspace", "new", "blue")

	r.signal(syscall.SIGINT)
	r.assertWaits(stderr.String)
	r.signal(syscall.SIGTERM)

	if got := r.exitCode(); got != 143 {
		t.Errorf("exit code %d, want 143", got)
	}
	if want := "terraform was stopped without finishing\n"; !strings.HasSuffix(stderr.String(), want) {
		t.Errorf("stderr = %q, want it to end in %q", stderr.String(), want)
	}
}

func TestDirectCommands_GivenASignalWhileNobodyReadsTheOutput_ShouldExitWithItsCode(t *testing.T) {
	tape := filepath.Join(t.TempDir(), "tape")
	if err := os.WriteFile(tape, []byte("key q\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		stderr bool
		sig    syscall.Signal
		code   int
		args   []string
	}{
		{"show", false, syscall.SIGHUP, 129, []string{"workspace", "show"}},
		{"list", false, syscall.SIGINT, 130, []string{"workspace", "list"}},
		{"what was done", true, syscall.SIGTERM, 143, []string{"workspace", "select", "blue"}},
		{"recorded commands", false, syscall.SIGINT, 130, []string{"workspace", "select", "blue", "-macro", tape}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full := fullPipe(t)
			r := startTfui(t, "nothing", func(cmd *exec.Cmd) {
				if tc.stderr {
					cmd.Stderr = full
				} else {
					cmd.Stdout = full
				}
			}, tc.args...)
			r.await("tfui to block in its write", r.blocksInAPipe)

			r.signal(tc.sig)

			if got := r.exitCode(); got != tc.code {
				t.Errorf("exit code %d, want %d", got, tc.code)
			}
		})
	}
}

// fullPipe returns the end to write to of a pipe that is full and that nobody reads.
func fullPipe(t *testing.T) *os.File {
	t.Helper()
	var ends [2]int
	if err := syscall.Pipe2(ends[:], syscall.O_CLOEXEC|syscall.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	for size := 4096; size > 0; {
		if _, err := syscall.Write(ends[1], make([]byte, size)); err != nil {
			size /= 2
		}
	}
	if err := syscall.SetNonblock(ends[1], false); err != nil {
		t.Fatal(err)
	}
	reader, writer := os.NewFile(uintptr(ends[0]), "reader"), os.NewFile(uintptr(ends[1]), "writer")
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	return writer
}

func (r *slowRun) blocksInAPipe() bool {
	threads, _ := filepath.Glob(filepath.Join("/proc", strconv.Itoa(r.cmd.Process.Pid), "task", "*", "wchan"))
	for _, path := range threads {
		if function, _ := os.ReadFile(path); strings.Contains(string(function), "pipe_write") {
			return true
		}
	}
	return false
}

func TestForceUnlock_GivenASignalWhileTerraformHasTheTerminal_ShouldReachTerraformOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(r *slowRun, terminal *os.File)
		code int
	}{
		{"Ctrl+C", pressCtrlC, 130},
		{"SIGTERM to tfui alone", func(r *slowRun, _ *os.File) { r.signal(syscall.SIGTERM) }, 143},
		{"SIGHUP to tfui alone", func(r *slowRun, _ *os.File) { r.signal(syscall.SIGHUP) }, 129},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, controller, screen := startSlowInTerminal(t)

			tc.stop(r, controller)
			r.assertWaits(screen.String)
			r.release()

			if got := r.exitCode(); got != tc.code {
				t.Errorf("exit code %d, want %d", got, tc.code)
			}
		})
	}
}

func TestForceUnlock_GivenASecondCtrlC_ShouldExitAtOnce(t *testing.T) {
	r, controller, screen := startSlowInTerminal(t)

	pressCtrlC(r, controller)
	r.assertWaits(screen.String)
	pressCtrlC(r, controller)

	if got := r.exitCode(); got != 130 {
		t.Errorf("exit code %d, want 130", got)
	}
	r.await("the note", func() bool { return strings.Contains(screen.String(), "which may still be running") })
}

func startSlowInTerminal(t *testing.T) (*slowRun, *os.File, *syncBuffer) {
	t.Helper()
	controller, terminal := openTerminal(t)
	screen := &syncBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()
	r := startSlow(t, "force-unlock", func(cmd *exec.Cmd) {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
		cmd.SysProcAttr.Setctty = true
	}, "force-unlock", "abc")
	return r, controller, screen
}

func pressCtrlC(r *slowRun, controller *os.File) {
	if _, err := controller.WriteString("\x03"); err != nil {
		r.t.Fatal(err)
	}
}
