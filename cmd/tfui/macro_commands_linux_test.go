//go:build linux

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// macroCommands has a row for every command that tfui can run, by its path. stdout is
// checked for the commands that run terraform without a plugin; <dir> is the project.
var macroCommands = map[string][]struct {
	args   string
	stdout string
}{
	"tfui":       {{args: ""}},
	"tfui plan":  {{args: "plan"}, {args: "plan --json"}},
	"tfui risk":  {{args: "risk"}},
	"tfui apply": {{args: "apply"}, {args: "apply --auto-approve"}},
	"tfui state": {
		{args: "state"},
		{"state taint terraform_data.a terraform_data.b", "terraform -chdir=<dir> taint -lock=false -lock-timeout=7s terraform_data.a\n" +
			"terraform -chdir=<dir> taint -lock=false -lock-timeout=7s terraform_data.b\n"},
		{"state untaint terraform_data.a", "terraform -chdir=<dir> untaint -lock=false -lock-timeout=7s terraform_data.a\n"},
		{"state rm terraform_data.a terraform_data.b", "terraform -chdir=<dir> state rm -lock=false -lock-timeout=7s terraform_data.a terraform_data.b\n"},
		{"state rm terraform_data.a --json", "[\n  \"terraform -chdir=<dir> state rm -lock=false -lock-timeout=7s terraform_data.a\"\n]\n\n"},
		{"state show terraform_data.a", "terraform -chdir=<dir> state show terraform_data.a\n"},
		{"state identities --json", "[\n  \"terraform -chdir=<dir> state identities -json\"\n]\n\n"},
	},
	"tfui taint":    {{args: "taint terraform_data.a"}},
	"tfui untaint":  {{args: "untaint terraform_data.a"}},
	"tfui import":   {{args: "import terraform_data.a id"}},
	"tfui init":     {{args: "init"}, {args: "init --upgrade"}},
	"tfui validate": {{args: "validate"}, {args: "validate --json"}},
	"tfui output": {
		{args: "output"}, {args: "output --json"},
		{"output url", "terraform -chdir=<dir> output url\n"},
		{"output --raw url", "terraform -chdir=<dir> output -raw=true url\n"},
		{"output --json url", "[\n  \"terraform -chdir=<dir> output -json url\"\n]\n\n"},
	},
	"tfui version": {{args: "version"}, {args: "version --json"}},
	"tfui workspace show": {
		{"workspace show", "terraform -chdir=<dir> workspace show\n"},
	},
	"tfui workspace list": {
		{"workspace list", "terraform -chdir=<dir> workspace list\n"},
	},
	"tfui workspace select": {
		{"workspace select dev", "terraform -chdir=<dir> workspace select dev\n"},
		{"workspace select dev --json", "[\n  \"terraform -chdir=<dir> workspace select dev\"\n]\n\n"},
	},
	"tfui workspace new": {
		{"workspace new dev", "terraform -chdir=<dir> workspace new -lock=false -lock-timeout=7s dev\n"},
		{"workspace new --lock=true --lock-timeout=9s dev", "terraform -chdir=<dir> workspace new -lock=false -lock-timeout=7s -lock=true -lock-timeout=9s dev\n"},
	},
	"tfui workspace delete": {
		{"workspace delete dev", "terraform -chdir=<dir> workspace delete -lock=false -lock-timeout=7s dev\n"},
		{"workspace delete --force --lock-timeout=9s dev", "terraform -chdir=<dir> workspace delete -lock=false -lock-timeout=7s -force=true -lock-timeout=9s dev\n"},
	},
	"tfui force-unlock": {
		{"force-unlock --force id", "terraform -chdir=<dir> force-unlock -force=true id\n"},
		{"force-unlock id", "terraform -chdir=<dir> force-unlock id\n"},
	},
	"tfui scaffold":              {{args: "scaffold --yes --force"}},
	"tfui help":                  {{args: "help"}},
	"tfui completion bash":       {{args: "completion bash"}},
	"tfui completion zsh":        {{args: "completion zsh"}},
	"tfui completion fish":       {{args: "completion fish"}},
	"tfui completion powershell": {{args: "completion powershell"}},
}

func newMacroProject(t *testing.T) seededApply {
	t.Helper()
	return newMemberProject(t, "defaults {\n  lock = false\n  lock_timeout = \"7s\"\n}\n", nil)
}

func TestMacro_GivenAnyCommand_ShouldNeverStartTerraform(t *testing.T) {
	for path, rows := range macroCommands {
		for _, tc := range rows {
			t.Run(path+": "+tc.args, func(t *testing.T) {
				s := newMacroProject(t)
				root, session := buildFullRoot()
				root.SetArgs(append(strings.Fields(tc.args), "--project", s.dir, "--terraform-bin", s.bin, "--macro", writeTempTape(t, "sleep 50ms\n")))
				processStdout := captureProcessStdout(t)
				var stdout, stderr bytes.Buffer
				session.effects = Effects{Stdout: &stdout, Stderr: &stderr}

				code, message := exitStatus(root.Execute())

				if got := s.calls(t); got != "" {
					t.Errorf("terraform ran: %q", got)
				}
				if code != 0 {
					t.Errorf("exit %d: %s", code, message)
				}
				want := strings.ReplaceAll(strings.ReplaceAll(tc.stdout, "<dir>", s.dir), "terraform -chdir", s.bin+" -chdir")
				if got := stdout.String() + processStdout(); tc.stdout != "" && got != want {
					t.Errorf("stdout = %q, want %q", got, want)
				}
			})
		}
	}
}

func TestMacroCommands_ShouldListEveryCommand(t *testing.T) {
	root, _ := buildFullRoot()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	found := map[string]bool{}
	var visit func(*cobra.Command)
	visit = func(c *cobra.Command) {
		if c.Runnable() {
			found[c.CommandPath()] = true
			if len(macroCommands[c.CommandPath()]) == 0 {
				t.Errorf("macroCommands has no row for %q: show that it starts no terraform with -macro", c.CommandPath())
			}
		}
		for _, sub := range c.Commands() {
			visit(sub)
		}
	}
	visit(root)
	for path := range macroCommands {
		if !found[path] {
			t.Errorf("tfui has no command %q", path)
		}
	}
}

func TestMacro_GivenACommandWithoutAScreen_ShouldSayThatTheTapeIsNotPlayed(t *testing.T) {
	s := newMacroProject(t)
	for _, tc := range []struct {
		name, tape string
		code       int
		want       string // on stderr
	}{
		{"commands", writeTempTape(t, "assert view nothing\n"), 0, "the tape is not played"},
		{"an empty tape", writeTempTape(t, "# nothing\n"), 0, ""},
		{"a syntax error", writeTempTape(t, "dance\n"), 2, "macro: "},
		{"a missing tape", s.dir + "/missing.tape", 1, "missing.tape"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, message, stdout, _ := runRoot(t, s, false, "workspace", "new", "dev", "--macro", tc.tape)

			if code != tc.code || !strings.Contains(message, tc.want) || tc.want == "" && message != "" {
				t.Errorf("exit %d stderr %q, want exit %d and %q", code, message, tc.code, tc.want)
			}
			if recorded := stdout != ""; recorded != (tc.code == 0) {
				t.Errorf("stdout = %q", stdout)
			}
		})
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}

func TestMacro_GivenForceUnlockOnATerminal_ShouldNotAskFirst(t *testing.T) {
	s := newMacroProject(t)
	root, session := buildFullRoot()
	controller, _, _ := useTerminal(t)
	if _, err := controller.WriteString("n\n"); err != nil { // declines the question, if there is one
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	session.effects = Effects{Stdout: &stdout, Stderr: &bytes.Buffer{}}
	root.SetArgs([]string{"force-unlock", "id", "--project", s.dir, "--terraform-bin", s.bin, "--macro", writeTempTape(t, "")})

	code, message := exitStatus(root.Execute())

	if want := s.bin + " -chdir=" + s.dir + " force-unlock id\n"; code != 0 || stdout.String() != want {
		t.Errorf("exit %d stderr %q stdout %q, want %q", code, message, stdout.String(), want)
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}

// buildFullRoot is the root command that main runs.
func buildFullRoot() (*cobra.Command, *Session) {
	root, session, _ := buildRoot()
	addCommands(root, session)
	return root, session
}
