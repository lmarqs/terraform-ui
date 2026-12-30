//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/logging"
)

// scriptTerraform makes the project's terraform log its arguments and then run script.
func scriptTerraform(t *testing.T, s seededApply, script string) {
	t.Helper()
	script = "#!/bin/sh\necho \"$*\" >> '" + s.ran + "'\nif [ \"$1\" = workspace ]; then echo default; exit; fi\n" + script + "\n"
	if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func openFile(t *testing.T, content string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestState_GivenAVerb_ShouldGiveTerraformTheArguments(t *testing.T) {
	for args, want := range map[string]string{
		"state list":                                    "state list\n",
		"state list -id=x a.b":                          "state list -id=x a.b\n",
		"state rm a[0] a":                               "workspace show -no-color\nstate rm a[0] a\n",
		"state rm -dry-run a -lock=false":               "workspace show -no-color\nstate rm -dry-run a -lock=false\n",
		"state push -lock-timeout 5s -force -":          "workspace show -no-color\nstate push -lock-timeout 5s -force -\n",
		"state rm -- -ci":                               "workspace show -no-color\nstate rm -- -ci\n",
		"state rm -json a -ci":                          "workspace show -no-color\nstate rm a\n",
		"-ci state -json identities --id=x a -ci":       "state identities -json --id=x a\n",
		"state bogus -help":                             "state bogus -help\n",
		"state mv":                                      "workspace show -no-color\nstate mv\n",
		"state taint a[0] b":                            "workspace show -no-color\ntaint a[0]\ntaint b\n",
		"state untaint a -state f b -allow-missing -ci": "workspace show -no-color\nuntaint -state f -allow-missing a\nuntaint -state f -allow-missing b\n",
		"state taint -state=f a -- -new x":              "workspace show -no-color\ntaint -state=f -new x a\n",
		"state taint -bogus a":                          "workspace show -no-color\ntaint -bogus a\n",
		"state untaint -allow-missing":                  "workspace show -no-color\nuntaint -allow-missing\n",
		"state taint":                                   "workspace show -no-color\ntaint\n",
	} {
		t.Run(args, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			scriptTerraform(t, s, "")

			code, message, stdout, drawn := runRoot(t, s, true, strings.Fields(args)...)

			if code != 0 || message != "" || stdout != "" || drawn != "" {
				t.Errorf("exit %d stderr %q stdout %q drawn %q, want nothing of tfui's own", code, message, stdout, drawn)
			}
			if got := s.calls(t); got != want {
				t.Errorf("terraform ran %q, want %q", got, want)
			}
		})
	}
}

func TestState_GivenAVerb_ShouldLeaveTheTerminalAndTheExitCodeToTerraform(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	scriptTerraform(t, s, "cat\necho 'made-up warning' >&2\nexit 3")
	document := strings.Repeat("made-up words\n", 750_000) + "no newline at the end"
	replaceStdin(t, openFile(t, document))
	stderr := openFile(t, "")
	old := os.Stderr
	os.Stderr = stderr
	t.Cleanup(func() { os.Stderr = old })

	code, message, stdout, _ := runRoot(t, s, false, "state", "push", "-")

	if code != 3 || message != "" {
		t.Errorf("exit %d message %q, want terraform's exit 3 and nothing added", code, message)
	}
	if stdout != document {
		t.Errorf("stdout has %d bytes, want the %d of stdin unchanged", len(stdout), len(document))
	}
	if got, _ := os.ReadFile(stderr.Name()); string(got) != "made-up warning\n" {
		t.Errorf("stderr = %q, want terraform's alone", got)
	}
}

func TestState_GivenATaintThatFails_ShouldStopThereWithTheExitCodeOfTerraform(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	scriptTerraform(t, s, "echo \"answer to $2\"\n[ \"$2\" != b ] || exit 3")

	code, message, stdout, _ := runRoot(t, s, false, "state", "taint", "a", "b", "c")

	if code != 3 || message != "" || stdout != "answer to a\nanswer to b\n" {
		t.Errorf("exit %d stderr %q stdout %q, want terraform's exit 3 and its answers to a and b alone", code, message, stdout)
	}
	if got, want := s.calls(t), "workspace show -no-color\ntaint a\ntaint b\n"; got != want {
		t.Errorf("terraform ran %q, want %q", got, want)
	}
}

func TestState_GivenAFlagOfTfuiWithoutItsValue_ShouldStopBeforeTerraform(t *testing.T) {
	for args, flag := range map[string]string{
		"state rm a.b -record":           "--record",
		"state rm -dry-run a.b -plan":    "--plan",
		"state -ci rm a.b --chdir":       "--chdir",
		"state rm a.b -record -- -force": "--record",
		"state -record":                  "--record",
		"state -macro -- rm a.b":         "--macro",
	} {
		t.Run(args, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			t.Chdir(s.dir)

			code, message, stdout, _ := runRoot(t, s, false, strings.Fields(args)...)

			if want := "Error: flag needs an argument: " + flag + "\n"; code != 1 || message != want || stdout != "" {
				t.Errorf("exit %d stderr %q stdout %q, want exit 1 and %q", code, message, stdout, want)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran %q", got)
			}
		})
	}
}

func TestState_GivenAVerbAndLockSettings_ShouldPutThemBeforeTheFlagsOfTheUser(t *testing.T) {
	for args, want := range map[string]string{
		"state rm -lock=true a":      "state rm -lock=false -lock-timeout=7s -lock=true a",
		"state mv a b":               "state mv -lock=false -lock-timeout=7s a b",
		"state push x.tfstate":       "state push -lock=false -lock-timeout=7s x.tfstate",
		"state replace-provider a b": "state replace-provider -lock=false -lock-timeout=7s a b",
		"state untaint -lock=true a": "untaint -lock=false -lock-timeout=7s -lock=true a",
		"state list":                 "state list",
	} {
		t.Run(args, func(t *testing.T) {
			s := newMacroProject(t)

			if code, message, _, _ := runRoot(t, s, false, strings.Fields(args)...); code != 0 {
				t.Fatalf("exit %d: %s", code, message)
			}

			if got := s.calls(t); !strings.HasSuffix(got, s.dir+" "+want+"\n") {
				t.Errorf("terraform ran %q, want %q", got, want)
			}
		})
	}
}

func TestState_GivenAVerbAndRecord_ShouldKeepTheStateOutOfTheRecording(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	scriptTerraform(t, s, "echo made-up words\necho made-up words >&2\nexit 1")
	recording := t.TempDir()
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })

	code, _, stdout, _ := runRoot(t, s, false, "state", "show", "made-up.address", "-record", recording)

	if code != 1 || stdout != "made-up words\n" {
		t.Fatalf("exit %d stdout %q, want terraform's", code, stdout)
	}
	files, err := os.ReadDir(recording)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "session.log" {
		t.Errorf("the recording holds %v, want session.log alone", files)
	}
	log, err := os.ReadFile(filepath.Join(recording, "session.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"cmd":"state show"`) || strings.Contains(string(log), "made-up") {
		t.Errorf("log = %s, want the command without its arguments and output", log)
	}
}
