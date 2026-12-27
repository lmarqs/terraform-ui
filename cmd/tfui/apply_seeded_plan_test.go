//go:build linux

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
)

const seededApplyRefusal = "Nothing applied: a JSON plan cannot be applied"

type seededApply struct {
	dir, bin, plan, ran string
}

// newSeededApply lays out a project with a plan JSON and a fake terraform that
// appends the arguments of every call to a file.
func newSeededApply(t *testing.T, plan string) seededApply {
	t.Helper()
	dir := t.TempDir()
	s := seededApply{dir: dir, bin: filepath.Join(dir, "terraform"), plan: filepath.Join(dir, "plan.json"), ran: filepath.Join(dir, "ran.log")}
	script := "#!/bin/sh\necho \"$@\" >> '" + s.ran + "'\n" +
		`if [ "$1" = version ]; then echo '{"terraform_version":"1.14.0","platform":"linux_amd64","provider_selections":{}}'; fi` + "\n" +
		`if [ "$1" = workspace ]; then echo default; fi` + "\n"
	for path, content := range map[string]string{s.bin: script, s.plan: plan, filepath.Join(dir, "main.tf"): "# seeded apply\n"} {
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s seededApply) calls(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(s.ran)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func replaceStdin(t *testing.T, stdin *os.File) {
	t.Helper()
	old := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() { os.Stdin = old })
}

// runInteractiveApply runs `tfui apply` without -auto-approve with stderr
// taken as a terminal. Stdin is a pseudo-terminal, so a TUI that starts reads
// its keys there instead of opening the real terminal, and ctrl+c ends it.
func runInteractiveApply(t *testing.T, s seededApply, source, typed string) (screenText string, err error) {
	t.Helper()
	controller, terminal := openPTY(t)
	go func() { _, _ = io.Copy(io.Discard, controller) }()
	replaceStdin(t, terminal)
	if typed != "" {
		// ctrl+d ends the input, as for a user who types the plan in.
		if _, err := controller.WriteString(typed + "\x04"); err != nil {
			t.Fatal(err)
		}
	}
	screen := &lockedBuffer{}
	session := &Session{
		cfg:     config.Config{Dir: s.dir, PreloadedData: true, Terraform: config.TerraformConfig{Bin: s.bin}},
		sources: PreseedSources{Plan: source},
		effects: Effects{Stdout: &bytes.Buffer{}, Stderr: screen},
	}
	c := buildApplyCommand(session)
	c.SetArgs([]string{})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)

	done := make(chan error, 1)
	go func() { done <- c.Execute() }()
	select {
	case err := <-done:
		return screen.String(), err
	case <-time.After(5 * time.Second):
	}
	if _, err := controller.Write([]byte{0x03}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		t.Fatalf("tfui apply started the TUI instead of returning %q; it ran until ctrl+c (error %v), terraform calls %q", seededApplyRefusal, err, s.calls(t))
	case <-time.After(10 * time.Second):
		t.Fatalf("tfui apply did not exit after ctrl+c, want %q", seededApplyRefusal)
	}
	return "", nil
}

func TestApplyCommand_GivenLiveSeededPlanAndNoAutoApprove_ShouldRefuseBeforeStarting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stdin bool
	}{
		{name: "plan from a file"},
		{name: "plan from stdin", stdin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			source, typed := s.plan, ""
			if tc.stdin {
				source, typed = "-", sessionPlanJSON
			}

			screen, err := runInteractiveApply(t, s, source, typed)

			if err == nil || err.Error() != seededApplyRefusal {
				t.Errorf("tfui apply error = %v, want %q", err, seededApplyRefusal)
			}
			if screen != "" {
				t.Errorf("tfui apply drew on stderr, so an App started: %q", screen)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestApplyCommand_GivenSeededPlanThatDoesNotLoad_ShouldKeepTheLoadError(t *testing.T) {
	s := newSeededApply(t, "not a plan")

	_, err := runInteractiveApply(t, s, s.plan, "")

	if err == nil || !strings.HasPrefix(err.Error(), "loading plan: ") {
		t.Errorf("tfui apply error = %v, want the load error", err)
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}

// runSeededApplyCLI runs `tfui apply` through the root command. Under go test
// stderr is no terminal, so the run is headless with and without -ci.
func runSeededApplyCLI(t *testing.T, s seededApply, args ...string) (code int, message, stdout string) {
	t.Helper()
	root, session, _ := buildRoot()
	root.AddCommand(buildApplyCommand(session))
	var out, errOut bytes.Buffer
	session.effects = Effects{Stdout: &out, Stderr: &errOut}
	root.SetArgs(append([]string{"apply", "--project", s.dir, "--terraform-bin", s.bin}, args...))
	done := make(chan error, 1)
	go func() { done <- root.Execute() }()
	select {
	case err := <-done:
		code, message = exitStatus(err)
		return code, message, out.String()
	case <-time.After(10 * time.Second):
		t.Fatalf("tfui apply %q hung", args)
		return 0, "", ""
	}
}

func TestApplyCommand_GivenSeededPlanOutsideTheRefusalAndNoAutoApprove_ShouldBehaveAsBefore(t *testing.T) {
	t.Run("headless is not allowed", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)

		code, message, _ := runSeededApplyCLI(t, s, "--ci", "--plan", s.plan)

		if code != 1 || !strings.Contains(message, "apply not allowed for non-interactive use") {
			t.Errorf("exit %d message %q, want the non-interactive rejection", code, message)
		}
		if got := s.calls(t); got != "" {
			t.Errorf("terraform ran: %q", got)
		}
	})
	t.Run("macro records the apply", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)
		tape := writeTempTape(t, "wait view aws_lambda_function.worker\nkey a\nwait view Are you sure\nkey y\nwait view Apply complete\n")

		code, message, stdout := runSeededApplyCLI(t, s, "--plan", s.plan, "--macro", tape)

		// The recorded commands are the whole of stdout: a plan saved to a file,
		// then the apply of that file.
		prefix := s.bin + " -chdir=" + s.dir + " "
		plan, apply, _ := strings.Cut(stdout, "\n")
		saved, ok := strings.CutPrefix(plan, prefix+"plan -out=")
		if code != 0 || !ok || apply != prefix+"apply "+saved+"\n" {
			t.Errorf("exit %d message %q recorded %q, want the plan and the apply of its file", code, message, stdout)
		}
		if got := s.calls(t); got != "" {
			t.Errorf("terraform ran: %q", got)
		}
	})
}

func TestApplyCommand_GivenLiveSeededPlanAndAutoApprove_ShouldRefuseWithoutTerraform(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stdin bool
		args  []string
	}{
		{name: "plan from a file"},
		{name: "with -ci", args: []string{"--ci"}},
		{name: "with -target", args: []string{"--target", "aws_lambda_function.worker"}},
		{name: "plan from stdin", stdin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			source := s.plan
			if tc.stdin {
				source = "-"
				stdin, err := os.Open(s.plan)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = stdin.Close() })
				replaceStdin(t, stdin)
			}

			code, message, stdout := runSeededApplyCLI(t, s, append([]string{"--auto-approve", "--plan", source}, tc.args...)...)

			if want := "Error: " + seededApplyRefusal + "\n"; code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestApplyCommand_GivenAutoApproveOutsideTheRefusal_ShouldApply(t *testing.T) {
	t.Run("macro records the apply of a seeded plan", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)
		tape := writeTempTape(t, "wait view Apply complete\n")

		code, message, stdout := runSeededApplyCLI(t, s, "--auto-approve", "--plan", s.plan, "--macro", tape)

		// The recorded commands are the whole of stdout: a one-shot apply, with no plan file.
		want := s.bin + " -chdir=" + s.dir + " apply -auto-approve\n"
		if code != 0 || stdout != want {
			t.Errorf("exit %d message %q recorded %q, want %q", code, message, stdout, want)
		}
		if got := s.calls(t); got != "" {
			t.Errorf("terraform ran: %q", got)
		}
	})
	t.Run("live without -plan", func(t *testing.T) {
		s := newSeededApply(t, sessionPlanJSON)

		code, message, _ := runSeededApplyCLI(t, s, "--auto-approve")

		if got := s.calls(t); code != 0 || !strings.Contains("\n"+got, "\napply ") {
			t.Errorf("exit %d message %q terraform calls %q, want an apply", code, message, got)
		}
	})
}
