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
			{[]string{"--destroy"}, "-destroy"},
			{[]string{"--refresh-only"}, "-refresh-only"},
			{[]string{"--refresh=false"}, "-refresh"},
			{[]string{"--refresh"}, "-refresh"},
			{[]string{"--replace=a.b"}, "-replace"},
			{[]string{"--refresh-only", "--refresh=false"}, "-refresh-only"},
			{[]string{"--destroy", "--target=a.b"}, "-destroy"},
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

func TestPlanCommand_GivenALoadedPlanAndAModeFlagThatIsOff_ShouldRecord(t *testing.T) {
	stdout, _, err := recordPlanTape(t, loadedPlanFixture(t), "wait ready\n", "--destroy=false", "--refresh-only=false")

	if err != nil || !strings.Contains(stdout, " plan -out=") {
		t.Errorf("error %v, commands:\n%s", err, stdout)
	}
}

func TestPlanCommand_GivenALoadedPlanAndModeFlags_WhenNothingIsRecorded_ShouldIgnoreThem(t *testing.T) {
	live := func(s *Session) { s.macro = MacroSpec{} }

	stdout, _, err := recordPlan(t, live, loadedPlanFixture(t), "", "--destroy", "--refresh-only", "--refresh=false", "--replace=a.b")

	if code, message := exitStatus(err); code != 2 || !strings.Contains(stdout, "\nPlan: ") {
		t.Errorf("exit %d with %q, want the loaded plan:\n%s", code, message, stdout)
	}
}

func TestPlanCommand_GivenALoadedPlan_WhenTheModeKeyIsPressed_ShouldRecordNoMode(t *testing.T) {
	stdout, _, err := recordPlanTape(t, loadedPlanFixture(t), "wait ready\nkey c\nkey d\nwait ready\nkey ctrl+r\nwait ready\n")

	if err != nil || !strings.Contains(stdout, " plan -out=") || strings.Contains(stdout, "-destroy") {
		t.Errorf("error %v, commands:\n%s", err, stdout)
	}
}

// Without the target, the recorded apply would cover more than the user asked for.
func TestPlanCommand_GivenALoadedPlanAndATarget_ShouldRecordIt(t *testing.T) {
	stdout, _, err := recordPlanTape(t, loadedPlanFixture(t), "wait ready\nkey A\nwait ready\n", "--target=a.b")

	if plan, _, _ := strings.Cut(stdout, "\n"); err != nil || !strings.HasSuffix(plan, ".tfplan -target=a.b") {
		t.Errorf("error %v, commands:\n%s", err, stdout)
	}
}

func TestPlanCommand_GivenBothRefreshFlags_ShouldRefuseThem(t *testing.T) {
	if _, _, err := recordPlanTape(t, "", "wait ready\n", "--refresh-only", "--refresh=false"); err == nil || !strings.HasPrefix(err.Error(), "incompatible refresh options") {
		t.Errorf("error = %v, want the one about the two flags", err)
	}
}

func TestPlanCommand_GivenADestroyInTheEnvironment_ShouldRecordNoCommand(t *testing.T) {
	for name, keys := range map[string]string{"auto-apply": "key A\n", "normal from the mode key": "key c\nkey n\n"} {
		for source, plan := range map[string]string{"no plan": "", "loaded plan": loadedPlanFixture(t)} {
			t.Run(name+"/"+source, func(t *testing.T) {
				t.Setenv("TF_CLI_ARGS_plan", "-destroy")

				stdout, _, err := recordPlanTape(t, plan, "wait ready\n"+keys+"wait ready\nassert view TF_CLI_ARGS_plan holds -destroy\n")

				if err == nil || !strings.HasPrefix(err.Error(), "TF_CLI_ARGS_plan holds -destroy") || stdout != "" {
					t.Errorf("error %v; a shell with that variable would destroy with:\n%s", err, stdout)
				}
			})
		}
	}
}
