package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// executeCommandLine runs argv through the real command tree. Whether a command got as
// far as its setup is in started: terraform and the TUI come after it.
func executeCommandLine(t *testing.T, argv ...string) (code int, stdout, stderr string, started bool) {
	t.Helper()
	root, session := buildRoot()
	addCommands(root, session)
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		started = true
		return &exitError{code: 0}
	}
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	code, stderr = exitStatus(execute(root, normalizeArgs(argv)))
	return code, out.String(), stderr, started
}

func TestRoot_GivenArgumentsAfterTheSeparator_ShouldFail(t *testing.T) {
	for _, tc := range []struct {
		line string
		want string
	}{
		{"plan -- -foo", "-foo; see tfui plan --help"},
		{"plan -macro x.tape -- -foo", "-foo; see tfui plan --help"},
		{"-dry-run -- -foo", "-foo; see tfui --help"},
		{"-macro x.tape -- -foo", "-foo; see tfui --help"},
		{"-- plan", "plan; see tfui --help"},
		{"plan -- -foo -bar", "-foo; see tfui plan --help"},
		{"plan -- -var=token=hunter2", "-var; see tfui plan --help"},
		{"plan -- token=hunter2", "token; see tfui plan --help"},
		{"plan -- --", "--; see tfui plan --help"},
		{"plan -target -- -- -foo", "-foo; see tfui plan --help"},
		{"apply -var token=hunter2 -- -foo", "-foo; see tfui apply --help"},
		{"taint -- aws_instance.web", "aws_instance.web; see tfui taint --help"},
		{"taint aws_instance.a -- aws_instance.b", "aws_instance.b; see tfui taint --help"},
		{"import a.b -- id", "id; see tfui import --help"},
		{"state rm -- a.b", "a.b; see tfui state --help"},
		{"init -- -foo", "-foo; see tfui init --help"},
		{"workspace -- list", "list; see tfui workspace --help"},
		{"workspace new -- dev", "dev; see tfui workspace new --help"},
		{"version -- -foo", "-foo; see tfui version --help"},
		{"help -- plan", "plan; see tfui help --help"},
		{"plan -h -- -foo", "-foo; see tfui plan --help"},
		{"--help -- -foo", "-foo; see tfui --help"},
		{"completion bash -- x", "x; see tfui completion bash --help"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			code, stdout, stderr, started := executeCommandLine(t, append([]string{"tfui"}, strings.Fields(tc.line)...)...)

			if want := "Error: unexpected argument after --: " + tc.want + "\n"; code != 1 || stderr != want {
				t.Errorf("exit %d with %q, want 1 with %q", code, stderr, want)
			}
			if stdout != "" || started {
				t.Errorf("the command went on: started %v, output %q", started, stdout)
			}
		})
	}
}

func TestRoot_GivenNoArgumentAfterTheSeparator_ShouldRunTheCommand(t *testing.T) {
	for _, line := range []string{"--", "plan --", "taint aws_instance.web --", "plan -target --", "plan -target -- --"} {
		t.Run(line, func(t *testing.T) {
			_, _, stderr, started := executeCommandLine(t, append([]string{"tfui"}, strings.Fields(line)...)...)

			if stderr != "" || !started {
				t.Errorf("started %v with %q, want the command to run", started, stderr)
			}
		})
	}
}

// The check reads the flags before cobra does: a repeatable flag must not get its values twice.
func TestRoot_GivenRepeatableFlagsAndASeparator_ShouldSetThemOnce(t *testing.T) {
	root, session := buildRoot()
	var got []string
	root.PersistentPreRunE = nil
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		got, _ = cmd.Flags().GetStringArray("target")
		return nil
	}
	addCommands(root, session)

	if err := execute(root, normalizeArgs([]string{"tfui", "-target", "a.b", "-target", "c.d", "--"})); err != nil {
		t.Fatal(err)
	}

	if strings.Join(got, " ") != "a.b c.d" {
		t.Errorf("targets = %q, want a.b and c.d once each", got)
	}
}

func TestRoot_GivenAnotherMistakeBeforeTheSeparator_ShouldReportThatOne(t *testing.T) {
	for line, want := range map[string]string{
		"bogus -- -foo":       `unknown command "bogus" for "tfui"`,
		"plan -bogus -- -foo": "unknown flag: --bogus",
	} {
		t.Run(line, func(t *testing.T) {
			code, _, stderr, started := executeCommandLine(t, append([]string{"tfui"}, strings.Fields(line)...)...)

			if code != 1 || !strings.HasPrefix(stderr, "Error: "+want) || started {
				t.Errorf("exit %d with %q, started %v; want 1 with %q", code, stderr, started, want)
			}
		})
	}
}

func TestRoot_GivenACompletionAfterTheSeparator_ShouldAnswerTheShell(t *testing.T) {
	root, session := buildRoot()
	addCommands(root, session)
	root.PersistentPreRunE = nil
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	err := execute(root, []string{"tfui", cobra.ShellCompRequestCmd, "plan", "--", ""})

	if err != nil || !strings.Contains(out.String(), "Completion ended with directive") {
		t.Errorf("error %v and output %q, want a completion", err, out.String())
	}
}
