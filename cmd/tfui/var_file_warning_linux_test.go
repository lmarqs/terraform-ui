//go:build linux

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	altScreen = "\x1b[?1049h"
	// prodVar is a member's file with a var for the workspace prod alone.
	prodVar = "workspace \"prod\" {\n  var \"size\" {\n    value = \"s3cr3t\"\n  }\n}\n"
)

func TestVarFileFlag_GivenVarsInTheFile_ShouldWarn(t *testing.T) {
	const topLevel = "var \"size\" {\n  value = \"s3cr3t\"\n}\n"
	varFile := []string{"--var-file", "x.tfvars"}
	for _, tc := range []struct {
		name, member, selected string
		flags                  []string
		want                   int
	}{
		{"a var at the top level", topLevel, "default", varFile, 1},
		{"two var-files", topLevel, "default", []string{"--var-file=x.tfvars", "--var-file=y.tfvars"}, 1},
		{"a var of the selected workspace", prodVar, "prod", varFile, 1},
		{"a var of another workspace", prodVar, "default", varFile, 0},
		{"no var", "var_file \"m.tfvars\" {}\n", "default", varFile, 0},
		{"--var alone", topLevel, "default", []string{"--var", "size=large"}, 0},
		{"no flag", topLevel, "default", nil, 0},
	} {
		for _, verb := range []string{"plan --ci", "apply --ci --auto-approve"} {
			t.Run(verb+": "+tc.name, func(t *testing.T) {
				s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": tc.member}, map[string]string{"m": tc.selected})

				_, message, stdout, _ := runRoot(t, s, false, append(append(strings.Fields(verb), "--chdir", "m"), tc.flags...)...)

				if got := strings.Count(message, varFileWarning); got != tc.want {
					t.Errorf("warned %d times, want %d: %q", got, tc.want, message)
				}
				if strings.Contains(message, "s3cr3t") || strings.Contains(stdout, "warning:") {
					t.Errorf("stderr %q, stdout %q: want no value and no warning on stdout", message, stdout)
				}
				if ran := callsOf(t, s, strings.Fields(verb)[0]); len(ran) != 1 {
					t.Errorf("terraform ran %q, want one %s", ran, verb)
				}
			})
		}
	}
}

func TestVarFileFlag_GivenVarsInTheFile_WhenTheTUIOpens_ShouldWarnBeforeIt(t *testing.T) {
	for _, verb := range []string{"plan", "apply"} {
		t.Run(verb, func(t *testing.T) {
			s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodVar}, map[string]string{"m": "prod"})
			r := startTUI(t, s, verb, "--chdir", "m", "--var-file", "x.tfvars")
			waitFor(t, r.screen, "aws_instance.web")
			if _, err := r.controller.WriteString(keyCtrlC); err != nil {
				t.Fatal(err)
			}
			_ = waitForExit(t, r.done, r.controller, r.screen) // plan exits 2 when there are changes

			const warning = "warning: var settings in tfui.hcl override -var-file; use -var to override them"
			before, _, _ := strings.Cut(r.screen.String(), altScreen)
			if strings.Count(before, warning) != 1 || strings.Count(r.screen.String(), warning) != 1 {
				t.Errorf("want one warning, before the alternate screen; the terminal got:\n%q", r.screen.String())
			}
		})
	}
}

func TestVarFileFlag_GivenALoadedPlan_ShouldWarnOnlyWhenItIsRecorded(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"live, where no plan gets the flag", nil, 0},
		{"recorded", []string{"--macro", "tape"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, nil)
			for i, arg := range tc.args {
				if arg == "tape" {
					tc.args[i] = writeTempTape(t, "wait ready\n")
				}
			}

			code, message, stdout, _ := runRoot(t, s, false,
				append([]string{"plan", "--ci", "--chdir", "m", "--plan", s.plan, "--var-file", "x.tfvars", "--var", "size=big"}, tc.args...)...)

			if got := strings.Count(message, varFileWarning); got != tc.want {
				t.Errorf("exit %d, warned %d times, want %d: %q", code, got, tc.want, message)
			}
			if recorded := strings.Contains(stdout, "-var-file=x.tfvars -var size=big"); recorded != (tc.want == 1) {
				t.Errorf("stdout = %q", stdout)
			}
			if got := s.calls(t); tc.want == 1 && got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestVarFileFlag_GivenAWorkspaceThatTerraformCannotName_ShouldFailAsWithoutIt(t *testing.T) {
	for reason := range unnamed {
		t.Run(reason, func(t *testing.T) {
			s, _, _ := newUnnamedWorkspaceProject(t, reason)

			code, message, _, _ := runRoot(t, s, false, "plan", "--ci", "--chdir", "m", "--var-file", "x.tfvars")

			want := "terraform does not say which workspace is selected in " + filepath.Join(s.dir, "m") + ": "
			if code != 1 || strings.Count(message, want) != 1 || strings.Contains(message, "warning:") {
				t.Errorf("exit %d message %q, want exit 1 and one %q", code, message, want)
			}
		})
	}
}

func TestVariableFlags_GivenEachWayToApply_ShouldReachTerraform(t *testing.T) {
	flags := []string{"--chdir", "m", "--var-file", "x.tfvars", "--var", "size=big", "--parallelism", "9"}
	assertFlags := func(t *testing.T, s seededApply, verb string) {
		t.Helper()
		ran := callsOf(t, s, verb)
		if len(ran) != 1 {
			t.Fatalf("ran %q, want one %s", ran, verb)
		}
		for _, flag := range []string{"-var-file=x.tfvars", "-var size=big", "-parallelism=9"} {
			if !strings.Contains(ran[0], flag) {
				t.Errorf("ran %q, want %q in it", ran[0], flag)
			}
		}
	}
	t.Run("auto-approve", func(t *testing.T) {
		s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, nil)
		if code, message, _, _ := runRoot(t, s, false, append([]string{"apply", "--ci", "--auto-approve"}, flags...)...); code != 0 {
			t.Fatalf("exit %d: %s", code, message)
		}
		assertFlags(t, s, "apply")
	})
	t.Run("reviewed", func(t *testing.T) {
		s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, nil)
		r := startTUI(t, s, append([]string{"apply"}, flags...)...)
		waitFor(t, r.screen, "aws_instance.web")
		r.press("a", "sure")
		r.press("y", "Apply complete")
		r.quit()
		assertFlags(t, s, "plan")
		assertFlags(t, s, "apply")
	})
}
