//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/spf13/cobra"
)

// buildFullRoot is the root command with every subcommand main adds.
func buildFullRoot() (*cobra.Command, *Session) {
	root, session, _ := buildRoot()
	root.AddCommand(
		buildPlanCommand(session),
		buildRiskCommand(session),
		buildApplyCommand(session),
		buildStateCommand(session),
		buildTaintCommand(session),
		buildUntaintCommand(session),
		buildImportCommand(session),
		buildInitCommand(session),
		buildValidateCommand(session),
		buildOutputCommand(session),
		buildVersionCommand(session),
		buildWorkspaceCommand(&session.cfg),
		buildForceUnlockCommand(&session.cfg),
		buildScaffoldCommand(session),
	)
	return root, session
}

// captureStdout sends the process's stdout to a file, for the commands that
// print there directly, and returns a reader of what was written.
func captureStdout(t *testing.T) func() string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = old
		_ = file.Close()
	})
	return func() string {
		data, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestRoot_GivenTFWorkspace_ShouldExit1BeforeTerraform(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		seeded   bool // adds -plan with the seeded plan
		terminal bool // without the refusal, the run draws a TUI or a prompt
	}{
		{name: "the TUI", terminal: true},
		{name: "the TUI with -plan", seeded: true, terminal: true},
		{name: "plan --ci", args: []string{"plan", "--ci"}},
		{name: "plan", args: []string{"plan"}, terminal: true},
		{name: "apply --auto-approve --ci", args: []string{"apply", "--auto-approve", "--ci"}},
		{name: "risk --ci --plan", args: []string{"risk", "--ci"}, seeded: true},
		{name: "state --ci", args: []string{"state", "--ci"}},
		{name: "taint", args: []string{"taint", "terraform_data.a"}},
		{name: "untaint", args: []string{"untaint", "terraform_data.a"}},
		{name: "import", args: []string{"import", "terraform_data.a", "id"}},
		{name: "init --ci", args: []string{"init", "--ci"}},
		{name: "validate --ci", args: []string{"validate", "--ci"}},
		{name: "validate --json", args: []string{"validate", "--json"}},
		{name: "output --json", args: []string{"output", "--json"}},
		{name: "version --ci", args: []string{"version", "--ci"}},
		{name: "version --json", args: []string{"version", "--json"}},
		{name: "workspace show", args: []string{"workspace", "show"}},
		{name: "workspace list", args: []string{"workspace", "list"}},
		{name: "workspace select", args: []string{"workspace", "select", "dev"}},
		{name: "workspace new", args: []string{"workspace", "new", "dev"}},
		{name: "workspace delete", args: []string{"workspace", "delete", "dev"}},
		{name: "force-unlock", args: []string{"force-unlock", "lock-id"}, terminal: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TF_WORKSPACE", "prod")
			s := newSeededApply(t, sessionPlanJSON)
			args := append([]string{"--project", s.dir, "--terraform-bin", s.bin}, tc.args...)
			if tc.seeded {
				args = append(args, "--plan", s.plan)
			}
			root, session := buildFullRoot()
			root.SetArgs(args)
			processStdout := captureStdout(t)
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
			refusal := tfexec.CheckEnv()
			if refusal == nil {
				t.Fatal("CheckEnv() = nil with TF_WORKSPACE set")
			}
			if want := "Error: " + refusal.Error() + "\n"; code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if got := stdout.String() + processStdout(); got != "" {
				t.Errorf("stdout = %q, want none", got)
			}
			if drawn := screen.String(); drawn != "" {
				t.Errorf("the run drew on the terminal: %q", drawn)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestRoot_GivenTFWorkspaceAndAnOpenStdin_ShouldExit1WithoutReadingToTheEnd(t *testing.T) {
	for _, flag := range []string{"--plan", "--state"} {
		t.Run(flag, func(t *testing.T) {
			t.Setenv("TF_WORKSPACE", "prod")
			s := newSeededApply(t, sessionPlanJSON)
			stdin, producer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _, _ = producer.Close(), stdin.Close() })
			if _, err := producer.WriteString(sessionPlanJSON); err != nil {
				t.Fatal(err)
			}
			replaceStdin(t, stdin)
			root, session := buildFullRoot()
			session.effects = Effects{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
			root.SetArgs([]string{"risk", "--ci", "--project", s.dir, "--terraform-bin", s.bin, flag, "-"})

			done := make(chan error, 1)
			go func() { done <- root.Execute() }()
			select {
			case err = <-done:
			case <-time.After(10 * time.Second):
				_ = producer.Close()
				<-done
				t.Fatal("tfui waited for the end of stdin")
			}

			code, message := exitStatus(err)
			if want := "Error: " + tfexec.CheckEnv().Error() + "\n"; code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestRoot_GivenTFWorkspaceAndNoTerraform_ShouldRun(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     func(t *testing.T, s seededApply) []string
		want     string // on stdout
		terminal bool   // the run draws a TUI, which ctrl+c ends
	}{
		{
			name: "a -macro run",
			args: func(t *testing.T, s seededApply) []string {
				tape := writeTempTape(t, "wait view Apply complete\n")
				return []string{"apply", "--auto-approve", "--plan", s.plan, "--macro", tape}
			},
			want: " apply -auto-approve\n",
		},
		{
			name:     "a -dry-run",
			args:     func(*testing.T, seededApply) []string { return []string{"--dry-run"} },
			terminal: true,
		},
		{
			name: "scaffold --yes",
			args: func(*testing.T, seededApply) []string { return []string{"scaffold", "--yes"} },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TF_WORKSPACE", "prod")
			s := newSeededApply(t, sessionPlanJSON)
			root, session := buildFullRoot()
			root.SetArgs(append([]string{"--project", s.dir, "--terraform-bin", s.bin}, tc.args(t, s)...))
			processStdout := captureStdout(t)
			var stdout, stderr bytes.Buffer
			session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
			var controller *os.File
			screen := &lockedBuffer{}
			if tc.terminal {
				controller, session.effects.Stderr, screen = useTerminal(t)
			}

			done := make(chan error, 1)
			go func() { done <- root.Execute() }()
			if tc.terminal {
				waitFor(t, screen, "Plan")
				if _, err := controller.WriteString(keyCtrlC); err != nil {
					t.Fatal(err)
				}
			}
			err := waitForExit(t, done, controller, screen)

			if code, message := exitStatus(err); code != 0 {
				t.Errorf("exit %d message %q, want exit 0", code, message)
			}
			if got := stdout.String() + processStdout(); !strings.Contains(got, tc.want) {
				t.Errorf("stdout = %q, want it to contain %q", got, tc.want)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}
