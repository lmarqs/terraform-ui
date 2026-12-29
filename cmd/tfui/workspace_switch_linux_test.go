//go:build linux

package main

import (
	"os"
	"path/filepath"
	"slices"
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
	root, session, extraArgs := buildRoot()
	addVerbs(root, session)
	args, *extraArgs = commandLine(root, append([]string{"--project", s.dir, "--terraform-bin", s.bin}, args...))
	root.SetArgs(args)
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
				r.press("\r", "Unclosed")
			} else {
				r.press("j", "[2/2]")
				r.press(tc.change, "Unclosed")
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

// unnamed holds the ways terraform fails to name the workspace, as shell commands, by the
// text of the error they lead to.
var unnamed = map[string]string{
	"no backend":      "echo 'no backend' >&2; exit 1",
	"printed no name": "echo",
}

// newUnnamedWorkspaceProject is a project whose terraform fails to name the workspace with
// the error reason, and whose member "m" needs it.
func newUnnamedWorkspaceProject(t *testing.T, reason string) (s seededApply, plan, state string) {
	t.Helper()
	s = newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember})
	script := "#!/bin/sh\necho \"$(pwd) $*\" >> '" + s.ran + "'\n" +
		"case \"$1\" in version*) echo '{\"terraform_version\":\"1.14.0\"}' ;; workspace) " + unnamed[reason] + " ;; esac\n"
	if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := func(name string) string {
		path, err := filepath.Abs(filepath.Join("..", "..", "tests", "fixtures", name))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	return s, fixture("plan.json"), fixture("state.json")
}

// assertOnlyAskedTheWorkspace fails when terraform did more than look the workspace up.
func assertOnlyAskedTheWorkspace(t *testing.T, s seededApply) {
	t.Helper()
	for _, call := range strings.Split(strings.TrimSpace(s.calls(t)), "\n") {
		if call != "" && !strings.HasSuffix(call, " version -json") && !strings.HasSuffix(call, " workspace show -no-color") {
			t.Errorf("terraform ran %q", call)
		}
	}
}

func TestRoot_GivenAWorkspaceThatTerraformCannotName_ShouldRunOnlyWhatReadsTheGivenData(t *testing.T) {
	commands := map[string][]string{
		"plan": {"plan"}, "plan json": {"plan", "--json"}, "apply": {"apply", "--auto-approve"}, "risk": {"risk"},
		"state rm": {"state", "rm", "aws_instance.web"}, "state mv": {"state", "mv", "aws_instance.web", "aws_instance.new"},
		"taint": {"taint", "aws_instance.web"}, "untaint": {"untaint", "aws_instance.web"}, "import": {"import", "aws_instance.web", "i-1"},
		"init": {"init"}, "output": {"output"}, "output json": {"output", "--json"}, "validate": {"validate"}, "validate json": {"validate", "--json"},
		"version": {"version"},
	}
	readsPlan := []string{"plan", "plan json", "risk"}
	type run struct{ name, given, reason string }
	var runs []run
	for name := range commands {
		for reason := range unnamed {
			for _, given := range []string{"", "plan", "state", "plan and state"} {
				runs = append(runs, run{name, given, reason})
			}
		}
	}
	for _, tc := range runs {
		t.Run(tc.name+" given "+tc.given+": "+tc.reason, func(t *testing.T) {
			s, plan, state := newUnnamedWorkspaceProject(t, tc.reason)
			args := append(slices.Clone(commands[tc.name]), "--chdir", "m")
			if strings.Contains(tc.given, "plan") {
				args = append(args, "--plan", plan)
			}
			if strings.Contains(tc.given, "state") {
				args = append(args, "--state", state)
			}

			code, message, stdout, _ := runRoot(t, s, false, args...)

			assertOnlyAskedTheWorkspace(t, s)
			if strings.Contains(tc.given, "plan") && slices.Contains(readsPlan, tc.name) {
				if code == 1 || stdout == "" {
					t.Errorf("exit %d message %q stdout %q, want the given plan", code, message, stdout)
				}
				return
			}
			// apply refuses a JSON plan before it looks at the workspace.
			if code != 1 || !strings.Contains(message, tc.reason) && !strings.Contains(message, "a JSON plan cannot be applied") {
				t.Errorf("exit %d message %q, want exit 1 with %q", code, message, tc.reason)
			}
		})
	}
}

func TestWorkspaceCommand_GivenABlankName_ShouldFail(t *testing.T) {
	for _, verb := range []string{"show", "list"} {
		s, _, _ := newUnnamedWorkspaceProject(t, "printed no name")

		code, message, stdout, _ := runRoot(t, s, false, "workspace", verb, "--chdir", "m")

		if code != 1 || !strings.Contains(message, "printed no name") || strings.TrimSpace(stdout) != "" {
			t.Errorf("%s: exit %d message %q stdout %q, want exit 1 and no name", verb, code, message, stdout)
		}
	}
}

func TestRoot_GivenAProjectRootThatBreaksWhileItIsOpen_ShouldNotSelectAWorkspace(t *testing.T) {
	s := newWorkspaceProject(t, prodMember, nil, nil)
	r := startTUI(t, s)
	waitFor(t, r.screen, "Press a key")
	r.press("w", "prod")
	if err := os.WriteFile(filepath.Join(s.dir, "tfui.hcl"), []byte("defaults {\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.press("j", "[2/2]")
	r.press("s", "Unclosed")
	r.quit()

	if calls := s.calls(t); strings.Contains(calls, "workspace select") {
		t.Errorf("terraform ran %q", calls)
	}
}

func TestRoot_GivenARootFileEditedWhileItIsOpen_ShouldUseItsDefaultsAfterASwitch(t *testing.T) {
	for name, member := range map[string]string{"in a member": "m", "in the project root": ""} {
		t.Run(name, func(t *testing.T) {
			head, members, args := "terraform {}\n", map[string]string{}, []string{}
			if member != "" {
				head, members, args = "member \"m\" {}\n", map[string]string{member: prodMember}, []string{"--chdir", member}
			}
			s := newWorkspaceProject(t, head+"defaults {\n  parallelism = 3\n}\n", members, nil)
			edit := func(defaults string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(s.dir, "tfui.hcl"), []byte(head+"defaults {\n"+defaults+"}\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := startTUI(t, s, args...)
			waitFor(t, r.screen, "Press a key")
			r.press("w", "2 workspace(s)")
			r.press("j", "[2/2]")

			edit("  plugin \"rsik\" {}\n")
			r.press("\r", "there is no plugin")
			edit("  parallelism = 7\n  lock_timeout = \"9s\"\n  var_file \"new.tfvars\" {}\n")
			r.press("\r", "Press a key")
			r.press("p", "aws_instance.web")
			r.press("t", "Taint")
			r.press("y", "Tainted aws_instance.web")
			r.press("\x1b", "aws_instance.web") // the plan that follows a taint
			r.quit()

			if got := callsOf(t, s, "workspace select"); len(got) != 1 {
				t.Errorf("workspace select calls = %q, want only the one after the plugin was fixed", got)
			}
			plans := callsOf(t, s, "plan")
			if len(plans) != 2 {
				t.Errorf("plans = %q, want one, and one after the taint", plans)
			}
			for _, plan := range plans {
				if !strings.Contains(plan, "-parallelism=7") || !strings.Contains(plan, "-lock-timeout=9s") || !strings.Contains(plan, "-var-file=new.tfvars") {
					t.Errorf("ran %q, want the edited defaults", plan)
				}
			}
			if taints := callsOf(t, s, "taint"); len(taints) != 1 || !strings.Contains(taints[0], "-lock-timeout=9s") {
				t.Errorf("taints = %q, want one with the edited defaults", taints)
			}
		})
	}
}

func TestRoot_GivenAWorkspaceThatTerraformCannotName_ShouldEndTheTUI(t *testing.T) {
	for _, args := range [][]string{{}, {"--chdir", "m"}, {"plan", "--chdir", "m"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			s, _, _ := newUnnamedWorkspaceProject(t, "no backend")

			code, message, _, _ := runRoot(t, s, true, args...)

			assertOnlyAskedTheWorkspace(t, s)
			want := "Error: terraform does not say which workspace is selected in " + filepath.Join(s.dir, "m") + ": "
			if code != 1 || !strings.HasPrefix(message, want) || !strings.Contains(message, "no backend") {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
		})
	}
}

func TestRoot_GivenDataAndAWorkspaceThatTerraformCannotName_ShouldOnlyReadItInTheTUI(t *testing.T) {
	s, plan, state := newUnnamedWorkspaceProject(t, "no backend")
	files := map[string]string{} // the content of each given file
	for name, fixture := range map[string]string{"plan.json": plan, "state.json": state} {
		data, err := os.ReadFile(fixture)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Join(s.dir, name)] = string(data)
	}
	rename := func(name string) {
		for path, content := range files {
			if err := os.WriteFile(path, []byte(strings.NewReplacer("aws_instance.web", "aws_instance."+name, `"web"`, `"`+name+`"`).Replace(content)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	rename("web")
	r := startTUI(t, s, "--chdir", "m", "--plan", filepath.Join(s.dir, "plan.json"), "--state", filepath.Join(s.dir, "state.json"))
	waitFor(t, r.screen, "Press a key")

	r.press("p", "aws_instance.web")
	rename("reread")
	r.press("\x12", "reread") // ctrl+r
	r.press("q", "Press a key")
	r.press("s", "aws_instance.")
	rename("again")
	r.press("\x12", "again")
	r.press("d", "Remove")
	r.press("y", "no backend")
	r.press("q", "Press a key")
	r.press("v", "no backend")
	r.press("q", "Press a key")
	r.press("o", "no backend")
	r.press("q", "Press a key")
	r.quit()

	assertOnlyAskedTheWorkspace(t, s)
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

func TestRoot_GivenAKeyWhileTheWorkspaceIsRead_ShouldNotActOnIt(t *testing.T) {
	for name, root := range map[string]string{
		"at startup": "member \"m\" {}\n", "after a pick": "member \"m\" {}\nmember \"other\" {}\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newWorkspaceProject(t, root, map[string]string{"m": prodMember}, map[string]string{"m": "prod"})
			script, err := os.ReadFile(s.bin)
			if err != nil {
				t.Fatal(err)
			}
			named := filepath.Join(s.dir, "named")
			slow := "\ncase \"$(pwd) $1\" in */m\\ workspace) while [ ! -e '" + named + "' ]; do sleep 0.01; done ;; esac\n"
			if err := os.WriteFile(s.bin, []byte(strings.Replace(string(script), "\ncurrent=", slow+"current=", 1)), 0o700); err != nil {
				t.Fatal(err)
			}
			r := startTUI(t, s)
			if name == "after a pick" {
				waitFor(t, r.screen, "▸ m")
				r.press("\r", "Reading the selected workspace")
			} else {
				waitFor(t, r.screen, "Reading the selected workspace")
			}

			if _, err := r.controller.WriteString("p"); err != nil {
				t.Fatal(err)
			}
			waitForCall(t, s, "/m workspace show")
			drawn := len(r.screen.String())
			if err := os.WriteFile(named, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			waitForAfter(t, r.screen, drawn, "Press a key")
			if plans := callsOf(t, s, "plan"); len(plans) != 0 {
				t.Fatalf("the early key ran %q", plans)
			}
			r.press("p", "aws_instance.web")
			r.quit()

			if plans := callsOf(t, s, "plan"); len(plans) != 1 || !strings.Contains(plans[0], "/m plan ") || !strings.Contains(plans[0], "-var size=large") {
				t.Errorf("plans = %q, want one in m with the settings of prod", plans)
			}
		})
	}
}

// A Context change ends the input of a verb, so the startup Context has to come first.
func TestVerb_GivenATargetOnANonDefaultWorkspace_ShouldKeepItForEveryPlan(t *testing.T) {
	for _, verb := range []string{"plan", "apply"} {
		t.Run(verb, func(t *testing.T) {
			s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, map[string]string{"m": "prod"})
			r := startTUI(t, s, verb, "--chdir", "m", "--target", "aws_instance.web")
			waitFor(t, r.screen, "auto-apply")
			shown := filepath.Join(s.dir, "shown.json")
			plan, err := os.ReadFile(shown)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(shown, []byte(strings.ReplaceAll(string(plan), "aws_s3_bucket.data", "aws_s3_bucket.replanned")), 0o600); err != nil {
				t.Fatal(err)
			}
			r.press("\x12", "replanned") // ctrl+r

			r.press("a", "Are you sure")
			r.press("y", "Apply complete")
			if _, err := r.controller.WriteString(keyCtrlC); err != nil {
				t.Fatal(err)
			}
			_ = waitForExit(t, r.done, r.controller, r.screen) // plan reports its changes in the exit code

			plans := callsOf(t, s, "plan")
			if len(plans) != 2 {
				t.Fatalf("plans = %q, want the first one and a replan", plans)
			}
			for _, plan := range plans {
				if !strings.Contains(plan, "-target=aws_instance.web") || !strings.Contains(plan, "-var size=large") {
					t.Errorf("ran %q, want the target and the settings of prod", plan)
				}
			}
		})
	}
	t.Run("apply -auto-approve", func(t *testing.T) {
		s := newWorkspaceProject(t, "member \"m\" {}\n", map[string]string{"m": prodMember}, map[string]string{"m": "prod"})

		code, message, _, _ := runRoot(t, s, false, "apply", "--auto-approve", "--chdir", "m", "--target", "aws_instance.web")

		applies := callsOf(t, s, "apply")
		if code != 0 || len(applies) != 1 || !strings.Contains(applies[0], "-target=aws_instance.web") || !strings.Contains(applies[0], "-var size=large") {
			t.Errorf("exit %d message %q applies %q, want one with the target and the settings of prod", code, message, applies)
		}
	})
}
