//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// workspaceResources lists the state of one workspace with terraform itself.
func workspaceResources(t *testing.T, dir, workspace string) string {
	t.Helper()
	cmd := exec.Command("terraform", "state", "list")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TF_WORKSPACE="+workspace)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if isExitCode(err, 1) && strings.Contains(stderr.String(), "No state file was found!") {
			return ""
		}
		t.Fatalf("terraform state list in workspace %s: %v\n%s", workspace, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func TestApply_GivenTFWorkspace_ShouldChangeNoState(t *testing.T) {
	t.Setenv("TF_WORKSPACE", "")
	dir := t.TempDir()
	config := []byte(`resource "terraform_data" "a" {}` + "\n")
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	initInDir(t, dir)
	for _, args := range [][]string{{"workspace", "new", "prod"}, {"workspace", "select", "default"}} {
		cmd := exec.Command("terraform", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("terraform %v: %v\n%s", args, err, out)
		}
	}
	apply := []string{"apply", "-project", dir, "-auto-approve", "-ci"}

	_, stderr, err := runTfuiEnv([]string{"TF_WORKSPACE=prod"}, apply...)

	if !isExitCode(err, 1) || !strings.Contains(stderr, "TF_WORKSPACE") {
		t.Errorf("apply with TF_WORKSPACE=prod: err = %v, stderr = %q, want exit 1 naming TF_WORKSPACE", err, stderr)
	}
	for _, workspace := range []string{"default", "prod"} {
		if got := workspaceResources(t, dir, workspace); got != "" {
			t.Errorf("workspace %s holds %q, want no resource", workspace, got)
		}
	}

	_, stderr, err = runTfuiEnv([]string{"TF_WORKSPACE="}, apply...)

	if err != nil {
		t.Fatalf("apply with TF_WORKSPACE empty: %v\nstderr: %s", err, stderr)
	}
	if got := workspaceResources(t, dir, "default"); got != "terraform_data.a" {
		t.Errorf("workspace default holds %q, want terraform_data.a", got)
	}
	if got := workspaceResources(t, dir, "prod"); got != "" {
		t.Errorf("workspace prod holds %q, want no resource", got)
	}
}
