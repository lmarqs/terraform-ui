//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rejectedRoot = "terraform {\n  bin = \"./from-file\"\n}\nfoo = 1\n"

// executeBeside runs tfui in s with a tfui.hcl that Load rejects.
func executeBeside(t *testing.T, s seededApply, content string, args ...string) (code int, message, stdout string) {
	t.Helper()
	writeProjectConfig(t, s, content)
	t.Chdir(s.dir) // shell completion parses no -project
	root, session, _ := buildRoot()
	addVerbs(root, session)
	root.AddCommand(buildScaffoldCommand(session))
	root.SetArgs(args)
	read := captureProcessStdout(t)
	root.SetOut(os.Stdout)
	session.effects = Effects{Stdout: os.Stdout, Stderr: os.Stderr}
	code, message = exitStatus(root.Execute())
	return code, message, read()
}

func TestRoot_GivenARejectedFile_ShouldRunTheCommandsThatDoNotNeedIt(t *testing.T) {
	const syntaxError = "terraform {\n"
	for _, tc := range []struct {
		args    []string
		content string
		want    string
	}{
		{[]string{"version", "--ci"}, rejectedRoot, "terraform v9.9.9"},
		{[]string{"version", "--ci", "--json"}, rejectedRoot, "9.9.9"},
		{[]string{"version", "--ci"}, "terraform {\n  bin = \"./from-file\"\n}\ndefaults {\n  lock = 1\n  lock = 2\n  plugin \"rsk\" {}\n}\n", "terraform v9.9.9"},
		{[]string{"version", "--ci"}, "terraform {\n  bin = \"./from-file\"\n}\ndefaults {\n  plugin \"risk\" {\n    threshold = \"hgih\"\n  }\n}\n", "terraform v9.9.9"},
		{[]string{"help"}, rejectedRoot, "Usage:"},
		{[]string{"help", "plan"}, syntaxError, "Run terraform plan"},
		{[]string{"completion", "bash"}, rejectedRoot, "bash completion"},
		{[]string{"completion", "zsh"}, syntaxError, "zsh completion"},
		{[]string{"__complete", "ver"}, rejectedRoot, "version"},
		{[]string{"__completeNoDesc", "plan", "--ta"}, syntaxError, "--target"},
		{[]string{"scaffold", "--force", "--yes"}, rejectedRoot, "terraform {"},
		{[]string{"scaffold", "--force", "--yes"}, syntaxError, "terraform {"},
	} {
		t.Run(fmt.Sprintf("%s/syntaxError=%t", strings.Join(tc.args, " "), tc.content == syntaxError), func(t *testing.T) {
			s := newMemberProject(t, "", nil)
			script := "#!/bin/sh\ncase \"$1\" in version) echo '{\"terraform_version\":\"9.9.9\"}' ;; workspace) echo default ;; esac\n"
			if err := os.WriteFile(filepath.Join(s.dir, "from-file"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}

			code, message, stdout := executeBeside(t, s, tc.content, tc.args...)

			if code != 0 || message != "" || !strings.Contains(stdout, tc.want) {
				t.Errorf("exit %d, message %q, stdout %q, want %q", code, message, stdout, tc.want)
			}
			written, err := os.ReadFile(filepath.Join(s.dir, "tfui.hcl"))
			if err != nil {
				t.Fatal(err)
			}
			if replaced := string(written) != tc.content; replaced != (tc.args[0] == "scaffold") {
				t.Errorf("tfui.hcl = %q", written)
			}
		})
	}
}

func TestVersion_GivenARejectedFileThatDisablesIt_ShouldSaySo(t *testing.T) {
	s := newMemberProject(t, "", nil)
	content := rejectedRoot + "defaults {\n  plugin \"version\" {\n    enabled = false\n  }\n}\n"
	if code, message, stdout := executeBeside(t, s, content, "version", "--ci"); code != 1 || !strings.Contains(message, `plugin "version" is disabled in tfui.hcl`) || stdout != "" {
		t.Errorf("exit %d, message %q, stdout %q, want it disabled", code, message, stdout)
	}
}

func TestVersion_GivenARejectedMemberFile_ShouldStillRun(t *testing.T) {
	s := newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": unterminatedMember})
	if code, message, stdout, _ := runRoot(t, s, false, "version", "--chdir", "m"); code != 0 || !strings.Contains(stdout, "terraform v1.14.0") {
		t.Errorf("exit %d, message %q, stdout %q", code, message, stdout)
	}
}

func TestVersion_GivenAFileThatDoesNotSayWhichBinary_ShouldStop(t *testing.T) {
	for _, content := range []string{"terraform {\n", "terraform {\n  bin = tofu\n}\n", "terraform {\n  bni = \"tofu\"\n}\n"} {
		s := newMemberProject(t, "", nil)
		if code, message, _ := executeBeside(t, s, content, "version", "--ci"); code != 1 || !strings.Contains(message, "tfui.hcl:") {
			t.Errorf("%q: exit %d, message %q, want the error of the file", content, code, message)
		}
	}
}

func TestScaffold_GivenARejectedFile_ShouldAskBeforeItReplacesIt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		key      string
		replaced bool
	}{{"confirmed", "y", true}, {"aborted", "q", false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newMemberProject(t, rejectedRoot, nil)
			root, session, _ := buildRoot()
			root.AddCommand(buildScaffoldCommand(session))
			root.SetArgs([]string{"--project", s.dir, "scaffold", "--force"})
			controller, _, screen := useTerminal(t)
			r := &tuiRun{t: t, controller: controller, screen: screen, done: make(chan error, 1)}
			go func() { r.done <- root.Execute() }()
			waitFor(t, screen, "Select terraform binary")
			r.press("\r", "Detected members")
			r.press("\r", "Preview")
			r.send(tc.key)
			if err := waitForExit(t, r.done, controller, screen); err != nil {
				t.Fatal(err)
			}
			written, err := os.ReadFile(filepath.Join(s.dir, "tfui.hcl"))
			if err != nil {
				t.Fatal(err)
			}
			if replaced := string(written) != rejectedRoot; replaced != tc.replaced {
				t.Errorf("tfui.hcl = %q", written)
			}
		})
	}
}

func TestScaffold_GivenARejectedFileWithoutForce_ShouldKeepIt(t *testing.T) {
	s := newMemberProject(t, "", nil)
	code, message, _ := executeBeside(t, s, rejectedRoot, "scaffold", "--yes")
	if code != 1 || !strings.Contains(message, "already exists (use --force to overwrite)") {
		t.Errorf("exit %d, message %q", code, message)
	}
}

func TestRoot_GivenTFWorkspace_ShouldServeNoFile(t *testing.T) {
	for _, args := range [][]string{
		{"plan", "--ci", "--plan", "plan.json"},
		{"plan", "--json", "--plan", "plan.json"},
		{"state", "--ci", "--state", "state.json"},
		{"output", "--json", "--state", "state.json"},
		{"apply", "--auto-approve", "--ci", "--state", "state.json"},
		{"--state", "state.json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Setenv("TF_WORKSPACE", "prod")
			s := newMemberProject(t, "", nil)
			for name, content := range map[string]string{"plan.json": sessionPlanJSON, "state.json": `{"format_version":"1.0","values":{"root_module":{}}}`} {
				if err := os.WriteFile(filepath.Join(s.dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(s.dir)
			code, message, stdout, drawn := runRoot(t, s, strings.HasPrefix(args[0], "-"), args...)
			if code != 1 || !strings.Contains(message, `TF_WORKSPACE is set to "prod"`) || stdout+drawn != "" {
				t.Errorf("exit %d, message %q, stdout %q, drawn %q, want TF_WORKSPACE refused", code, message, stdout, drawn)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

func TestRoot_GivenTFWorkspaceAndARejectedFile_ShouldNotRunTerraform(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		message string // of the exit 1, or "" for exit 0
	}{
		{[]string{"plan", "--ci"}, "tfui.hcl:"},
		{[]string{"workspace", "show"}, "tfui.hcl:"},
		{[]string{"version", "--ci"}, `TF_WORKSPACE is set to "prod"`},
		{[]string{"help"}, ""},
		{[]string{"completion", "bash"}, ""},
		{[]string{"__complete", "ver"}, ""},
		{[]string{"scaffold", "--force", "--yes"}, ""},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Setenv("TF_WORKSPACE", "prod")
			s := newMemberProject(t, "", nil)
			content := fmt.Sprintf("terraform {\n  bin = %q\n}\nfoo = 1\n", s.bin)
			code, message, _ := executeBeside(t, s, content, tc.args...)
			if refused := tc.message != ""; (code == 1) != refused || (message != "") != refused || !strings.Contains(message, tc.message) {
				t.Errorf("exit %d, message %q, want %q", code, message, tc.message)
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}
