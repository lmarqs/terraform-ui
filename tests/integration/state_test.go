//go:build integration

package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stateList runs terraform state list in the given directory.
func stateList(t *testing.T, dir string) []string {
	t.Helper()
	cmd := exec.Command("terraform", "state", "list")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("terraform state list failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func TestState_Rm_RemovesResource(t *testing.T) {
	dir := copyFixture(t, "state-ops")

	// Verify both resources exist initially
	resources := stateList(t, dir)
	if len(resources) != 2 {
		t.Fatalf("expected 2 resources initially, got %d: %v", len(resources), resources)
	}

	// Remove one
	_, stderr, err := runTfui("state", "rm", "local_file.one", "-project", dir)
	if err != nil {
		t.Fatalf("state rm failed: %v\nstderr: %s", err, stderr)
	}

	// Verify only one remains
	resources = stateList(t, dir)
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource after rm, got %d: %v", len(resources), resources)
	}
	if resources[0] != "local_file.two" {
		t.Errorf("expected remaining resource to be 'local_file.two', got %q", resources[0])
	}
}

func TestState_Mv_RenamesResource(t *testing.T) {
	dir := copyFixture(t, "state-ops")

	// Move/rename
	_, stderr, err := runTfui("state", "mv", "local_file.one", "local_file.renamed", "-project", dir)
	if err != nil {
		t.Fatalf("state mv failed: %v\nstderr: %s", err, stderr)
	}

	// Verify renamed
	resources := stateList(t, dir)
	found := false
	for _, r := range resources {
		if r == "local_file.renamed" {
			found = true
		}
		if r == "local_file.one" {
			t.Error("old address 'local_file.one' still exists after mv")
		}
	}
	if !found {
		t.Errorf("expected 'local_file.renamed' in state, got: %v", resources)
	}
}

func TestState_Taint_MarksForRecreation(t *testing.T) {
	dir := copyFixture(t, "state-ops")

	// Taint
	_, stderr, err := runTfui("state", "taint", "local_file.one", "-project", dir)
	if err != nil {
		t.Fatalf("state taint failed: %v\nstderr: %s", err, stderr)
	}

	// Verify: subsequent plan should show replace action
	result := runPlanAgentInDir(t, dir)
	foundReplace := false
	for _, rc := range result.ResourceChanges {
		if strings.Contains(rc.Address, "local_file.one") {
			actions := joinActions(rc.Change.Actions)
			if actions == "delete,create" || actions == "create,delete" {
				foundReplace = true
			}
		}
	}
	if !foundReplace {
		t.Errorf("expected tainted resource to show replace in plan, got resource_changes: %v", result.ResourceChanges)
	}
}

func TestState_Untaint_RemovesMark(t *testing.T) {
	dir := copyFixture(t, "state-ops")

	// Taint then untaint
	_, _, err := runTfui("state", "taint", "local_file.one", "-project", dir)
	if err != nil {
		t.Fatalf("taint failed: %v", err)
	}
	_, stderr, err := runTfui("state", "untaint", "local_file.one", "-project", dir)
	if err != nil {
		t.Fatalf("untaint failed: %v\nstderr: %s", err, stderr)
	}

	// Verify: plan should show no changes (resource is current)
	result := runPlanAgentInDir(t, dir)
	s := summarize(result)
	if s.add != 0 || s.change != 0 || s.destroy != 0 || s.replace != 0 {
		t.Errorf("expected no changes after untaint, got: add=%d change=%d destroy=%d replace=%d",
			s.add, s.change, s.destroy, s.replace)
	}
}

func TestState_Rm_InvalidAddress_Errors(t *testing.T) {
	dir := copyFixture(t, "state-ops")

	_, _, err := runTfui("state", "rm", "nonexistent.resource", "-project", dir)
	if err == nil {
		t.Error("expected error for state rm of nonexistent address, got nil")
	}
}

func TestState_GivenAVerb_ShouldAnswerAsTerraformDoes(t *testing.T) {
	for _, args := range [][]string{
		{"list"}, {"list", "-id=x", "local_file.one"}, {"show", "local_file.one"}, {"pull"}, {"identities", "-json"},
		{"rm", "local_file.one", "nonexistent.resource"}, {"rm", "-dry-run", "local_file.one", "local_file.two"}, {"rm"}, {"bogus"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			dir, other := copyFixture(t, "state-ops"), copyFixture(t, "state-ops")
			var stdout, stderr strings.Builder
			terraform := exec.Command("terraform", append([]string{"state"}, args...)...)
			terraform.Dir, terraform.Stdout, terraform.Stderr = other, &stdout, &stderr
			_ = terraform.Run()

			gotStdout, gotStderr, err := runTfui(append([]string{"-project", dir, "state"}, args...)...)

			if code := terraform.ProcessState.ExitCode(); code == 0 && err != nil || code != 0 && !isExitCode(err, code) {
				t.Errorf("error = %v, want exit code %d", err, code)
			}
			if gotStdout != stdout.String() || gotStderr != stderr.String() {
				t.Errorf("stdout %q stderr %q, want %q and %q", gotStdout, gotStderr, stdout.String(), stderr.String())
			}
			assertStateEquals(t, dir, stateList(t, other))
		})
	}
}

func TestState_GivenAStateFileBehindTheVerb_ShouldChangeTheFileAlone(t *testing.T) {
	for _, flag := range [][]string{{"-state=old.tfstate"}, {"-state", "old.tfstate"}} {
		t.Run(strings.Join(flag, " "), func(t *testing.T) {
			dir := copyFixture(t, "state-ops")
			document, err := os.ReadFile(filepath.Join(dir, "terraform.tfstate"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "old.tfstate"), document, 0o600); err != nil {
				t.Fatal(err)
			}

			_, stderr, err := runTfui(slices.Concat([]string{"state", "rm"}, flag, []string{"local_file.one", "-project", dir})...)

			if err != nil {
				t.Fatalf("state rm failed: %v\nstderr: %s", err, stderr)
			}
			if left, code := terraformIn(t, dir, "state", "list", "-state=old.tfstate"); code != 0 || left != "local_file.two\n" {
				t.Errorf("the file holds %q, exit %d, want local_file.two alone", left, code)
			}
			assertStateEquals(t, dir, []string{"local_file.one", "local_file.two"})
		})
	}
}

func TestState_GivenASensitiveInput_ShouldNotShowIt(t *testing.T) {
	dir := t.TempDir()
	writeMain(t, dir, `resource "terraform_data" "s" {
  triggers_replace = sensitive("hunter2")
}
`)
	initInDir(t, dir)
	applyInDir(t, dir)
	document, code := terraformIn(t, dir, "show", "-json")
	if code != 0 {
		t.Fatalf("terraform show -json = %d, want 0", code)
	}
	if !strings.Contains(document, "hunter2") {
		t.Fatal("setup: want the sensitive value in the state document")
	}

	work := t.TempDir()
	stateFile := filepath.Join(work, "state.json")
	tapeFile := filepath.Join(work, "state.tape")
	screen := filepath.Join(work, "screen.txt")
	tape := strings.Join([]string{
		"resize 160 50",
		"wait view terraform_data.s",
		"key enter",
		"wait view triggers_replace",
		"screenshot " + screen,
	}, "\n") + "\n"
	for path, content := range map[string]string{stateFile: document, tapeFile: tape} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	if _, stderr, err := runTfui("state", "-state", stateFile, "-macro", tapeFile); err != nil {
		t.Fatalf("macro: %v\nstderr: %s", err, stderr)
	}
	shown, err := os.ReadFile(screen)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shown), "(sensitive)") || strings.Contains(string(shown), "hunter2") {
		t.Errorf("screen must show (sensitive) in place of the value:\n%s", shown)
	}
}

// runPlanAgentInDir runs plan in -json mode against the given directory.
func runPlanAgentInDir(t *testing.T, dir string) terraformPlan {
	t.Helper()
	stdout, stderr, err := runTfui("plan", "-project", dir, "-json")
	if err != nil && !isExitCode(err, 2) {
		t.Fatalf("plan -json failed: %v\nstderr: %s", err, stderr)
	}

	var result terraformPlan
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("failed to parse terraform JSON: %v\noutput: %q", err, stdout)
	}
	return result
}
