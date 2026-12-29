//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/logging"
)

func TestOutput_GivenANameOnATerminal_ShouldPrintTheValueWithoutATUI(t *testing.T) {
	for _, args := range [][]string{{"note"}, {"--raw=true", "note"}, {"--json", "note"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			script := "#!/bin/sh\necho \"$*\" >> '" + s.ran + "'\nprintf 'made-up words'\n"
			if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}

			code, message, stdout, drawn := runRoot(t, s, true, append([]string{"output"}, args...)...)

			if code != 0 || message != "" || stdout != "made-up words" {
				t.Errorf("exit %d stderr %q stdout %q, want terraform's stdout alone", code, message, stdout)
			}
			if drawn != "" {
				t.Errorf("the run drew on the terminal: %q", drawn)
			}
			want := "output -no-color " + strings.ReplaceAll(strings.Join(args, " "), "--", "-") + "\n"
			if got := s.calls(t); got != want {
				t.Errorf("terraform ran %q, want %q", got, want)
			}
		})
	}
}

func TestOutput_GivenANameAndRecord_ShouldKeepTheValueOutOfTheRecording(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	if err := os.WriteFile(s.bin, []byte("#!/bin/sh\necho made-up words\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	recording := t.TempDir()
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })

	code, message, stdout, _ := runRoot(t, s, false, "output", "note", "--record", recording)

	if code != 0 || stdout != "made-up words\n" {
		t.Fatalf("exit %d stderr %q stdout %q, want the value", code, message, stdout)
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
	if !strings.Contains(string(log), `"cmd":"output"`) || strings.Contains(string(log), "made-up") {
		t.Errorf("log = %s, want the command without the value", log)
	}
}
