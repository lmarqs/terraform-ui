//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// copyFixture keeps terraform out of tests/fixtures, which every run in the checkout shares.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	src := fixtureDir(name)
	dst := t.TempDir()
	copyDir(t, src, dst)
	initInDir(t, dst)
	return dst
}

// copyFixtureWithoutInit copies a fixture whose root is not a terraform working
// directory (a project root whose members are), so the caller inits the member
// it needs.
func copyFixtureWithoutInit(t *testing.T, name string) string {
	t.Helper()
	dst := t.TempDir()
	copyDir(t, fixtureDir(name), dst)
	return dst
}

// copyDir recursively copies src to dst, skipping .terraform directories.
func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("reading dir %q: %v", src, err)
	}

	for _, e := range entries {
		if e.Name() == ".terraform" {
			continue
		}
		srcPath := filepath.Join(src, e.Name())
		dstPath := filepath.Join(dst, e.Name())

		if e.IsDir() {
			if err := os.MkdirAll(dstPath, 0755); err != nil {
				t.Fatalf("mkdir %s: %v", dstPath, err)
			}
			copyDir(t, srcPath, dstPath)
		} else {
			data, err := os.ReadFile(srcPath)
			if err != nil {
				t.Fatalf("reading %s: %v", srcPath, err)
			}
			if err := os.WriteFile(dstPath, data, 0644); err != nil {
				t.Fatalf("writing %s: %v", dstPath, err)
			}
		}
	}
}

// initInDir runs terraform init in the given directory.
func initInDir(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, ".terraform")); err == nil {
		return
	}
	cmd := exec.Command("terraform", "init", "-input=false")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("terraform init in %s: %v\n%s", dir, err, out)
	}
}

// applyInDir runs terraform apply directly to set up state.
func applyInDir(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("terraform", "apply", "-auto-approve", "-input=false")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("terraform apply in %s: %v\n%s", dir, err, out)
	}
}

// TestApply_PartialFailure_ShouldReportWhatGotApplied covers the retry-safety
// half of the outcome contract: terraform prints no tally when a run fails, so
// without this the caller cannot tell "nothing happened" from "half applied"
// (lmarqs/terraform-ui#54).
func TestApply_PartialFailure_ShouldReportWhatGotApplied(t *testing.T) {
	dir := copyFixture(t, "apply-partial")

	_, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve")
	if err == nil {
		t.Fatalf("expected the apply to fail\nstderr: %s", stderr)
	}
	if !strings.Contains(stderr, "Applied before the failure: 1 added, 0 changed, 0 destroyed.") {
		t.Errorf("expected the partial tally on stderr, got: %q", stderr)
	}
}

func TestApply_CreateFixture_SilentMode(t *testing.T) {
	dir := copyFixture(t, "apply-create")

	_, stderr, err := runTfui("plan", "-project", dir, "-ci")
	if err != nil && !isExitCode(err, 2) {
		t.Fatalf("plan failed: %v\nstderr: %s", err, stderr)
	}

	stdout, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve")
	if err != nil {
		t.Fatalf("apply failed: %v\nstderr: %s\nstdout: %s", err, stderr, stdout)
	}
	// The outcome carries terraform's own tally, so a caller can reconcile the
	// apply against the plan it approved (lmarqs/terraform-ui#54).
	if !strings.Contains(stderr, "Apply complete. Resources: 1 added, 0 changed, 0 destroyed.") {
		t.Errorf("expected the apply tally on stderr, got: %q", stderr)
	}

	resultPath := filepath.Join(dir, "out", "result.txt")
	if _, err := os.Stat(resultPath); err != nil {
		t.Errorf("expected %s to exist after apply, got error: %v", resultPath, err)
	}
}

func TestApply_BrokenFixture_SilentMode(t *testing.T) {
	dir := copyFixture(t, "broken")

	stdout, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve")
	if !isExitCode(err, 1) {
		t.Fatalf("expected exit code 1 for broken fixture, got err=%v\nstdout: %q\nstderr: %q", err, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("expected empty stdout for failed apply, got: %q", stdout)
	}
	if !strings.Contains(stderr, "not been declared") {
		t.Errorf("expected terraform's error on stderr, got: %q", stderr)
	}
}

func TestApply_CreateFixture_AgentMode(t *testing.T) {
	dir := copyFixture(t, "apply-create")

	_, _, err := runTfui("plan", "-project", dir, "-ci")
	if err != nil && !isExitCode(err, 2) {
		t.Fatalf("plan failed: %v", err)
	}

	// Apply does not implement StdoutEmitter. The machine signal that apply succeeded is exit code 0
	// (carried by ExitCoder); the outcome summary goes to stderr.
	// Apply ignores `--json`.
	_, stderr, err := runTfui("apply", "-project", dir, "-json", "-auto-approve")
	if err != nil {
		t.Fatalf("apply -json failed: %v\nstderr: %s", err, stderr)
	}

	resultPath := filepath.Join(dir, "out", "result.txt")
	if _, err := os.Stat(resultPath); err != nil {
		t.Errorf("expected %s to exist after apply (success signal is exit 0 + state mutation), got error: %v", resultPath, err)
	}
}

func TestApply_Targeted_OnlyAppliesTarget(t *testing.T) {
	dir := copyFixture(t, "apply-targeted")

	_, stderr, err := runTfui("plan", "-project", dir, "-ci", "-target", "local_file.alpha")
	if err != nil && !isExitCode(err, 2) {
		t.Fatalf("targeted plan failed: %v\nstderr: %s", err, stderr)
	}

	_, stderr, err = runTfui("apply", "-project", dir, "-ci", "-auto-approve", "-target", "local_file.alpha")
	if err != nil {
		t.Fatalf("apply failed: %v\nstderr: %s", err, stderr)
	}

	if _, err := os.Stat(filepath.Join(dir, "out", "alpha.txt")); err != nil {
		t.Error("expected alpha.txt to exist after targeted apply")
	}

	if _, err := os.Stat(filepath.Join(dir, "out", "beta.txt")); err == nil {
		t.Error("expected beta.txt to NOT exist after targeted apply (only alpha was targeted)")
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "gamma.txt")); err == nil {
		t.Error("expected gamma.txt to NOT exist after targeted apply (only alpha was targeted)")
	}
}

func TestApply_NoChanges_Succeeds(t *testing.T) {
	dir := copyFixture(t, "no-changes")
	applyInDir(t, dir)

	stdout, _, err := runTfui("plan", "-project", dir, "-ci")
	if err != nil {
		t.Fatalf("plan failed: %v", err)
	}

	if !strings.Contains(stdout, "0 to add") {
		t.Fatalf("expected no changes in plan, got: %q", stdout)
	}

	_, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve")
	if err != nil {
		if !strings.Contains(stderr, "no plan") && !strings.Contains(stderr, "plan file") {
			t.Fatalf("unexpected apply error: %v\nstderr: %s", err, stderr)
		}
	}
}

func TestApply_GivenPlanJSONAndAutoApprove_ShouldShowTheErrorOfTerraformAndWriteNoState(t *testing.T) {
	dir := copyFixture(t, "apply-create")
	if _, code := terraformIn(t, dir, "plan", "-input=false", "-out=tfplan"); code != 0 {
		t.Fatalf("terraform plan = %d, want 0", code)
	}
	document, code := terraformIn(t, dir, "show", "-json", "tfplan")
	if code != 0 {
		t.Fatalf("terraform show -json = %d, want 0", code)
	}
	planFile := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(planFile, []byte(document), 0600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve", "-plan", planFile)

	if !isExitCode(err, 1) {
		t.Errorf("err = %v, want exit 1\nstdout: %q\nstderr: %q", err, stdout, stderr)
	}
	if !strings.Contains(stderr, `Failed to load "`+planFile+`" as a plan file`) {
		t.Errorf("stderr = %q, want the error of terraform", stderr)
	}
	assertFileNotExists(t, filepath.Join(dir, "terraform.tfstate"))
}

func TestApply_GivenAPlanFile_ShouldApplyExactlyThatPlanAndKeepTheFile(t *testing.T) {
	dir := copyFixture(t, "apply-create")
	if _, code := terraformIn(t, dir, "plan", "-input=false", "-out=saved.tfplan"); code != 0 {
		t.Fatalf("terraform plan = %d, want 0", code)
	}

	_, stderr, err := runTfui("apply", "-project", dir, "-ci", "saved.tfplan")

	if err != nil || !strings.Contains(stderr, "Apply complete. Resources: ") {
		t.Errorf("err = %v, stderr = %q, want the apply of the file", err, stderr)
	}
	assertFileExists(t, filepath.Join(dir, "terraform.tfstate"))
	assertFileExists(t, filepath.Join(dir, "saved.tfplan"))

	_, stderr, err = runTfui("apply", "-project", dir, "-ci", "saved.tfplan")

	if !isExitCode(err, 1) || !strings.Contains(stderr, "Saved plan is stale") {
		t.Errorf("second apply: err = %v, stderr = %q, want the error of terraform", err, stderr)
	}
}
