//go:build integration

package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginConfig_GivenPlanTargets_ShouldExitBeforeTerraform(t *testing.T) {
	block := "plugin \"plan\" {\n  targets = [\"terraform_data.scoped\"]\n}\n"
	for _, tc := range []struct {
		name            string
		args            []string
		outsideDefaults bool
	}{
		{name: "no command"},
		{name: "plan -ci", args: []string{"plan", "-ci"}},
		{name: "plan -json", args: []string{"plan", "-json"}},
		{name: "apply -auto-approve", args: []string{"apply", "-auto-approve"}},
		{name: "apply -auto-approve, outside defaults", args: []string{"apply", "-auto-approve"}, outsideDefaults: true},
		{name: "risk -ci", args: []string{"risk", "-ci"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := "defaults {\n" + block + "}\n"
			if tc.outsideDefaults {
				config = block
			}
			project := t.TempDir()
			bin := filepath.Join(project, "terraform.sh")
			ran := filepath.Join(project, "ran.log")
			configPath := filepath.Join(project, "tfui.hcl")
			for path, content := range map[string]string{
				bin:                               "#!/bin/sh\necho \"$@\" >> '" + ran + "'\n",
				filepath.Join(project, "main.tf"): "# plan targets\n",
				configPath:                        fmt.Sprintf("terraform {\n  bin = %q\n}\n\n%s", bin, config),
			} {
				if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
					t.Fatal(err)
				}
			}

			stdout, stderr, err := runTfui(append(tc.args, "-project", project)...)

			if !isExitCode(err, 1) {
				t.Errorf("tfui ended with %v, want exit code 1", err)
			}
			for _, want := range []string{configPath, `"targets"`, "-target", "pins"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want %q in it", stderr, want)
				}
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if calls, err := os.ReadFile(ran); !os.IsNotExist(err) {
				t.Errorf("terraform ran: %q (read error %v)", calls, err)
			}
		})
	}
}

// TestPluginConfig_Disabled_ShouldRefuseTheCommand keeps `enabled = false` from
// producing a silent success: the plugin is absent from the registry, so there
// is nothing to run.
func TestPluginConfig_Disabled_ShouldRefuseTheCommand(t *testing.T) {
	project := copyFixtureWithoutInit(t, "plugin-config")
	initInDir(t, filepath.Join(project, "envs", "demo"))

	stdout, stderr, err := runTfui("state", "-project", project, "-chdir", "envs/demo", "-ci")
	if err == nil {
		t.Fatalf("expected a failure for a disabled plugin\nstdout: %q\nstderr: %q", stdout, stderr)
	}
	if !strings.Contains(stderr, "disabled in tfui.hcl") {
		t.Errorf("expected the error to name the disabled plugin, got: %q", stderr)
	}
}
