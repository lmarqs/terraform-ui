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

func TestTfui_GivenTFWorkspace_ShouldWorkInThatWorkspaceWithItsSettings(t *testing.T) {
	t.Setenv("TF_WORKSPACE", "")
	dir := t.TempDir()
	for name, content := range map[string]string{
		"main.tf":  "variable \"size\" {}\nresource \"terraform_data\" \"a\" {\n  input = var.size\n}\noutput \"size\" {\n  value = var.size\n}\n",
		"tfui.hcl": "workspace \"prod\" {\n  var \"size\" {\n    value = \"large\"\n  }\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initInDir(t, dir)
	for _, args := range [][]string{{"workspace", "new", "prod"}, {"workspace", "select", "default"}} {
		cmd := exec.Command("terraform", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("terraform %v: %v\n%s", args, err, out)
		}
	}

	for _, step := range []struct {
		args       []string
		wantStdout string
	}{
		{[]string{"workspace", "show"}, "prod"},
		{[]string{"apply", "-auto-approve", "-ci"}, ""},
		{[]string{"output", "-json"}, `"large"`},
		{[]string{"plan", "-ci"}, "0 to add, 0 to change, 0 to destroy"},
	} {
		stdout, stderr, err := runTfuiEnv([]string{"TF_WORKSPACE=prod"}, append(step.args, "-project", dir)...)
		if err != nil || !strings.Contains(stdout, step.wantStdout) {
			t.Fatalf("tfui %v: %v\nstdout: %q, want %q\nstderr: %q", step.args, err, stdout, step.wantStdout, stderr)
		}
	}

	for workspace, want := range map[string]string{"prod": "terraform_data.a", "default": ""} {
		if got := workspaceResources(t, dir, workspace); got != want {
			t.Errorf("workspace %s holds %q, want %q", workspace, got, want)
		}
	}
}
