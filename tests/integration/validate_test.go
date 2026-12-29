//go:build integration

package integration

import (
	"os/exec"
	"testing"
)

func TestValidate_JSON_GivenAnInvalidConfiguration_MatchesTerraform(t *testing.T) {
	dir := copyFixture(t, "broken")
	terraform := exec.Command("terraform", "validate", "-json")
	terraform.Dir = dir
	want, err := terraform.Output()
	if !isExitCode(err, 1) || len(want) == 0 {
		t.Fatalf("terraform validate = %q, %v, want JSON and exit 1", want, err)
	}

	stdout, stderr, err := runTfui("validate", "-json", "-project", dir)

	if !isExitCode(err, 1) {
		t.Errorf("tfui validate: %v, want exit 1\n%s", err, stderr)
	}
	if stdout != string(want) {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}
