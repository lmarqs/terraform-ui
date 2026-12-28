//go:build linux

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/spf13/cobra"
)

const (
	keyCtrlC = "\x03"
	keyEsc   = "\x1b"
)

// closingTerminal is the TUI's stderr. BubbleTea leaves the alternate screen
// once its event loop has ended and before Run returns, so closed runs where no
// message is processed any more and tfui has not yet looked at the run.
type closingTerminal struct {
	*os.File
	closed func()
}

func (c *closingTerminal) Write(p []byte) (int, error) {
	n, err := c.File.Write(p)
	if bytes.Contains(p, []byte("\x1b[?1049l")) {
		c.closed()
	}
	return n, err
}

// WriteString keeps io.WriteString from reaching the embedded file directly.
func (c *closingTerminal) WriteString(s string) (int, error) { return c.Write([]byte(s)) }

type keyPress struct {
	after string // the text on the screen to wait for
	key   string
}

// standaloneRun is a command on a pseudo-terminal whose fake terraform blocks in
// the subcommand blocked, then fails. Without one, every subcommand answers at once.
type standaloneRun struct {
	command func(*Session) *cobra.Command
	args    []string
	json    bool
	state   bool // terraform show answers with a state, not a plan
	blocked string
	before  []keyPress // pressed before terraform blocks
	quit    keyPress
	// overLog presses ctrl+c over the log of the blocked terraform, which records
	// the interrupt and runs on. An empty quit.after then quits at the question;
	// otherwise terraform ends and quit leaves its result.
	overLog bool
	failure string // on the stderr of the blocked terraform; "Error: terraform failed" when empty
}

func quitStandalone(t *testing.T, r standaloneRun) (code int, stdout, stderr string) {
	t.Helper()
	shown := "plan.json"
	if r.state {
		shown = "state.json"
	}
	shown, err := filepath.Abs(filepath.Join("..", "..", "tests", "fixtures", shown))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	trap, linger := "", ""
	if r.overLog {
		trap = "trap 'echo >> interrupts' INT\n"
		linger = "  sleep 0.2\n" // for the trap to record a late second interrupt
	}
	failure := r.failure
	if failure == "" {
		failure = "Error: terraform failed"
	}
	binary := fakeTerraform(t, dir, trap+`if [ "$1" = "`+r.blocked+`" ]; then
  : > started
  while [ ! -e release ]; do sleep 0.01; done
`+linger+`  echo '`+failure+`' >&2
  exit 1
fi
case "$1" in
  version) echo '{"terraform_version":"1.14.0"}' ;;
  workspace) echo default ;;
  show) cat '`+shown+`' ;;
  plan | taint) ;;
  *) echo 'Error: terraform failed' >&2; exit 1 ;;
esac`)

	controller, terminal := openPTY(t)
	screen := &lockedBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()
	stdin := os.Stdin
	os.Stdin = terminal
	t.Cleanup(func() { os.Stdin = stdin })

	cfg := config.Config{Dir: dir}
	cfg.Terraform.Bin = binary
	var out bytes.Buffer
	errOut := &lockedBuffer{}
	session := &Session{cfg: cfg, jsonStdout: r.json}
	release := func() {
		if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
			t.Error(err)
		}
	}
	session.effects = Effects{Stdout: &out, Stderr: &closingTerminal{File: terminal, closed: func() {
		release()
		deadline := time.Now().Add(time.Minute)
		for session.guard.runs.Running() {
			if time.Now().After(deadline) {
				t.Error("terraform did not end")
				return
			}
			time.Sleep(time.Millisecond)
		}
		session.effects.Stderr = errOut
	}}}

	command := r.command(session)
	command.SetArgs(r.args)
	command.SilenceErrors, command.SilenceUsage = true, true
	done := make(chan error, 1)
	go func() { done <- command.Execute() }()

	press := func(key string) {
		if _, err := controller.WriteString(key); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range r.before {
		waitFor(t, screen, p.after)
		press(p.key)
	}
	if r.blocked != "" {
		waitForFile(t, filepath.Join(dir, "started"))
	} else {
		waitFor(t, screen, r.quit.after)
	}
	if r.overLog {
		press(keyCtrlC)
		waitFor(t, screen, "^c quit")
		waitForFile(t, filepath.Join(dir, "interrupts"))
		if r.quit.after == "" {
			press(keyCtrlC)
			waitFor(t, screen, "Quit tfui?")
		} else {
			release()
			waitFor(t, screen, r.quit.after)
		}
	}
	press(r.quit.key)

	select {
	case err = <-done:
	case <-time.After(time.Minute):
		t.Fatalf("the command did not end after the quit; the terminal shows:\n%q", screen.String())
	}
	var exit *exitError
	switch {
	case errors.As(err, &exit):
		code = exit.code
	case err != nil:
		t.Fatalf("Execute() error = %v", err)
	}
	if r.overLog {
		recorded, err := os.ReadFile(filepath.Join(dir, "interrupts"))
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(recorded, []byte("\n")); n != 1 {
			t.Errorf("terraform got %d interrupts, want 1", n)
		}
	}
	return code, out.String(), errOut.String()
}

func TestStandalone_WhenAQuitDropsTerraformsResult_ShouldWriteNoStdoutAndExit130(t *testing.T) {
	const addr = "aws_instance.web"
	ctrlC := keyPress{key: keyCtrlC}
	for _, tc := range []struct {
		name string
		run  standaloneRun
	}{
		{"validate", standaloneRun{command: buildValidateCommand, blocked: "validate", quit: ctrlC}},
		{"validate with q", standaloneRun{command: buildValidateCommand, blocked: "validate", quit: keyPress{key: "q"}}},
		{"validate -json", standaloneRun{command: buildValidateCommand, json: true, blocked: "validate", quit: ctrlC}},
		{"validate before it starts", standaloneRun{command: buildValidateCommand, blocked: "workspace", quit: ctrlC}},
		{"init", standaloneRun{overLog: true, command: buildInitCommand, args: []string{"--upgrade"}, blocked: "init", quit: ctrlC}},
		{"init before it starts", standaloneRun{command: buildInitCommand, args: []string{"--upgrade"}, blocked: "workspace", quit: ctrlC}},
		{"plan", standaloneRun{overLog: true, command: buildPlanCommand, blocked: "plan", quit: ctrlC}},
		{"output", standaloneRun{command: buildOutputCommand, blocked: "output", quit: ctrlC}},
		{"output with esc", standaloneRun{command: buildOutputCommand, blocked: "output", quit: keyPress{key: keyEsc}}},
		{"state", standaloneRun{command: buildStateCommand, blocked: "show", quit: ctrlC}},
		{"state with esc", standaloneRun{command: buildStateCommand, blocked: "show", quit: keyPress{key: keyEsc}}},
		{"state rm", standaloneRun{command: buildStateCommand, args: []string{"rm", addr}, blocked: "state", quit: ctrlC}},
		{"version", standaloneRun{command: buildVersionCommand, blocked: "version", quit: ctrlC}},
		{"risk", standaloneRun{command: buildRiskCommand, blocked: "plan", quit: ctrlC}},
		{"risk with esc", standaloneRun{command: buildRiskCommand, blocked: "plan", quit: keyPress{key: keyEsc}}},
		{"plan -json with esc", standaloneRun{command: buildPlanCommand, json: true, blocked: "plan", quit: keyPress{key: keyEsc}}},
		{"apply -auto-approve", standaloneRun{overLog: true, command: buildApplyCommand, args: []string{"--auto-approve"}, blocked: "apply", quit: ctrlC}},
		{"apply while it plans", standaloneRun{overLog: true, command: buildApplyCommand, blocked: "plan", quit: ctrlC}},
		{"apply after the review", standaloneRun{overLog: true, command: buildApplyCommand, blocked: "apply",
			before: []keyPress{{addr, "a"}, {"Are you sure", "y"}}, quit: ctrlC}},
		{"taint", standaloneRun{command: buildTaintCommand, args: []string{addr}, blocked: "taint",
			before: []keyPress{{addr, "y"}}, quit: ctrlC}},
		{"untaint", standaloneRun{command: buildUntaintCommand, args: []string{addr}, blocked: "untaint",
			before: []keyPress{{addr, "y"}}, quit: ctrlC}},
		{"import", standaloneRun{command: buildImportCommand, args: []string{addr, "i-1"}, blocked: "import",
			before: []keyPress{{addr, "y"}}, quit: ctrlC}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, _ := quitStandalone(t, tc.run)

			if code != 130 || stdout != "" {
				t.Errorf("exit code = %d, stdout = %q; want 130 and no stdout", code, stdout)
			}
		})
	}
}

func TestStandalone_WhenAQuitDropsNoResult_ShouldKeepTheRunsOwnOutputAndExitCode(t *testing.T) {
	const addr = "aws_instance.web"
	for _, tc := range []struct {
		name       string
		run        standaloneRun
		wantCode   int
		wantStdout string
		anyStdout  bool // the quit can come before or after the reset that empties it
		wantStderr string
	}{
		{name: "a cancelled plan", run: standaloneRun{command: buildPlanCommand, blocked: "plan", overLog: true,
			quit: keyPress{"Error:", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a plan cancelled while it waits for the state lock", run: standaloneRun{command: buildPlanCommand, blocked: "plan", overLog: true,
			failure: "Error: Error acquiring the state lock\n\nLock Info:\n  ID:        9db590f1-b6fe-c5f2-2678-8804f089deba\n  Operation: OperationTypeApply\n",
			quit:    keyPress{"State Lock Detected", "q"}}, wantCode: 1, wantStderr: "Error acquiring the state lock"},
		{name: "a cancelled apply", run: standaloneRun{command: buildApplyCommand, args: []string{"--auto-approve"}, blocked: "apply", overLog: true,
			quit: keyPress{"Apply failed", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a cancelled init", run: standaloneRun{command: buildInitCommand, args: []string{"--upgrade"}, blocked: "init", overLog: true,
			quit: keyPress{"Init failed", keyCtrlC}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a failed validate", run: standaloneRun{command: buildValidateCommand,
			quit: keyPress{"terraform failed", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a failed init", run: standaloneRun{command: buildInitCommand, args: []string{"--upgrade"},
			quit: keyPress{"Init failed", keyCtrlC}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a failed init left through its form", run: standaloneRun{command: buildInitCommand, args: []string{"--upgrade"},
			before: []keyPress{{"Init failed", "q"}}, quit: keyPress{"force-copy", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "init left at its form", run: standaloneRun{command: buildInitCommand,
			quit: keyPress{"force-copy", "q"}}},
		{name: "a failed output", run: standaloneRun{command: buildOutputCommand,
			quit: keyPress{"terraform failed", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a failed output -json", run: standaloneRun{command: buildOutputCommand, json: true,
			quit: keyPress{"terraform failed", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "a plan with changes", run: standaloneRun{command: buildPlanCommand,
			quit: keyPress{addr, "q"}}, wantCode: 2, wantStdout: addr},
		{name: "a failed apply", run: standaloneRun{command: buildApplyCommand, args: []string{"--auto-approve"},
			quit: keyPress{"Apply failed", "q"}}, wantCode: 1, wantStderr: "terraform failed"},
		{name: "state after a taint that resets it", run: standaloneRun{command: buildStateCommand, state: true,
			before: []keyPress{{addr, "t"}, {"Taint " + addr, "y"}}, quit: keyPress{"✓ Tainted", keyCtrlC}}, anyStdout: true},
		{name: "apply left at the review", run: standaloneRun{command: buildApplyCommand,
			quit: keyPress{addr, "q"}}},
		{name: "apply declined", run: standaloneRun{command: buildApplyCommand,
			before: []keyPress{{addr, "a"}}, quit: keyPress{"Are you sure", "n"}}},
		{name: "taint declined", run: standaloneRun{command: buildTaintCommand, args: []string{addr},
			before: []keyPress{{addr, "n"}}, quit: keyPress{"back", keyEsc}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := quitStandalone(t, tc.run)

			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			if !strings.Contains(stdout, tc.wantStdout) || tc.wantStdout == "" && stdout != "" && !tc.anyStdout {
				t.Errorf("stdout = %q, want %q in it", stdout, tc.wantStdout)
			}
			if !strings.Contains(stderr, tc.wantStderr) || tc.wantStderr == "" && stderr != "" {
				t.Errorf("stderr = %q, want %q in it", stderr, tc.wantStderr)
			}
		})
	}
}
