//go:build linux

package main

import (
	"strings"
	"testing"
)

func TestVariableFlags_GivenEachWayToApply_ShouldReachTerraform(t *testing.T) {
	flags := []string{"--chdir", "m", "--var", "size=big", "--parallelism", "9"}
	assertFlags := func(t *testing.T, s seededApply, verb string) {
		t.Helper()
		ran := callsOf(t, s, verb)
		if len(ran) != 1 {
			t.Fatalf("ran %q, want one %s", ran, verb)
		}
		for _, flag := range []string{"-var size=big", "-parallelism=9"} {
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
