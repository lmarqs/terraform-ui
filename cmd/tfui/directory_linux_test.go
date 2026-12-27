//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// directoryProject is a kind of project. Its root and its members m and n each set the
// variable where, so a call shows whose settings it got.
type directoryProject struct {
	root        string // tfui.hcl; no file when empty, and then none in the members either
	rootWhere   string // what the root sets for itself
	parallelism string
	lone        string // the member that the TUI starts in when nobody names a directory
	picks       string // the member that the TUI picks after a workspace switch
	several     bool
}

const projectDefaults = "defaults {\n  parallelism = 3\n}\n"

var directoryProjects = map[string]directoryProject{
	"no tfui.hcl":      {parallelism: "10", lone: "."},
	"no members":       {root: projectDefaults, parallelism: "3", lone: ".", picks: "."},
	"one member":       {root: "member \"n\" {}\n" + projectDefaults, parallelism: "3", lone: "n", picks: "n"},
	"several members":  {root: "member \"m\" {}\nmember \"n\" {}\n" + projectDefaults, parallelism: "3", picks: "n", several: true},
	"root as a member": {root: whereSettings("root"), rootWhere: "root", parallelism: "10", lone: ".", picks: "."},
}

func whereSettings(where string) string {
	return fmt.Sprintf("var \"where\" {\n  value = \"%[1]s\"\n}\nworkspace \"prod\" {\n  var \"where\" {\n    value = \"%[1]s-prod\"\n  }\n}\n", where)
}

func (p directoryProject) create(t *testing.T) seededApply {
	t.Helper()
	s := newWorkspaceProject(t, p.root, map[string]string{"m": whereSettings("m"), "n": whereSettings("n")}, nil)
	if p.root == "" {
		for _, dir := range []string{".", "m", "n"} {
			if err := os.Remove(filepath.Join(s.dir, dir, "tfui.hcl")); err != nil {
				t.Fatal(err)
			}
		}
	}
	outside := s.dir + "-out"
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"main.tf": "# outside the project\n", "tfui.hcl": whereSettings("out")} {
		if err := os.WriteFile(filepath.Join(outside, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"to-m": "m", "to-root": "."} {
		if err := os.Symlink(target, filepath.Join(s.dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// plan is the call that terraform must get in dir on workspace.
func (p directoryProject) plan(dir, workspace string) string {
	where := dir
	if dir == "." {
		where = p.rootWhere
	}
	if where != "" && workspace == "prod" {
		where += "-prod"
	}
	if p.root == "" {
		where = ""
	}
	return fmt.Sprintf("in %s: where=%s parallelism=%s", dir, where, p.parallelism)
}

// plansOf describes the plans that terraform got as plan does.
func plansOf(t *testing.T, s seededApply) []string {
	t.Helper()
	var plans []string
	for _, call := range callsOf(t, s, "plan") {
		dir, _, _ := strings.Cut(call, " ")
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		root, err := filepath.EvalSymlinks(s.dir)
		if err != nil {
			t.Fatal(err)
		}
		relative, err := filepath.Rel(root, real)
		if err != nil {
			t.Fatal(err)
		}
		if real == root+"-out" {
			relative = "out"
		}
		where, parallelism := "", ""
		for _, arg := range strings.Fields(call) {
			if value, ok := strings.CutPrefix(arg, "where="); ok {
				where = value
			}
			if value, ok := strings.CutPrefix(arg, "-parallelism="); ok {
				parallelism = value
			}
		}
		plans = append(plans, fmt.Sprintf("in %s: where=%s parallelism=%s", relative, where, parallelism))
	}
	return plans
}

func (r *tuiRun) send(key string) {
	r.t.Helper()
	if _, err := r.controller.WriteString(key); err != nil {
		r.t.Fatal(err)
	}
}

func assertPlans(t *testing.T, s seededApply, want ...string) {
	t.Helper()
	if got := plansOf(t, s); !slices.Equal(got, want) {
		t.Errorf("terraform planned\n%s\nwant\n%s\nof the calls\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), s.calls(t))
	}
}

// TestDirectory_GivenHowItIsNamed_ShouldRunTerraformThereWithItsSettings names the
// directory in each way, in each kind of project. Each form of a path runs in one kind of
// project, since the form and the project are read by different code.
func TestDirectory_GivenHowItIsNamed_ShouldRunTerraformThereWithItsSettings(t *testing.T) {
	type row struct {
		project string
		by      string // the flag, or "" when nobody names a directory
		path    string // ROOT stands for the project directory
		want    string
	}
	var rows []row
	for project := range directoryProjects {
		rows = append(rows, row{project, "", "", "."}, row{project, "chdir", "m", "m"}, row{project, "basedir", "m", "m"},
			row{project, "basedir", "ROOT/m", "m"}, row{project, "chdir", ".", "."}, row{project, "basedir", "ROOT/to-root", "."})
	}
	for _, by := range []string{"chdir", "basedir"} {
		for _, path := range []string{"ROOT/m", "n/../m", "to-m", "ROOT/to-m", "m/", "ROOT/m/"} {
			if by == "chdir" || path != "ROOT/m" {
				rows = append(rows, row{"several members", by, path, "m"})
			}
		}
		rows = append(rows, row{"several members", by, "ROOT-out", "out"}, row{"several members", by, "../BASE-out", "out"})
	}
	for _, r := range rows {
		project := directoryProjects[r.project]
		args := func(s seededApply, verb ...string) []string {
			path := strings.NewReplacer("ROOT", s.dir, "BASE", filepath.Base(s.dir)).Replace(r.path)
			switch r.by {
			case "chdir":
				return append(verb, "--chdir", path)
			case "basedir":
				return append(verb, "--config", "basedir="+path)
			}
			return verb
		}
		name := r.project + "/" + r.by + "=" + strings.ReplaceAll(r.path, "/", "|")

		t.Run(name+"/ci", func(t *testing.T) {
			s := project.create(t)
			code, message, _, _ := runRoot(t, s, false, args(s, "plan", "--ci")...)
			if code != 2 { // terraform's code for a plan with changes
				t.Errorf("exit %d, %s", code, message)
			}
			assertPlans(t, s, project.plan(r.want, "default"))
		})

		t.Run(name+"/verb", func(t *testing.T) {
			s := project.create(t)
			tui := startTUI(t, s, args(s, "plan")...)
			waitFor(t, tui.screen, "auto-apply")
			tui.send(keyCtrlC)
			_ = waitForExit(t, tui.done, tui.controller, tui.screen) // plan reports its changes in the exit code
			assertPlans(t, s, project.plan(r.want, "default"))
		})

		t.Run(name+"/tui", func(t *testing.T) {
			s := project.create(t)
			tui := startTUI(t, s, args(s)...)
			want := r.want
			switch {
			case r.by != "":
				waitFor(t, tui.screen, "Press a key")
			case project.lone != "":
				want = project.lone
				waitFor(t, tui.screen, "Press a key")
			default: // nobody named one and there are several: the picker opens
				waitFor(t, tui.screen, "▸ m")
				want = "m"
				tui.press("\r", "Press a key")
			}
			plans := []string{project.plan(want, "default"), project.plan(want, "prod")}
			tui.press("p", "auto-apply")
			tui.press("q", "Press a key")

			tui.press("w", "2 workspace(s)")
			tui.press("j", "[2/2]")
			tui.press("\r", "Press a key")
			tui.press("p", "auto-apply")
			tui.press("q", "Press a key")

			if project.picks != "" {
				workspace := "default"
				if project.picks == want {
					workspace = "prod" // terraform stays on it
				}
				plans = append(plans, project.plan(project.picks, workspace))
				tui.press("C", "Workspace")
				reads := len(callsOf(t, s, "workspace show"))
				if project.several {
					tui.press("\r", "▸ m")
					tui.press("j", "▸ n")
				}
				drawn := len(tui.screen.String())
				tui.send("\r")
				deadline := time.Now().Add(10 * time.Second)
				for len(callsOf(t, s, "workspace show")) == reads && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
				// No key acts until terraform has answered, and a pick of the same member
				// changes nothing on the screen.
				for !strings.Contains(tui.screen.String()[drawn:], "Press a key") {
					if time.Now().After(deadline) {
						t.Fatalf("the pick did not end; the terminal shows %q", tui.screen.String()[drawn:])
					}
					tui.send("\x1b")
					time.Sleep(50 * time.Millisecond)
				}
				tui.press("p", "auto-apply")
			}
			tui.quit()
			assertPlans(t, s, plans...)
		})
	}
}
