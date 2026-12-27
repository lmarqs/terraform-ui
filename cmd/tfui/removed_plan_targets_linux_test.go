//go:build linux

package main

import (
	"bytes"
	"cmp"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeProjectConfig(t *testing.T, s seededApply, content string) string {
	t.Helper()
	path := filepath.Join(s.dir, "tfui.hcl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// useTerminal makes a pseudo-terminal the process's stdin, stdout and stderr
// and clears the variables that select a headless run, so that a TUI can start.
func useTerminal(t *testing.T) (controller, terminal *os.File, screen *lockedBuffer) {
	t.Helper()
	controller, terminal = openPTY(t)
	screen = &lockedBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()
	replaceStdin(t, terminal)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = terminal, terminal
	t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr })
	for _, name := range []string{"CI", "CLAUDECODE", "AI_AGENT"} {
		t.Setenv(name, "")
	}
	return controller, terminal, screen
}

func TestRoot_GivenConfigWithPlanTargets_ShouldStopBeforeTerraform(t *testing.T) {
	inDefaults := "defaults {\n  plugin \"plan\" {\n    targets = [\"module.vpc\"]\n  }\n}\n"
	outsideDefaults := "\nplugin \"plan\" {\n  targets = [\"module.vpc\"]\n}\n"
	for _, tc := range []struct {
		name     string
		args     []string
		config   string // sets targets on line 3; inDefaults when empty
		terminal bool   // without the rejection, the run starts a TUI
	}{
		{name: "the TUI", terminal: true},
		{name: "plan --ci", args: []string{"plan", "--ci"}},
		{name: "plan --json", args: []string{"plan", "--json"}},
		{name: "apply", args: []string{"apply"}, terminal: true},
		{name: "apply --auto-approve", args: []string{"apply", "--auto-approve"}},
		{name: "apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json"}},
		{name: "apply --auto-approve, outside defaults", args: []string{"apply", "--auto-approve"}, config: outsideDefaults},
		{name: "risk --ci", args: []string{"risk", "--ci"}},
		{name: "state --ci", args: []string{"state", "--ci"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			path := writeProjectConfig(t, s, cmp.Or(tc.config, inDefaults))
			root, session, _ := buildRoot()
			root.AddCommand(buildPlanCommand(session), buildApplyCommand(session), buildRiskCommand(session), buildStateCommand(session))
			root.SetArgs(append([]string{"--project", s.dir, "--terraform-bin", s.bin}, tc.args...))
			var stdout, stderr bytes.Buffer
			session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
			var controller *os.File
			screen := &lockedBuffer{}
			if tc.terminal {
				controller, session.effects.Stderr, screen = useTerminal(t)
			}

			done := make(chan error, 1)
			go func() { done <- root.Execute() }()
			err := waitForExit(t, done, controller, screen)

			code, message := exitStatus(err)
			want := "Error: " + path + ":3: plugin \"plan\" no longer has a \"targets\" option\n\n" +
				"hint: remove it and use -target or pins; a run with neither covers every resource\n"
			if code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want none", stdout.String())
			}
			if drawn := screen.String(); drawn != "" {
				t.Errorf("a TUI started and drew %d bytes on the terminal", len(drawn))
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

// waitForExit returns the run's error. A TUI that draws on screen is ended with
// ctrl+c, typed on controller.
func waitForExit(t *testing.T, done <-chan error, controller *os.File, screen *lockedBuffer) error {
	t.Helper()
	timeout := time.After(30 * time.Second)
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	quit := false
	for {
		select {
		case err := <-done:
			return err
		case <-timeout:
			t.Fatalf("tfui did not exit; the terminal shows %q", screen.String())
		case <-poll.C:
			if !quit && strings.Contains(screen.String(), "terraform") {
				quit = true
				if _, err := controller.WriteString(keyCtrlC); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestApplyCommand_GivenAutoApprove_ShouldPassExactlyTheTargetFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{name: "no --target"},
		{name: "--target", args: []string{"--target", "aws_instance.web"}, want: []string{"-target=aws_instance.web"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			writeProjectConfig(t, s, "defaults {\n  plugin \"plan\" {}\n}\n")

			code, message, _ := runSeededApplyCLI(t, s, append([]string{"--auto-approve"}, tc.args...)...)

			calls := s.calls(t)
			if code != 0 || !strings.Contains("\n"+calls, "\napply ") {
				t.Fatalf("exit %d message %q terraform calls %q, want an apply", code, message, calls)
			}
			var got []string
			for _, arg := range strings.Fields(calls) {
				if strings.Contains(arg, "-target") {
					got = append(got, arg)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("terraform calls = %q, want exactly the target flags %q", calls, tc.want)
			}
		})
	}
}
