//go:build integration && linux

package integration

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"
)

func TestPlan_GivenATargetAndATaint_ShouldReplanAndApplyOnlyTheTarget(t *testing.T) {
	dir := copyFixture(t, "replan-targeted")
	applyInDir(t, dir)
	vars := []byte("alpha = \"new\"\nbeta = \"new\"\n")
	if err := os.WriteFile(filepath.Join(dir, "terraform.tfvars"), vars, 0o644); err != nil {
		t.Fatal(err)
	}

	tui := startTUI(t, "plan", "-project", dir, "-target", "terraform_data.alpha")

	// The actions bar is the last thing a plan draws, so the rest of it is there too.
	first := tui.await("~ terraform_data.alpha", "auto-apply")
	assertTargetedToAlpha(t, "first plan", first)

	tui.press("t")
	tui.await("terraform_data.alpha?")
	tui.press("y")
	tui.await("Tainted terraform_data.alpha")

	tui.press("\x1b")
	// Only a plan made after the taint replaces alpha.
	replanned := tui.await("-/+ terraform_data.alpha", "auto-apply")
	assertTargetedToAlpha(t, "replan", replanned)

	tui.press("a")
	confirmation := tui.await("[y]es")
	assertTargetedToAlpha(t, "apply confirmation", confirmation)
	// The confirmation names no updated resource: only its counts would show beta.
	if !strings.Contains(confirmation, "Plan: 1 to add, 1 to destroy [targeted]") {
		t.Errorf("apply confirmation counts more than alpha's replacement:\n%s", confirmation)
	}
	tui.press("y")
	tui.await("Apply complete.")
	assertInput(t, dir, "terraform_data.alpha", "new")
	assertInput(t, dir, "terraform_data.beta", "old")

	// beta still has its change, so only a targeted replan finds nothing to do.
	tui.press("\x1b")
	after := tui.await("No changes to the targeted resources.")
	if strings.Contains(after, "terraform_data.beta") {
		t.Errorf("replan after the apply shows terraform_data.beta:\n%s", after)
	}
	tui.quit()
}

func TestPlan_GivenOutAndATaint_ShouldReplanToTheFileAndApplyIt(t *testing.T) {
	dir := copyFixture(t, "replan-targeted")
	applyInDir(t, dir)

	tui := startTUI(t, "plan", "-project", dir, "-var", "alpha=typed", "-out=mine.tfplan", "--", "-compact-warnings")
	tui.await("~ terraform_data.alpha", "auto-apply")
	planFile := filepath.Join(dir, "mine.tfplan")
	first, err := os.ReadFile(planFile)
	if err != nil {
		t.Fatal(err)
	}

	tui.press("t")
	tui.await("terraform_data.alpha?")
	tui.press("y")
	tui.await("Tainted terraform_data.alpha")
	tui.press("\x1b")
	tui.await("-/+ terraform_data.alpha", "auto-apply")
	if second, err := os.ReadFile(planFile); err != nil || bytes.Equal(first, second) {
		t.Errorf("the replan did not write the file again: %v", err)
	}

	tui.press("a")
	tui.await("[y]es")
	tui.press("y")
	tui.await("Apply complete.")
	assertInput(t, dir, "terraform_data.alpha", "typed")
	tui.press("\x1b")
	tui.await("Infrastructure is up-to-date")
	tui.quit()
	assertFileExists(t, planFile)
}

func TestPlan_GivenDestroyAndATarget_WhenApplied_ShouldDestroyOnlyTheTarget(t *testing.T) {
	dir := copyFixture(t, "replan-targeted")
	applyInDir(t, dir)

	tui := startTUI(t, "plan", "-project", dir, "-destroy", "-target", "terraform_data.alpha")
	tui.await("- terraform_data.alpha", "Plan: 1 to destroy [targeted] [destroy]", "auto-apply")

	tui.press("a")
	tui.await("Plan: 1 to destroy [targeted] [destroy]", "[y]es")
	tui.press("y")
	tui.await("Apply complete.")
	assertStateEquals(t, dir, []string{"terraform_data.beta"})

	// Without -destroy, the replan would create alpha again.
	tui.press("\x1b")
	tui.await("No changes to the targeted resources. Other resources may have changes. [destroy]")
	tui.quit()
}

func TestPlan_GivenDestroy_WhenEverythingIsDestroyed_ShouldNotCallTheInfrastructureUpToDate(t *testing.T) {
	dir := copyFixture(t, "replan-targeted")
	applyInDir(t, dir)
	tui := startTUI(t, "plan", "-project", dir, "-destroy")
	tui.await("Plan: 2 to destroy [destroy]", "auto-apply")
	tui.press("a")
	tui.await("[y]es")
	tui.press("y")
	tui.await("Apply complete.")

	tui.press("\x1b")

	if shown := tui.await("No changes. [destroy]", "auto-apply"); strings.Contains(shown, "up-to-date") {
		t.Errorf("an empty destroy says up-to-date:\n%s", shown)
	}
	tui.quit()
}

func assertTargetedToAlpha(t *testing.T, step, shown string) {
	t.Helper()
	if !strings.Contains(shown, "[targeted]") {
		t.Errorf("%s is not marked [targeted]:\n%s", step, shown)
	}
	if strings.Contains(shown, "terraform_data.beta") {
		t.Errorf("%s shows terraform_data.beta:\n%s", step, shown)
	}
}

func assertInput(t *testing.T, dir, address, want string) {
	t.Helper()
	cmd := exec.Command("terraform", "state", "show", "-no-color", address)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("terraform state show %s: %v\n%s", address, err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "input" {
			if fields[2] != strconv.Quote(want) {
				t.Errorf("%s input = %s, want %q", address, fields[2], want)
			}
			return
		}
	}
	t.Errorf("%s has no input in state:\n%s", address, out)
}

// tuiSession is the built binary running on a pseudo-terminal.
type tuiSession struct {
	t          *testing.T
	controller *os.File
	screen     *syncBuffer
	exited     chan struct{}
	exitErr    error
	mark       int // where the output written after the latest key starts
}

func startTUI(t *testing.T, args ...string) *tuiSession {
	t.Helper()
	controller, terminal := openTerminal(t)
	screen := &syncBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binaryPath, args...)
	// An empty value turns CI and agent detection off.
	cmd.Env = append(os.Environ(), "CI=", "CLAUDECODE=", "AI_AGENT=", "TERM=xterm-256color")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting tfui: %v", err)
	}

	s := &tuiSession{t: t, controller: controller, screen: screen, exited: make(chan struct{})}
	go func() {
		s.exitErr = cmd.Wait()
		close(s.exited)
	}()
	t.Cleanup(func() { s.stop(cmd.Process) })
	return s
}

func (s *tuiSession) stop(tfui *os.Process) {
	_ = tfui.Signal(syscall.SIGTERM)
	select {
	case <-s.exited:
	case <-time.After(10 * time.Second):
		_ = tfui.Kill()
		<-s.exited
	}
	s.killSession(tfui.Pid)
}

// terraform has its own process group, but Setsid keeps it in tfui's session.
func (s *tuiSession) killSession(sid int) {
	deadline := time.Now().Add(10 * time.Second)
	for left := sessionProcesses(sid); len(left) > 0; left = sessionProcesses(sid) {
		if time.Now().After(deadline) {
			s.t.Errorf("processes of tfui's session still running: %v", left)
			return
		}
		for _, pid := range left {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sessionProcesses(sid int) []int {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	var pids []int
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// After the command name, which may hold spaces: state ppid pgrp session.
		fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
		if fields[0] == "Z" || fields[3] != strconv.Itoa(sid) {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path))); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// openTerminal returns both ends of a pseudo-terminal wide and tall enough to
// show the whole plan.
func openTerminal(t *testing.T) (controller, terminal *os.File) {
	t.Helper()
	controller, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("opening a pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	fd := int(controller.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	terminal, err = os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = terminal.Close() })
	if err := unix.IoctlSetWinsize(int(terminal.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: 120}); err != nil {
		t.Fatal(err)
	}
	return controller, terminal
}

func (s *tuiSession) press(key string) {
	s.t.Helper()
	s.mark = len(s.screen.String())
	if _, err := s.controller.WriteString(key); err != nil {
		s.t.Fatal(err)
	}
}

// await waits until everything in texts was drawn after the latest key, and
// returns that output without its escape sequences.
func (s *tuiSession) await(texts ...string) string {
	s.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		exited := false
		select {
		case <-s.exited:
			exited = true
			time.Sleep(100 * time.Millisecond) // for the last output to be read
		default:
		}
		shown := ansi.Strip(s.screen.String()[s.mark:])
		missing := ""
		for _, text := range texts {
			if !strings.Contains(shown, text) {
				missing = text
			}
		}
		if missing == "" {
			return shown
		}
		if exited {
			s.t.Fatalf("tfui exited (%v) without showing %q; since the latest key:\n%s", s.exitErr, missing, shown)
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("terminal never showed %q; since the latest key:\n%s", missing, shown)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *tuiSession) quit() {
	s.t.Helper()
	s.press("\x03")
	select {
	case <-s.exited:
		if s.exitErr != nil {
			s.t.Fatalf("tfui exited with %v", s.exitErr)
		}
	case <-time.After(10 * time.Second):
		s.t.Fatal("tfui did not exit after ctrl+c")
	}
}

// syncBuffer lets the test read what the terminal shows while the program writes it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
