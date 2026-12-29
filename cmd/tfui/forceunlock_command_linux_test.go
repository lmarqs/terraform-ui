//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// answerForceUnlock makes the project's terraform ask on stdout, read stdin and write
// what it read to stderr, and exit with code.
func answerForceUnlock(t *testing.T, s seededApply, code string) {
	t.Helper()
	script := "#!/bin/sh\necho \"$*\" >> '" + s.ran + "'\n" +
		"[ \"$1\" = force-unlock ] || exit 0\n" +
		"printf 'sure? '\nread -r answer || answer=EOF\necho \"terraform read $answer\" >&2\nexit " + code + "\n"
	if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestForceUnlock_GivenNoForceFlag_ShouldLetTerraformAskAndExitWithItsCode(t *testing.T) {
	for _, tc := range []struct {
		name, stdin, code string
		wantCode          int
		wantStderr        string
	}{
		{"no input", "", "1", 1, "terraform read EOF\n"},
		{"an answer", "yes\n", "0", 0, "terraform read yes\n"},
		{"another exit code", "no\n", "3", 3, "terraform read no\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			answerForceUnlock(t, s, tc.code)
			stdinPath, stderrPath := filepath.Join(s.dir, "stdin"), filepath.Join(s.dir, "stderr")
			if err := os.WriteFile(stdinPath, []byte(tc.stdin), 0o600); err != nil {
				t.Fatal(err)
			}
			stdin, err := os.Open(stdinPath)
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			replaceStdin(t, stdin)
			stderr, err := os.Create(stderrPath)
			if err != nil {
				t.Fatal(err)
			}
			defer stderr.Close()
			old := os.Stderr
			os.Stderr = stderr
			t.Cleanup(func() { os.Stderr = old })

			code, message, stdout, _ := runRoot(t, s, false, "force-unlock", "abc")

			if code != tc.wantCode || message != "" {
				t.Errorf("exit %d message %q, want terraform's exit %d and nothing added", code, message, tc.wantCode)
			}
			if stdout != "sure? " {
				t.Errorf("stdout = %q, want terraform's question", stdout)
			}
			if got, _ := os.ReadFile(stderrPath); string(got) != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", got, tc.wantStderr)
			}
			if got := s.calls(t); got != "force-unlock abc\n" {
				t.Errorf("terraform ran %q, want force-unlock abc", got)
			}
		})
	}
}

func TestForceUnlock_GivenNoForceFlagAndNoTerraform_ShouldSayWhy(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	if err := os.Remove(s.bin); err != nil {
		t.Fatal(err)
	}

	code, message, _, _ := runRoot(t, s, false, "force-unlock", "abc")

	if want := "Error: force-unlock failed: force-unlocking state (ID abc): fork/exec " + s.bin + ": no such file or directory\n"; code != 1 || message != want {
		t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
	}
}
