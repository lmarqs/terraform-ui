package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
)

// recordPlanTape plays tape in `tfui plan` with args and returns the printed commands.
func recordPlanTape(t *testing.T, plan, tape string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return recordPlan(t, func(*Session) {}, plan, tape, args...)
}

// recordPlan is recordPlanTape in a session that change can turn into another kind of run.
func recordPlan(t *testing.T, change func(*Session), plan, tape string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "keys.tape")
	if err := os.WriteFile(path, []byte(tape), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	session := &Session{
		cfg:          config.Config{Dir: t.TempDir(), PreloadedData: plan != ""},
		sources:      PreseedSources{Plan: plan},
		macro:        MacroSpec{TapeURI: path},
		effects:      Effects{Stdout: &out, Stderr: &errOut},
		silentStderr: true,
	}
	change(session)
	c := buildPlanCommand(session)
	c.SetArgs(args)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	err = c.Execute()
	return out.String(), errOut.String(), err
}

func loadedPlanFixture(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "tests", "fixtures", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// Commands with the flag and commands without it both make another plan than the loaded
// one on the screen.
func TestPlanCommand_GivenALoadedPlanAndAModeFlag_ShouldRefuseToRecord(t *testing.T) {
	for mode, record := range map[string]func(*Session){
		"macro":   func(*Session) {},
		"dry run": func(s *Session) { s.macro, s.dryRun = MacroSpec{}, true },
	} {
		for _, tc := range []struct {
			args []string
			name string
		}{
			{[]string{"--refresh=false"}, "-refresh"},
			{[]string{"--refresh"}, "-refresh"},
			{[]string{"--replace=a.b"}, "-replace"},
			{[]string{"--replace=a.b", "--target=a.b"}, "-replace"},
		} {
			t.Run(mode+"/"+strings.Join(tc.args, " "), func(t *testing.T) {
				stdout, stderr, err := recordPlan(t, record, loadedPlanFixture(t), "wait ready\nkey A\nwait ready\n", tc.args...)

				code, message := exitStatus(err)
				if want := "Error: cannot record " + tc.name + " with -plan: tfui cannot tell whether the loaded plan was made with it\n"; code != 1 || message != want {
					t.Errorf("exit %d with %q, want 1 with %q", code, message, want)
				}
				if stdout != "" || stderr != "" {
					t.Errorf("stdout %q, stderr %q; want neither", stdout, stderr)
				}
			})
		}
	}
}

func TestPlanCommand_GivenALoadedPlanAndModeFlags_WhenNothingIsRecorded_ShouldIgnoreThem(t *testing.T) {
	live := func(s *Session) { s.macro = MacroSpec{} }

	stdout, _, err := recordPlan(t, live, loadedPlanFixture(t), "", "--refresh=false", "--replace=a.b")

	if code, message := exitStatus(err); code != 2 || !strings.Contains(stdout, "\nPlan: ") {
		t.Errorf("exit %d with %q, want the loaded plan:\n%s", code, message, stdout)
	}
}

// Without the target, the recorded apply would cover more than the user asked for.
func TestPlanCommand_GivenALoadedPlanAndATarget_ShouldRecordIt(t *testing.T) {
	stdout, _, err := recordPlanTape(t, loadedPlanFixture(t), "wait ready\nkey A\nwait ready\n", "--target=a.b")

	if plan, _, _ := strings.Cut(stdout, "\n"); err != nil || !strings.HasSuffix(plan, ".tfplan -target=a.b") {
		t.Errorf("error %v, commands:\n%s", err, stdout)
	}
}
