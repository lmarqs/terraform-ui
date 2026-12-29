//go:build linux

package main

import (
	"bytes"
	"strings"
	"testing"
)

// planInMacro runs tfui with args as typed and an empty project, and returns what it
// recorded.
func planInMacro(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root, session := buildFullRoot()
	args = append(args, "-project", t.TempDir(), "-macro", writeTempTape(t, "wait ready\n"))
	root.SetArgs(normalizeArgs(args))
	var stdout, stderr bytes.Buffer
	session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
	root.SetErr(&stderr)
	err := root.Execute()
	return stdout.String(), err
}

func TestPlanCommand_GivenModeFlags_ShouldRecordThemInAMacro(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-destroy"}, " -destroy"},
		{[]string{"-destroy=false", "-refresh-only=false"}, ""},
		{[]string{"-refresh-only"}, " -refresh-only"},
		{[]string{"-refresh=true", "-refresh-only"}, " -refresh-only"},
		{[]string{"-refresh=false"}, " -refresh=false"},
		{[]string{"-replace", "a.b", "-replace=c.d[1]"}, " -replace=a.b -replace=c.d[1]"},
		// Terraform refuses this pair itself.
		{[]string{"-destroy", "-refresh-only"}, " -destroy -refresh-only"},
	} {
		for _, format := range []string{"", "-json"} {
			t.Run(strings.Join(tc.args, " ")+format, func(t *testing.T) {
				args := append([]string{"plan"}, tc.args...)
				if format != "" {
					args = append(args, format)
				}

				stdout, err := planInMacro(t, args...)

				if err != nil {
					t.Fatal(err)
				}
				_, flags, found := strings.Cut(strings.ReplaceAll(stdout, "'", ""), ".tfplan")
				if flags, _, _ = strings.Cut(flags, "\n"); format != "" {
					flags = strings.TrimSuffix(strings.TrimRight(flags, `",`), " -json")
				}
				if !found || flags != tc.want {
					t.Errorf("recorded %q, want the flags %q after the plan file", stdout, tc.want)
				}
			})
		}
	}
}

func TestPlanCommand_GivenRefreshOnlyWithoutRefresh_ShouldRefuseBeforeTerraformRuns(t *testing.T) {
	stdout, err := planInMacro(t, "plan", "-refresh-only", "-refresh=false")

	const want = "incompatible refresh options\n\nIt doesn't make sense to use -refresh-only at the same time as -refresh=false, because Terraform would have nothing to do"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
	if stdout != "" {
		t.Errorf("recorded %q, want nothing", stdout)
	}
}
