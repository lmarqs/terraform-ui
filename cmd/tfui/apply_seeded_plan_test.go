//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (s seededApply) calls(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(s.ran)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// runSeededApplyCLI runs `tfui apply` through the root command. Under go test
// stderr is no terminal, so the run is headless with and without -ci.
func runSeededApplyCLI(t *testing.T, s seededApply, args ...string) (code int, message, stdout string) {
	t.Helper()
	root, session, extraArgs := buildRoot()
	root.AddCommand(buildApplyCommand(session))
	var out, errOut bytes.Buffer
	session.effects = Effects{Stdout: &out, Stderr: &errOut}
	args, *extraArgs = commandLine(root, append([]string{"apply", "--project", s.dir, "--terraform-bin", s.bin}, args...))
	root.SetArgs(args)
	done := make(chan error, 1)
	go func() { done <- root.Execute() }()
	select {
	case err := <-done:
		code, message = exitStatus(err)
		return code, message, out.String()
	case <-time.After(10 * time.Second):
		t.Fatalf("tfui apply %q hung", args)
		return 0, "", ""
	}
}

// applies returns the terraform applies of s.
func applies(t *testing.T, s seededApply) (calls []string) {
	t.Helper()
	for _, call := range strings.Split(s.calls(t), "\n") {
		if strings.HasPrefix(call, "apply ") {
			calls = append(calls, call)
		}
	}
	return calls
}

func assertOneApply(t *testing.T, s seededApply, want string) {
	t.Helper()
	if got := applies(t, s); len(got) != 1 || got[0] != want {
		t.Errorf("terraform calls %q, want one apply %q", s.calls(t), want)
	}
}

func TestApplyCommand_GivenALoadedPlanAndAutoApprove_ShouldGiveTheFileToTerraform(t *testing.T) {
	const clean = `{"format_version":"1.2","resource_changes":[]}`
	for _, tc := range []struct {
		name, plan string
		given      func(s seededApply) string
		file       func(s seededApply) string
	}{
		{"absolute", sessionPlanJSON, func(s seededApply) string { return s.plan }, func(s seededApply) string { return s.plan }},
		{"relative", sessionPlanJSON, func(seededApply) string { return "plan.json" }, func(s seededApply) string { return s.plan }},
		{"file URI", sessionPlanJSON, func(s seededApply) string { return "file://" + s.plan }, func(s seededApply) string { return s.plan }},
		{"stdin", sessionPlanJSON, func(seededApply) string { return "-" }, func(seededApply) string { return "-" }},
		{"failed", failedPlanJSON, func(s seededApply) string { return s.plan }, func(s seededApply) string { return s.plan }},
		{"without changes", clean, func(s seededApply) string { return s.plan }, func(s seededApply) string { return s.plan }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, tc.plan)
			// Terraform runs in a member, another directory than the user's.
			if err := os.Mkdir(filepath.Join(s.dir, "member"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(s.dir)
			stdin, err := os.Open(s.plan)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stdin.Close() })
			replaceStdin(t, stdin)

			code, message, _ := runSeededApplyCLI(t, s, "-auto-approve", "-chdir", "member", "-plan", tc.given(s))

			if code != 0 {
				t.Errorf("exit %d message %q, want terraform's 0", code, message)
			}
			assertOneApply(t, s, "apply -no-color -input=false -auto-approve=true "+tc.file(s))
		})
	}
}

func TestApplyCommand_GivenALoadedPlanOnATerminal_ShouldGiveTheFileToTerraformAfterTheConfirmation(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	r := startTUI(t, s, "apply", "-plan", s.plan)
	waitFor(t, r.screen, "1 to change")

	r.press("a", "Are you sure")
	r.press("y", "Apply complete")
	r.quit()

	assertOneApply(t, s, "apply -no-color -input=false "+s.plan)
}

func TestApplyCommand_GivenALoadedPlanAndNoAutoApprove_WhenHeadless_ShouldNotBeAllowed(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)

	code, message, _ := runSeededApplyCLI(t, s, "-ci", "-plan", s.plan)

	if code != 1 || !strings.Contains(message, "apply not allowed for non-interactive use") {
		t.Errorf("exit %d message %q, want the non-interactive rejection", code, message)
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}

// A shell can run what a macro records, and terraform cannot apply the loaded JSON.
func TestApplyCommand_GivenALoadedPlan_WhenRecording_ShouldRecordTheApplyOfAPlanThatTerraformMakes(t *testing.T) {
	t.Run("reviewed", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)
		tape := writeTempTape(t, "wait view aws_lambda_function.worker\nkey a\nwait view Are you sure\nkey y\nwait view Apply complete\n")

		code, message, stdout := runSeededApplyCLI(t, s, "-plan", s.plan, "-macro", tape)

		prefix := s.bin + " -chdir=" + s.dir + " "
		plan, apply, _ := strings.Cut(stdout, "\n")
		saved, ok := strings.CutPrefix(plan, prefix+"plan -out=")
		if code != 0 || !ok || apply != prefix+"apply "+saved+"\n" {
			t.Errorf("exit %d message %q recorded %q, want the plan and the apply of its file", code, message, stdout)
		}
	})
	t.Run("auto-approve", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)

		code, message, stdout := runSeededApplyCLI(t, s, "-auto-approve", "-plan", s.plan, "-macro", writeTempTape(t, "wait view Apply complete\n"))

		if want := s.bin + " -chdir=" + s.dir + " apply -auto-approve=true\n"; code != 0 || stdout != want {
			t.Errorf("exit %d message %q recorded %q, want %q", code, message, stdout, want)
		}
	})
}

func TestApplyCommand_GivenALoadedPlanThatDoesNotLoad_ShouldKeepTheLoadError(t *testing.T) {
	s := newSeededApply(t, "not a plan")

	code, message, _ := runSeededApplyCLI(t, s, "-auto-approve", "-plan", s.plan)

	if code != 1 || !strings.HasPrefix(message, "Error: loading plan: ") {
		t.Errorf("exit %d message %q, want the load error", code, message)
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}
