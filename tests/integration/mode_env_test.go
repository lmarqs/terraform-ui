//go:build integration

package integration

import (
	"strings"
	"testing"
)

// Terraform takes these arguments from the environment, where tfui cannot label them.
func TestModeInTheEnvironment_ShouldDestroyNothing(t *testing.T) {
	const config = `resource "terraform_data" "a" {}
`
	for _, tc := range []struct {
		name, variable, value string
		args                  []string
	}{
		{"plan", "TF_CLI_ARGS_plan", "-lock=false --destroy=true", []string{"plan", "-ci"}},
		{"plan, every command", "TF_CLI_ARGS", "-destroy", []string{"plan", "-ci"}},
		{"plan json", "TF_CLI_ARGS_plan", "-destroy", []string{"plan", "-ci", "-json"}},
		{"plan refresh-only", "TF_CLI_ARGS_plan", "-refresh-only", []string{"plan", "-ci"}},
		{"risk", "TF_CLI_ARGS_plan", "-destroy", []string{"risk", "-ci"}},
		{"apply", "TF_CLI_ARGS_apply", "-destroy", []string{"apply", "-ci", "-auto-approve"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := changedDir(t, config, config)
			t.Setenv(tc.variable, tc.value)

			stdout, stderr, err := runTfui(append([]string{"-project", dir}, tc.args...)...)

			if err == nil || strings.Contains(stdout, "destroy") {
				t.Errorf("error %v, stdout:\n%s", err, stdout)
			}
			if tc.name != "risk" && !strings.Contains(stderr, tc.variable+" holds -") {
				t.Errorf("stderr does not name %s:\n%s", tc.variable, stderr)
			}
			t.Setenv(tc.variable, "")
			assertStateEquals(t, dir, []string{"terraform_data.a"})
		})
	}
}

func TestHarmlessModeInTheEnvironment_ShouldPlan(t *testing.T) {
	dir := changedDir(t, "", `resource "terraform_data" "a" {}`)
	t.Setenv("TF_CLI_ARGS_plan", "-destroy=false -refresh-only=false")

	stdout, stderr, _ := runTfui("-project", dir, "plan", "-ci")

	if !strings.Contains(stdout, "Plan: 1 to add, 0 to change, 0 to destroy.") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}
