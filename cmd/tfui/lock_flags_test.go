package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/spf13/cobra"
)

func TestWorkspaceCommand_GivenLockFlags_ShouldPassThemToTerraform(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"new", "--lock=false", "--lock-timeout=9s", "dev"}, "workspace new -no-color -lock=false -lock-timeout=9s dev"},
		{[]string{"delete", "--force", "--lock=false", "--lock-timeout=9s", "dev"}, "workspace delete -no-color -force=true -lock=false -lock-timeout=9s dev"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			dir := t.TempDir()
			binary, calls := filepath.Join(dir, "terraform"), filepath.Join(dir, "calls")
			script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\ncase \"$*\" in version*) echo '{\"terraform_version\":\"1.14.0\"}' ;; 'workspace show'*) echo default ;; esac\n"
			if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			c := buildWorkspaceCommand(&Session{cfg: config.Config{Dir: dir, Terraform: config.TerraformConfig{Bin: binary}}})
			c.SetArgs(tc.args)
			if err := c.Execute(); err != nil {
				t.Fatal(err)
			}
			ran, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if lines := strings.Split(strings.TrimSpace(string(ran)), "\n"); !slices.Contains(lines, tc.want) {
				t.Errorf("terraform ran %q, want %q", lines, tc.want)
			}
		})
	}
}

// TestPlanApplyCommands_WhenGivenPositionalArgs_ShouldReject keeps a mistyped
// `-lock false` from being silently read as `--lock` plus an ignored argument.
func TestPlanApplyCommands_WhenGivenPositionalArgs_ShouldReject(t *testing.T) {
	for _, build := range []struct {
		name string
		fn   func(*Session) *cobra.Command
	}{
		{"plan", buildPlanCommand},
		{"apply", buildApplyCommand},
	} {
		t.Run(build.name, func(t *testing.T) {
			c := build.fn(&Session{cfg: config.Config{}})
			c.SetArgs([]string{"--lock", "false"})
			c.SilenceErrors = true
			c.SetOut(nil)
			if err := c.Execute(); err == nil {
				t.Error("Execute() = nil, want an error for the stray positional argument")
			}
		})
	}
}
