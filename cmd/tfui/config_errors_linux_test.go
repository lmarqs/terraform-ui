//go:build linux

package main

import (
	"bytes"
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

// captureProcessStdout collects what the run writes to os.Stdout itself, as the
// workspace and force-unlock commands do.
func captureProcessStdout(t *testing.T) (read func() string) {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = old
		file.Close()
	})
	return func() string {
		data, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestRoot_GivenConfigNobodyReads_ShouldStopBeforeTerraform(t *testing.T) {
	inDefaults := func(block string) string { return "defaults {\n" + block + "}\n" }
	targets := "  plugin \"plan\" {\n    targets = [\"module.vpc\"]\n  }\n"
	targetsError := "3: plugin \"plan\" no longer has a \"targets\" option\n\n" +
		"hint: remove it and use -target or pins; a run with neither covers every resource"
	misspelt := inDefaults("  plugin \"risk\" {\n    threshhold = \"high\"\n  }\n")
	misspeltError := "3: plugin \"risk\" has no option \"threshhold\"\n\nhint: plugin \"risk\" reads enabled, threshold"
	apply := []string{"apply", "--auto-approve"}
	for _, tc := range []struct {
		name     string
		args     []string
		config   string
		want     string // the error after the path of tfui.hcl
		terminal bool   // without the rejection, the run starts a TUI
	}{
		{name: "plan targets, the TUI", config: inDefaults(targets), want: targetsError, terminal: true},
		{name: "plan targets, plan --ci", args: []string{"plan", "--ci"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, plan --json", args: []string{"plan", "--json"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, apply", args: []string{"apply"}, config: inDefaults(targets), want: targetsError, terminal: true},
		{name: "plan targets, apply --auto-approve", args: apply, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets outside defaults", args: apply, config: "\n" + targets, want: targetsError},
		{name: "plan targets, risk --ci", args: []string{"risk", "--ci"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, state --ci", args: []string{"state", "--ci"}, config: inDefaults(targets), want: targetsError},

		{name: "plugin outside defaults", args: apply, config: "plugin \"risk\" {\n  threshold = \"high\"\n}\n", want: "1: block \"plugin\" is not read here\n\nhint: move it into defaults { plugin \"risk\" { ... } }"},

		{name: "misspelt option", args: apply, config: misspelt, want: misspeltError},
		{name: "misspelt option, the TUI", config: misspelt, want: misspeltError, terminal: true},
		{name: "misspelt option, plan --ci", args: []string{"plan", "--ci"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, risk --ci", args: []string{"risk", "--ci"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, workspace show", args: []string{"workspace", "show"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, force-unlock --force", args: []string{"force-unlock", "--force", "x"}, config: misspelt, want: misspeltError},
		{
			name: "misspelt option of a disabled plugin", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    enabled = false\n    threshhold = \"high\"\n  }\n"),
			want:   strings.Replace(misspeltError, "3:", "4:", 1),
		},
		{
			name: "option of a plugin that reads none", args: apply,
			config: inDefaults("  plugin \"state\" {\n    sort = \"name\"\n  }\n"),
			want:   "3: plugin \"state\" has no option \"sort\"\n\nhint: plugin \"state\" reads only enabled",
		},
		{
			name: "option tfui sets itself", args: apply,
			config: inDefaults("  plugin \"version\" {\n    tfui_version = \"9.9.9\"\n  }\n"),
			want:   "3: plugin \"version\" has no option \"tfui_version\"\n\nhint: plugin \"version\" reads only enabled",
		},
		{
			name: "unknown plugin", args: apply,
			config: inDefaults("  plugin \"rsk\" {\n    threshold = \"high\"\n  }\n"),
			want: "2: no plugin is called \"rsk\"\n\nhint: plugins are apply, blastradius, chdir, console, context, " +
				"forceunlock, import, init, output, phantom, plan, risk, state, taint, untaint, validate, version, workspace",
		},
		{
			name: "invalid threshold", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    threshold = \"hgih\"\n  }\n"),
			want: "3: plugin \"risk\" rejects option \"threshold\"\n\n" +
				"hint: risk setting threshold must be off, none, low, medium, high or critical",
		},
		{
			name: "threshold as a list", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    threshold = [\"high\"]\n  }\n"),
			want: "3: plugin \"risk\" rejects option \"threshold\"\n\n" +
				"hint: risk setting threshold must be off, none, low, medium, high or critical",
		},
		{
			name: "risk level", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    level = \"high\"\n  }\n"),
			want:   "3: plugin \"risk\" rejects option \"level\"\n\nhint: risk setting level is unsupported; use threshold",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			path := writeProjectConfig(t, s, tc.config)
			root, session, _ := buildRoot()
			root.AddCommand(buildPlanCommand(session), buildApplyCommand(session), buildRiskCommand(session), buildStateCommand(session),
				buildWorkspaceCommand(&session.cfg), buildForceUnlockCommand(&session.cfg))
			root.SetArgs(append([]string{"--project", s.dir, "--terraform-bin", s.bin}, tc.args...))
			var stdout, stderr bytes.Buffer
			session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
			var controller *os.File
			screen := &lockedBuffer{}
			processStdout := func() string { return "" }
			if tc.terminal {
				controller, session.effects.Stderr, screen = useTerminal(t)
			} else {
				processStdout = captureProcessStdout(t)
			}

			done := make(chan error, 1)
			go func() { done <- root.Execute() }()
			err := waitForExit(t, done, controller, screen)

			code, message := exitStatus(err)
			want := "Error: " + path + ":" + tc.want + "\n"
			if code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if got := stdout.String() + processStdout(); got != "" {
				t.Errorf("stdout = %q, want none", got)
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
