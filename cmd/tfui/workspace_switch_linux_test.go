//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const prodMember = "var \"size\" {\n  value = \"small\"\n}\nworkspace \"prod\" {\n  var \"size\" {\n    value = \"large\"\n  }\n}\n"

// newWorkspaceProject is a project whose fake terraform remembers the workspace of
// each directory, as terraform does. selected gives those that are not on default.
func newWorkspaceProject(t *testing.T, root string, members, selected map[string]string) seededApply {
	t.Helper()
	s := newMemberProject(t, root, members)
	shown, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(s.dir, "shown.json"): string(shown),
		s.bin: "#!/bin/sh\necho \"$(pwd) $*\" >> '" + s.ran + "'\n" + `
current=$(cat .workspace 2>/dev/null || echo default)
case "$1 $2" in
version*) echo '{"terraform_version":"1.14.0"}' ;;
"workspace show") echo "$current" ;;
"workspace list") for w in default prod; do [ $w = "$current" ] && echo "* $w" || echo "  $w"; done ;;
"workspace select"|"workspace new") for last; do :; done; echo "$last" > .workspace ;;
show*) cat '` + filepath.Join(s.dir, "shown.json") + `' ;;
esac` + "\n",
	}
	for dir, workspace := range selected {
		files[filepath.Join(s.dir, dir, ".workspace")] = workspace + "\n"
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// tuiRun is the full TUI on a pseudo-terminal.
type tuiRun struct {
	t          *testing.T
	controller *os.File
	screen     *lockedBuffer
	done       chan error
}

func startTUI(t *testing.T, s seededApply, args ...string) *tuiRun {
	t.Helper()
	root, session, _ := buildRoot()
	root.SetArgs(append([]string{"--project", s.dir, "--terraform-bin", s.bin}, args...))
	controller, terminal, screen := useTerminal(t)
	session.effects = Effects{Stdout: terminal, Stderr: terminal}
	r := &tuiRun{t: t, controller: controller, screen: screen, done: make(chan error, 1)}
	go func() { r.done <- root.Execute() }()
	return r
}

// press types key and waits for the terminal to show text after it.
func (r *tuiRun) press(key, text string) {
	r.t.Helper()
	drawn := len(r.screen.String())
	if _, err := r.controller.WriteString(key); err != nil {
		r.t.Fatal(err)
	}
	waitForAfter(r.t, r.screen, drawn, text)
}

func (r *tuiRun) quit() {
	r.t.Helper()
	if _, err := r.controller.WriteString(keyCtrlC); err != nil {
		r.t.Fatal(err)
	}
	if err := waitForExit(r.t, r.done, r.controller, &lockedBuffer{}); err != nil {
		r.t.Errorf("tfui ended with %v", err)
	}
}

// callsOf returns the logged terraform calls of a verb.
func callsOf(t *testing.T, s seededApply, verb string) (calls []string) {
	t.Helper()
	for _, call := range strings.Split(strings.TrimSpace(s.calls(t)), "\n") {
		if strings.Contains(call, " "+verb+" ") {
			calls = append(calls, call)
		}
	}
	return calls
}

func TestRoot_GivenAMemberFileThatBreaksInTheTUI_ShouldNotChangeTheWorkspace(t *testing.T) {
	for _, tc := range []struct{ name, change string }{{"select and go back", "\r"}, {"select and stay", "s"}, {"create", "n"}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, nil)
			r := startTUI(t, s, "--chdir", "m")
			waitFor(t, r.screen, "Press a key")
			r.press("w", "2 workspace(s)")
			if err := os.WriteFile(filepath.Join(s.dir, "m", "tfui.hcl"), []byte(prodMember+unterminatedMember), 0o600); err != nil {
				t.Fatal(err)
			}

			if tc.change == "n" {
				r.press("n", "New workspace:")
				r.press("x", "x")
				r.press("\r", "check HCL syntax")
			} else {
				r.press("j", "[2/2]")
				r.press(tc.change, "check HCL syntax")
			}
			if got := append(callsOf(t, s, "workspace select"), callsOf(t, s, "workspace new")...); len(got) != 0 {
				t.Fatalf("the refused change called %q", got)
			}
			r.press("q", "Press a key")
			r.press("p", "aws_instance.web")
			r.quit()

			plans := callsOf(t, s, "plan")
			if len(plans) != 1 || !strings.Contains(plans[0], "-var size=small") {
				t.Errorf("plans = %q, want one with the settings of default, where terraform still is", plans)
			}
		})
	}
}

func TestRoot_GivenAWorkspaceSwitchInTheTUI_ShouldPlanWithItsSettings(t *testing.T) {
	s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, nil)
	r := startTUI(t, s, "--chdir", "m")
	waitFor(t, r.screen, "Press a key")
	r.press("w", "2 workspace(s)")
	r.press("j", "[2/2]")
	r.press("\r", "Press a key")
	r.press("p", "aws_instance.web")
	r.quit()

	if got := callsOf(t, s, "workspace select"); len(got) != 1 {
		t.Errorf("workspace select calls = %q, want one", got)
	}
	if plans := callsOf(t, s, "plan"); len(plans) != 1 || !strings.Contains(plans[0], "-var size=large") {
		t.Errorf("plans = %q, want one with the settings of prod", plans)
	}
}
