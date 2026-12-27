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
func TestRoot_GivenTerraformAlreadyOnAWorkspace_ShouldPlanWithItsSettings(t *testing.T) {
	lone := map[string]string{"m": prodMember}
	two := map[string]string{"good": "", "m": prodMember}
	for _, tc := range []struct {
		name     string
		root     string
		members  map[string]string
		selected string
		args     []string
		pick     bool
	}{
		{name: "--chdir", root: "member \"m\" {}\n", members: lone, selected: "m", args: []string{"--chdir", "m"}},
		{name: "lone member", root: "member \"m\" {}\n", members: lone, selected: "m"},
		{name: "picked member", root: "member \"good\" {}\nmember \"m\" {}\n", members: two, selected: "m", pick: true},
		{name: "project root", root: prodMember, selected: "."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWorkspaceProject(t, tc.root, tc.members, map[string]string{tc.selected: "prod"})
			r := startTUI(t, s, tc.args...)
			if tc.pick {
				waitFor(t, r.screen, "▸ good")
				r.press("j", "▸ m")
				r.press("\r", "Press a key")
			} else {
				waitFor(t, r.screen, "Press a key")
			}
			r.press("p", "aws_instance.web")
			r.quit()

			dir := filepath.Join(s.dir, tc.selected)
			plans := callsOf(t, s, "plan")
			if len(plans) != 1 || !strings.HasPrefix(plans[0], dir+" plan ") || !strings.Contains(plans[0], "-var size=large") {
				t.Errorf("plans = %q, want one in %s with the settings of prod", plans, dir)
			}
			if !strings.Contains(r.screen.String(), "prod") {
				t.Errorf("the header never showed prod")
			}
		})
	}
}

// Without the name of the workspace, tfui cannot tell which settings a member needs.
func TestRoot_GivenAWorkspaceThatTerraformCannotName_ShouldStopWhenTheSettingsDependOnIt(t *testing.T) {
	for _, tc := range []struct {
		name, member string
		terminal     bool
		args         []string
		code         int
	}{
		{name: "headless", member: prodMember, args: []string{"apply", "--auto-approve", "--chdir", "m"}, code: 1},
		{name: "the TUI", member: prodMember, terminal: true, args: []string{"--chdir", "m"}, code: 1},
		{name: "the TUI of a verb", member: prodMember, terminal: true, args: []string{"plan", "--chdir", "m"}, code: 1},
		{name: "no workspace blocks", args: []string{"apply", "--auto-approve", "--chdir", "m"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": tc.member})
			script := "#!/bin/sh\necho \"$(pwd) $*\" >> '" + s.ran + "'\n" +
				"case \"$1\" in version*) echo '{\"terraform_version\":\"1.14.0\"}' ;; workspace) echo 'no backend' >&2; exit 1 ;; esac\n"
			if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}

			code, message, _, _ := runRoot(t, s, tc.terminal, tc.args...)

			if code != tc.code {
				t.Errorf("exit %d message %q, want exit %d", code, message, tc.code)
			}
			ran := len(callsOf(t, s, "apply")) + len(callsOf(t, s, "plan"))
			if tc.code == 0 && ran != 1 || tc.code != 0 && ran != 0 {
				t.Errorf("terraform calls %q", s.calls(t))
			}
			if tc.code != 0 && (!strings.Contains(message, filepath.Join("m", "tfui.hcl")+" depend on the workspace") || !strings.Contains(message, "no backend")) {
				t.Errorf("message = %q, want the file and terraform's error", message)
			}
		})
	}
}

func TestRoot_GivenAChdirAndAPlanFile_ShouldShowThatPlan(t *testing.T) {
	s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, map[string]string{"m": "prod"})
	r := startTUI(t, s, "--chdir", "m", "--plan", filepath.Join(s.dir, "shown.json"))
	waitFor(t, r.screen, "Press a key")
	r.press("p", "aws_instance.web")
	r.quit()

	if plans := callsOf(t, s, "plan"); len(plans) != 0 {
		t.Errorf("tfui ran %q instead of showing the plan it was given", plans)
	}
}
