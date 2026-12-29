//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyCommand_GivenAPlanFile_ShouldGiveItToTerraformAsTyped(t *testing.T) {
	const run = "apply -no-color -input=false "
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"alone", []string{"prod.tfplan"}, run + "prod.tfplan"},
		{"headless", []string{"-ci", "../plans/prod.tfplan"}, run + "../plans/prod.tfplan"},
		{"flags around it", []string{"-lock-timeout", "5s", "prod.tfplan", "-target=a.b", "-auto-approve"},
			run + "-lock-timeout=5s -target=a.b -auto-approve=true prod.tfplan"},
		{"arguments after --", []string{"prod.tfplan", "-compact-warnings", "--", "-new"}, run + "-compact-warnings=true -new prod.tfplan"},
		{"beside a loaded plan", []string{"prod.tfplan", "-plan", "plan.json"}, run + "prod.tfplan"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			t.Chdir(s.dir)
			file := filepath.Join(s.dir, "prod.tfplan")
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}

			code, message, _ := runSeededApplyCLI(t, s, tc.args...)

			if code != 0 {
				t.Errorf("exit %d message %q, want 0", code, message)
			}
			assertOneApply(t, s, tc.want)
			if strings.Contains("\n"+s.calls(t), "\nplan ") {
				t.Errorf("terraform calls %q, want no plan", s.calls(t))
			}
			if _, err := os.Stat(file); err != nil {
				t.Errorf("the plan file is gone: %v", err)
			}
		})
	}
}

func TestApplyCommand_GivenAPlanFileOnATerminal_ShouldApplyItWithoutAsking(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	r := startTUI(t, s, "apply", "prod.tfplan")
	waitFor(t, r.screen, "Apply complete")
	r.quit()

	assertOneApply(t, s, "apply -no-color -input=false prod.tfplan")
	if strings.Contains(r.screen.String(), "Are you sure") {
		t.Error("the terminal showed a question")
	}
}

func TestApplyCommand_GivenAPlanFileAndAMacro_ShouldRecordItsApply(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	writeProjectConfig(t, s, "defaults {\n  parallelism = 3\n}\n")

	code, message, stdout := runSeededApplyCLI(t, s, "prod.tfplan", "-macro", writeTempTape(t, "wait view Apply complete\n"))

	if want := s.bin + " -chdir=" + s.dir + " apply -parallelism=3 prod.tfplan\n"; code != 0 || stdout != want {
		t.Errorf("exit %d message %q recorded %q, want %q", code, message, stdout, want)
	}
}

func TestApplyCommand_GivenTwoPlanFiles_ShouldFailWithoutTerraform(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)

	code, message, _ := runSeededApplyCLI(t, s, "one.tfplan", "two.tfplan")

	if code != 1 || !strings.Contains(message, "accepts at most 1 arg(s), received 2") || s.calls(t) != "" {
		t.Errorf("exit %d message %q terraform calls %q, want the error of the arguments", code, message, s.calls(t))
	}
}
