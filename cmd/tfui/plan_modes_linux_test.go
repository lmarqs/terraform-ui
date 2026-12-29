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
		{[]string{"-refresh=false"}, " -refresh=false"},
		{[]string{"-replace", "a.b", "-replace=c.d[1]"}, " -replace=a.b -replace=c.d[1]"},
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
