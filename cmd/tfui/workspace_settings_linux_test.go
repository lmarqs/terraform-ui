//go:build linux

package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// newLockProject is a project whose tfui.hcl locks no state, and waits for the lock as
// long as the selected workspace says.
func newLockProject(t *testing.T, selected string) seededApply {
	t.Helper()
	const member = "workspace \"default\" {\n  lock_timeout = \"7s\"\n}\nworkspace \"prod\" {\n  lock_timeout = \"8s\"\n}\nworkspace \"qa\" {\n  lock_timeout = \"1s\"\n}\n"
	return newWorkspaceProject(t, "member \"m\" {}\ndefaults {\n  lock = false\n}\n", map[string]string{"m": member}, map[string]string{"m": selected})
}

func TestWorkspaceCommand_GivenLockSettings_ShouldLockAsTheSelectedWorkspaceAndTheFlagsSay(t *testing.T) {
	for _, tc := range []struct {
		name, selected string
		flags          []string
		want           string // of tfui.hcl; the flags come after it
	}{
		{"tfui.hcl", "default", nil, "-lock=false -lock-timeout=7s"},
		{"another workspace selected", "prod", nil, "-lock=false -lock-timeout=8s"},
		{"--lock=true", "default", []string{"--lock=true"}, "-lock=false -lock-timeout=7s"},
		{"--lock-timeout", "default", []string{"--lock-timeout=30s"}, "-lock=false -lock-timeout=7s"},
	} {
		for verb, extra := range map[string]string{"new": "", "delete": "", "delete --force": " -force=true"} {
			t.Run(verb+": "+tc.name, func(t *testing.T) {
				s := newLockProject(t, tc.selected)
				var typed string
				for _, flag := range tc.flags {
					typed += " " + strings.TrimPrefix(flag, "-")
				}
				args := append(strings.Fields("workspace "+verb), tc.flags...)

				code, message, _, _ := runRoot(t, s, false, append(args, "qa", "--chdir", "m")...)

				if code != 0 {
					t.Fatalf("exit %d: %s", code, message)
				}
				command := "workspace " + strings.Fields(verb)[0]
				ran := callsOf(t, s, command)
				if len(ran) != 1 {
					t.Fatalf("ran %q, want one %s", ran, command)
				}
				if want := filepath.Join(s.dir, "m") + " " + command + " -no-color " + tc.want + extra + typed + " qa"; ran[0] != want {
					t.Errorf("ran %q, want %q", ran[0], want)
				}
			})
		}
	}
}

func TestWorkspaceCommand_GivenAWorkspaceThatTerraformCannotName_ShouldChangeNothing(t *testing.T) {
	for _, verb := range []string{"new", "delete"} {
		for reason := range unnamed {
			t.Run(verb+": "+reason, func(t *testing.T) {
				s, _, _ := newUnnamedWorkspaceProject(t, reason)

				code, message, _, _ := runRoot(t, s, false, "workspace", verb, "qa", "--chdir", "m")

				assertOnlyAskedTheWorkspace(t, s)
				want := "terraform does not say which workspace is selected in " + filepath.Join(s.dir, "m") + ": "
				if code != 1 || !strings.Contains(message, want) || !strings.Contains(message, reason) {
					t.Errorf("exit %d message %q, want exit 1, %q and %q", code, message, want, reason)
				}
			})
		}
	}
}

func TestDirectCommands_GivenNoFlagForASetting_ShouldNotAskForTheWorkspace(t *testing.T) {
	for _, tc := range []struct {
		args string
		want []string
	}{
		{"workspace show", []string{"workspace show -no-color"}},
		{"workspace list", []string{"workspace list -no-color", "workspace show -no-color"}}, // to mark the selected one
		{"workspace select prod", []string{"workspace select -no-color prod"}},
		{"force-unlock --force id", []string{"force-unlock -no-color -force=true id"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			s := newLockProject(t, "default")

			code, message, _, _ := runRoot(t, s, false, append(strings.Fields(tc.args), "--chdir", "m")...)

			var ran []string
			for _, call := range strings.Split(strings.TrimSpace(s.calls(t)), "\n") {
				if call = strings.TrimPrefix(call, filepath.Join(s.dir, "m")+" "); call != "version -json" {
					ran = append(ran, call)
				}
			}
			if code != 0 || !slices.Equal(ran, tc.want) {
				t.Errorf("exit %d message %q: terraform ran %q, want %q", code, message, ran, tc.want)
			}
		})
	}
}
