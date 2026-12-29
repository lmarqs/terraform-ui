//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The loaded refresh-only plan only records an output, while a normal plan of the same
// directory destroys terraform_data.b.
func TestLoadedRefreshOnlyPlan_WhenItsRecordedCommandsRun_ShouldDestroyNothing(t *testing.T) {
	const kept = `resource "terraform_data" "a" {}
`
	dir := changedDir(t, kept+`resource "terraform_data" "b" {}
`, kept+`output "note" { value = "x" }
`)
	terraformIn(t, dir, "plan", "-refresh-only", "-out=refresh.tfplan")
	shown, code := terraformIn(t, dir, "show", "-json", "refresh.tfplan")
	if code != 0 {
		t.Fatalf("setup: terraform show exits %d", code)
	}
	plan, tape := filepath.Join(dir, "refresh.json"), filepath.Join(dir, "a.tape")
	for path, content := range map[string]string{plan: shown, tape: "wait ready\nkey A\nwait ready\n"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	stdout, stderr, err := runTfui("-project", dir, "plan", "-plan", plan, "-refresh-only", "-macro", tape)

	if !isExitCode(err, 1) || stdout != "" || !strings.Contains(stderr, "cannot record -refresh-only with -plan") {
		t.Errorf("error %v, stdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	shell := exec.Command("sh")
	shell.Dir, shell.Stdin = dir, strings.NewReader(stdout)
	if out, err := shell.CombinedOutput(); err != nil {
		t.Errorf("the recorded commands failed: %v\n%s", err, out)
	}
	assertStateEquals(t, dir, []string{"terraform_data.a", "terraform_data.b"})
}
