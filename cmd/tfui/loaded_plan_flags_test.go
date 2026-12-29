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
func recordPlanTape(t *testing.T, cfg config.Config, plan, tape string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "keys.tape")
	if err := os.WriteFile(path, []byte(tape), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	cfg.PreloadedData = plan != ""
	session := &Session{
		cfg:          cfg,
		sources:      PreseedSources{Plan: plan},
		macro:        MacroSpec{TapeURI: path},
		effects:      Effects{Stdout: &out, Stderr: &errOut},
		silentStderr: true,
	}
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

func TestPlanCommand_GivenALoadedPlan_ShouldRecordNoFlagThatItIgnores(t *testing.T) {
	for _, tc := range []struct{ name, tape string }{
		{"auto-apply", "wait ready\nkey A\nwait ready\n"},
		{"replan", "wait ready\nkey ctrl+r\nwait ready\nkey A\nwait ready\n"},
		{"mode key", "wait ready\nkey c\nkey d\nwait ready\nkey ctrl+r\nwait ready\n"},
	} {
		for _, flag := range []string{"--destroy", "--refresh-only", "--refresh=false", "--replace=a.b"} {
			t.Run(tc.name+"/"+flag, func(t *testing.T) {
				stdout, _, err := recordPlanTape(t, config.Config{Dir: t.TempDir()}, loadedPlanFixture(t), tc.tape, flag)

				if err != nil || !strings.Contains(stdout, " plan -out=") {
					t.Fatalf("error %v, commands:\n%s", err, stdout)
				}
				for _, ignored := range []string{"-destroy", "-refresh", "-replace"} {
					if strings.Contains(stdout, ignored) {
						t.Errorf("recorded %s for a plan that ignores it:\n%s", ignored, stdout)
					}
				}
			})
		}
	}
}

// Without the target, the recorded apply would cover more than the user asked for.
func TestPlanCommand_GivenALoadedPlanAndATarget_ShouldRecordIt(t *testing.T) {
	stdout, _, err := recordPlanTape(t, config.Config{Dir: t.TempDir()}, loadedPlanFixture(t), "wait ready\nkey A\nwait ready\n", "--destroy", "--target=a.b")

	if plan, _, _ := strings.Cut(stdout, "\n"); err != nil || !strings.HasSuffix(plan, ".tfplan -target=a.b") {
		t.Errorf("error %v, commands:\n%s", err, stdout)
	}
}

func TestPlanCommand_GivenALoadedPlanAndBothRefreshFlags_ShouldIgnoreThem(t *testing.T) {
	if _, _, err := recordPlanTape(t, config.Config{Dir: t.TempDir()}, loadedPlanFixture(t), "wait ready\n", "--refresh-only", "--refresh=false"); err != nil {
		t.Errorf("error = %v, want the loaded plan", err)
	}
	if _, _, err := recordPlanTape(t, config.Config{Dir: t.TempDir()}, "", "wait ready\n", "--refresh-only", "--refresh=false"); err == nil {
		t.Error("no error without a loaded plan")
	}
}

func TestPlanCommand_GivenADestroyInTheEnvironment_ShouldRecordNoCommand(t *testing.T) {
	for name, keys := range map[string]string{"auto-apply": "key A\n", "normal from the mode key": "key c\nkey n\n"} {
		for source, plan := range map[string]string{"no plan": "", "loaded plan": loadedPlanFixture(t)} {
			t.Run(name+"/"+source, func(t *testing.T) {
				t.Setenv("TF_CLI_ARGS_plan", "-destroy")

				stdout, _, err := recordPlanTape(t, config.Config{Dir: t.TempDir()}, plan, "wait ready\n"+keys+"wait ready\nassert view TF_CLI_ARGS_plan holds -destroy\n")

				if err == nil || !strings.HasPrefix(err.Error(), "TF_CLI_ARGS_plan holds -destroy") || stdout != "" {
					t.Errorf("error %v; a shell with that variable would destroy with:\n%s", err, stdout)
				}
			})
		}
	}
}
