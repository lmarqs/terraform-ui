//go:build linux

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func writeProjectConfig(t *testing.T, s seededApply, content string) string {
	t.Helper()
	path := filepath.Join(s.dir, "tfui.hcl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// useTerminal makes a pseudo-terminal the process's stdin, stdout and stderr
// and clears the variables that select a headless run, so that a TUI can start.
func useTerminal(t *testing.T) (controller, terminal *os.File, screen *lockedBuffer) {
	t.Helper()
	controller, terminal = openPTY(t)
	screen = &lockedBuffer{}
	go func() { _, _ = io.Copy(screen, controller) }()
	replaceStdin(t, terminal)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = terminal, terminal
	t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr })
	for _, name := range []string{"CI", "CLAUDECODE", "AI_AGENT"} {
		t.Setenv(name, "")
	}
	return controller, terminal, screen
}

// captureProcessStdout collects what the run writes to os.Stdout itself, as the
// workspace and force-unlock commands do.
func captureProcessStdout(t *testing.T) (read func() string) {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = old
		file.Close()
	})
	return func() string {
		data, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestRoot_GivenConfigNobodyReads_ShouldStopBeforeTerraform(t *testing.T) {
	inDefaults := func(block string) string { return "defaults {\n" + block + "}\n" }
	targets := "  plugin \"plan\" {\n    targets = [\"module.vpc\"]\n  }\n"
	targetsError := "3: plugin \"plan\" no longer has a \"targets\" option\n\n" +
		"hint: remove it and use -target or pins; a run with neither covers every resource"
	misspelt := inDefaults("  plugin \"risk\" {\n    threshhold = \"high\"\n  }\n")
	misspeltError := "3: plugin \"risk\" has no option \"threshhold\"\n\nhint: plugin \"risk\" reads enabled, threshold"
	apply := []string{"apply", "--auto-approve"}
	for _, tc := range []struct {
		name     string
		args     []string
		config   string
		want     string // the error after the path of tfui.hcl
		terminal bool   // without the rejection, the run starts a TUI
	}{
		{name: "plan targets, the TUI", config: inDefaults(targets), want: targetsError, terminal: true},
		{name: "plan targets, plan --ci", args: []string{"plan", "--ci"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, plan --json", args: []string{"plan", "--json"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, apply", args: []string{"apply"}, config: inDefaults(targets), want: targetsError, terminal: true},
		{name: "plan targets, apply --auto-approve", args: apply, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets outside defaults", args: apply, config: "\n" + targets, want: targetsError},
		{name: "plan targets, risk --ci", args: []string{"risk", "--ci"}, config: inDefaults(targets), want: targetsError},
		{name: "plan targets, state --ci", args: []string{"state", "--ci"}, config: inDefaults(targets), want: targetsError},

		{name: "plugin outside defaults", args: apply, config: "plugin \"risk\" {\n  threshold = \"high\"\n}\n", want: "1: block \"plugin\" is not read here\n\nhint: move it into defaults { plugin \"risk\" { ... } }"},

		{name: "misspelt option", args: apply, config: misspelt, want: misspeltError},
		{name: "misspelt option, the TUI", config: misspelt, want: misspeltError, terminal: true},
		{name: "misspelt option, plan --ci", args: []string{"plan", "--ci"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, risk --ci", args: []string{"risk", "--ci"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, workspace show", args: []string{"workspace", "show"}, config: misspelt, want: misspeltError},
		{name: "misspelt option, force-unlock --force", args: []string{"force-unlock", "--force", "x"}, config: misspelt, want: misspeltError},
		{
			name: "misspelt option of a disabled plugin", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    enabled = false\n    threshhold = \"high\"\n  }\n"),
			want:   strings.Replace(misspeltError, "3:", "4:", 1),
		},
		{
			name: "option of a plugin that reads none", args: apply,
			config: inDefaults("  plugin \"state\" {\n    sort = \"name\"\n  }\n"),
			want:   "3: plugin \"state\" has no option \"sort\"\n\nhint: plugin \"state\" reads only enabled",
		},
		{
			name: "option tfui sets itself", args: apply,
			config: inDefaults("  plugin \"version\" {\n    tfui_version = \"9.9.9\"\n  }\n"),
			want:   "3: plugin \"version\" has no option \"tfui_version\"\n\nhint: plugin \"version\" reads only enabled",
		},
		{
			name: "unknown plugin", args: apply,
			config: inDefaults("  plugin \"rsk\" {\n    threshold = \"high\"\n  }\n"),
			want: "2: no plugin is called \"rsk\"\n\nhint: plugins are apply, blastradius, chdir, console, context, " +
				"forceunlock, import, init, output, phantom, plan, risk, state, taint, untaint, validate, version, workspace",
		},
		{
			name: "invalid threshold", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    threshold = \"hgih\"\n  }\n"),
			want: "3: plugin \"risk\" rejects option \"threshold\"\n\n" +
				"hint: risk setting threshold must be off, none, low, medium, high or critical",
		},
		{
			name: "threshold as a list", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    threshold = [\"high\"]\n  }\n"),
			want: "3: plugin \"risk\" rejects option \"threshold\"\n\n" +
				"hint: risk setting threshold must be off, none, low, medium, high or critical",
		},
		{
			name: "risk level", args: apply,
			config: inDefaults("  plugin \"risk\" {\n    level = \"high\"\n  }\n"),
			want:   "3: plugin \"risk\" rejects option \"level\"\n\nhint: risk setting level is unsupported; use threshold",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			path := writeProjectConfig(t, s, tc.config)
			code, message, stdout, drawn := runRoot(t, s, tc.terminal, tc.args...)

			want := "Error: " + path + ":" + tc.want + "\n"
			if code != 1 || message != want {
				t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if drawn != "" {
				t.Errorf("a TUI started and drew %d bytes on the terminal", len(drawn))
			}
			if got := s.calls(t); got != "" {
				t.Errorf("terraform ran: %q", got)
			}
		})
	}
}

// runRoot runs tfui in the project of s until it exits. On a terminal a TUI can
// start; drawn is what it draws there.
func runRoot(t *testing.T, s seededApply, terminal bool, args ...string) (code int, message, stdout, drawn string) {
	t.Helper()
	root, session, _ := buildRoot()
	addVerbs(root, session)
	root.SetArgs(append([]string{"--project", s.dir, "--terraform-bin", s.bin}, args...))
	var out, errOut bytes.Buffer
	session.effects = Effects{Stdout: &out, Stderr: &errOut}
	var controller *os.File
	screen := &lockedBuffer{}
	processStdout := func() string { return "" }
	if terminal {
		controller, session.effects.Stderr, screen = useTerminal(t)
	} else {
		processStdout = captureProcessStdout(t)
	}
	done := make(chan error, 1)
	go func() { done <- root.Execute() }()
	code, message = exitStatus(waitForExit(t, done, controller, screen))
	return code, errOut.String() + message, out.String() + processStdout(), screen.String()
}

func addVerbs(root *cobra.Command, session *Session) {
	root.AddCommand(buildPlanCommand(session), buildApplyCommand(session), buildRiskCommand(session), buildStateCommand(session),
		buildWorkspaceCommand(session), buildForceUnlockCommand(session), buildTaintCommand(session), buildUntaintCommand(session),
		buildImportCommand(session), buildInitCommand(session), buildValidateCommand(session), buildOutputCommand(session), buildVersionCommand(session))
}

// newMemberProject is a project with the given members, by path, whose fake terraform
// logs the directory of every call before its arguments.
func newMemberProject(t *testing.T, rootConfig string, members map[string]string) seededApply {
	t.Helper()
	s := newSeededApply(t, sessionPlanJSON)
	writeProjectConfig(t, s, rootConfig)
	files := map[string]string{s.bin: "#!/bin/sh\necho \"$(pwd) $*\" >> '" + s.ran + "'\n" +
		`case "$1" in version) echo '{"terraform_version":"1.14.0"}' ;; workspace) echo default ;; show) cat '` + filepath.Join(s.dir, "shown.json") + `' ;; esac` + "\n"}
	for member, content := range members {
		dir := filepath.Join(s.dir, member)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		files[filepath.Join(dir, "main.tf")] = "# member\n"
		files[filepath.Join(dir, "tfui.hcl")] = content
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

const (
	unterminatedMember = "var_file \"m.tfvars\" {}\nvar \"region\" {\n"
	rootOnlyMember     = "var_file \"m.tfvars\" {}\ndefaults {\n  parallelism = 3\n}\n"
)

func TestRoot_GivenAMemberFileThatDoesNotLoad_ShouldStopBeforeTerraform(t *testing.T) {
	const lone, two = "member \"m\" {}\n", "member \"m\" {}\nmember \"good\" {}\n"
	for _, tc := range []struct {
		name     string
		root     string
		args     []string
		terminal bool // without the rejection, the run starts a TUI
	}{
		{name: "apply --auto-approve", root: two, args: []string{"apply", "--auto-approve", "--chdir", "m"}},
		{name: "apply --auto-approve --json", root: two, args: []string{"apply", "--auto-approve", "--json", "--chdir", "m"}},
		{name: "apply", root: two, args: []string{"apply", "--chdir", "m"}, terminal: true},
		{name: "plan --ci", root: two, args: []string{"plan", "--ci", "--chdir", "m"}},
		{name: "the TUI with --chdir", root: two, args: []string{"--chdir", "m"}, terminal: true},
		{name: "the TUI with a lone member", root: lone, terminal: true},
		{name: "workspace show", root: two, args: []string{"workspace", "show", "--chdir", "m"}},
		{name: "force-unlock --force", root: two, args: []string{"force-unlock", "--force", "x", "--chdir", "m"}},
	} {
		for _, broken := range []struct{ name, content, want string }{
			{"syntax error", unterminatedMember, "2: Unclosed configuration block: "},
			{"root-only block", rootOnlyMember, "2: block \"defaults\" is not allowed in a member's tfui.hcl\n\nhint: move it to the root tfui.hcl\n"},
		} {
			t.Run(tc.name+", "+broken.name, func(t *testing.T) {
				members := map[string]string{"m": broken.content}
				if tc.root == two {
					members["good"] = ""
				}
				s := newMemberProject(t, tc.root, members)

				code, message, stdout, drawn := runRoot(t, s, tc.terminal, tc.args...)

				want := "Error: " + filepath.Join(s.dir, "m", "tfui.hcl") + ":" + broken.want
				if code != 1 || !strings.HasPrefix(message, want) {
					t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
				}
				if stdout != "" {
					t.Errorf("stdout = %q, want none", stdout)
				}
				if drawn != "" {
					t.Errorf("a TUI started and drew %d bytes on the terminal", len(drawn))
				}
				if got := s.calls(t); got != "" {
					t.Errorf("terraform ran: %q", got)
				}
			})
		}
	}
}

func TestRoot_GivenABrokenFileOfAnotherMember_ShouldRun(t *testing.T) {
	s := newMemberProject(t, "member \"m\" {}\nmember \"good\" {}\n", map[string]string{"m": unterminatedMember, "good": ""})
	for _, args := range [][]string{{"apply", "--auto-approve"}, {"workspace", "show"}} {
		code, message, _, _ := runRoot(t, s, false, append(args, "--chdir", "good")...)

		want := filepath.Join(s.dir, "good") + " " + args[0]
		if code != 0 || !strings.Contains(s.calls(t), want) {
			t.Errorf("exit %d message %q terraform calls %q, want %q", code, message, s.calls(t), want)
		}
	}
}

func assertStoppedBeforeTerraform(t *testing.T, s seededApply, terminal bool, want string, args ...string) {
	t.Helper()
	code, message, stdout, drawn := runRoot(t, s, terminal, args...)
	if code != 1 || message != "Error: "+want+"\n" {
		t.Errorf("exit %d message %q, want exit 1 and %q", code, message, want)
	}
	if stdout != "" || drawn != "" {
		t.Errorf("stdout = %q and %d bytes drawn, want none", stdout, len(drawn))
	}
	if got := s.calls(t); got != "" {
		t.Errorf("terraform ran: %q", got)
	}
}

func TestRoot_GivenAConfigLinkWithoutTarget_ShouldStopBeforeTerraform(t *testing.T) {
	for _, linked := range []string{"", "m"} {
		for _, args := range [][]string{{"apply", "--auto-approve"}, {"apply", "--auto-approve", "--json"}, {"workspace", "show"}} {
			t.Run(strings.Join(append(args, "in", "project", linked), " "), func(t *testing.T) {
				s := newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": ""})
				path := filepath.Join(s.dir, linked, "tfui.hcl")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("gone.hcl", path); err != nil {
					t.Fatal(err)
				}

				assertStoppedBeforeTerraform(t, s, false, path+" is a symbolic link to a file that does not exist", append(args, "--chdir", "m")...)
			})
		}
	}
}

func TestRoot_GivenAMalformedWorkspacePattern_ShouldStopBeforeTerraform(t *testing.T) {
	const block = "\nworkspace \"dev-[\" {\n  var \"size\" {\n    value = \"large\"\n  }\n}\n"
	want := ":2: workspace \"dev-[\" is not a valid name or pattern\n\nhint: in a pattern, close [ with ] and do not end with \\"
	for _, args := range [][]string{{"apply", "--auto-approve"}, {"apply", "--auto-approve", "--json"}} {
		s := newMemberProject(t, "", map[string]string{"m": block})
		assertStoppedBeforeTerraform(t, s, false, filepath.Join(s.dir, "m", "tfui.hcl")+want, append(args, "--chdir", "m")...)

		s = newMemberProject(t, block, nil)
		assertStoppedBeforeTerraform(t, s, false, filepath.Join(s.dir, "tfui.hcl")+want, args...)
	}
}

func TestRoot_GivenAMemberFileWithoutARootFile_ShouldStopBeforeTerraform(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		content  string
		terminal bool
	}{
		{name: "apply --auto-approve", args: []string{"apply", "--auto-approve", "--chdir", "m"}, content: "var_file \"m.tfvars\" {}\n"},
		{name: "apply --auto-approve --json", args: []string{"apply", "--auto-approve", "--json", "--chdir", "m"}},
		{name: "a file that does not load", args: []string{"apply", "--auto-approve", "--chdir", "m"}, content: unterminatedMember},
		{name: "basedir", args: []string{"apply", "--auto-approve", "--config", "basedir=m"}},
		{name: "workspace show", args: []string{"workspace", "show", "--chdir", "m"}},
		{name: "force-unlock", args: []string{"force-unlock", "--force", "x", "--chdir", "m"}},
		{name: "the TUI", args: []string{"--chdir", "m"}, terminal: true},
		{name: "the TUI, basedir", args: []string{"--config", "basedir=m"}, terminal: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newMemberProject(t, "", map[string]string{"m": tc.content})
			root := filepath.Join(s.dir, "tfui.hcl")
			if err := os.Remove(root); err != nil {
				t.Fatal(err)
			}

			assertStoppedBeforeTerraform(t, s, tc.terminal, filepath.Join(s.dir, "m", "tfui.hcl")+
				" is not read: a member's file is only read in a project with a root tfui.hcl\n\nhint: create "+root+"; an empty file is enough", tc.args...)
		})
	}
}

func TestRoot_GivenNoConfigFile_ShouldRunInTheChdir(t *testing.T) {
	s := newMemberProject(t, "", map[string]string{"m": ""})
	for _, dir := range []string{"", "m"} {
		if err := os.Remove(filepath.Join(s.dir, dir, "tfui.hcl")); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"apply", "--auto-approve"}, {"workspace", "show"}} {
		code, message, _, _ := runRoot(t, s, false, append(args, "--chdir", "m")...)

		if want := filepath.Join(s.dir, "m") + " " + args[0]; code != 0 || !strings.Contains(s.calls(t), want) {
			t.Errorf("exit %d message %q terraform calls %q, want %q", code, message, s.calls(t), want)
		}
	}
}

func TestRoot_GivenADisabledPlugin_ShouldRefuseItsCommandsBeforeTerraform(t *testing.T) {
	for id, commands := range map[string][][]string{
		"workspace":   {{"workspace", "show"}, {"workspace", "list"}, {"workspace", "select", "x"}, {"workspace", "new", "x"}, {"workspace", "delete", "x"}},
		"forceunlock": {{"force-unlock", "--force", "x"}},
	} {
		for _, args := range commands {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				s := newMemberProject(t, "defaults {\n  plugin \""+id+"\" {\n    enabled = false\n  }\n}\n", nil)

				assertStoppedBeforeTerraform(t, s, false, "plugin \""+id+"\" is disabled in tfui.hcl\n\n"+
					"Remove `enabled = false` from its plugin block, or drop the block entirely", args...)
			})
		}
	}
}

func TestRoot_GivenAChdirThatIsNoMemberDirectory_ShouldSayThatFirst(t *testing.T) {
	s := newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": unterminatedMember})
	if err := os.Remove(filepath.Join(s.dir, "m", "main.tf")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"apply", "--auto-approve"}, {"workspace", "show"}} {
		code, message, _, _ := runRoot(t, s, false, append(args, "--chdir", "m")...)

		if code != 1 || !strings.HasPrefix(message, `Error: chdir "m" has no .tf files`) {
			t.Errorf("%v: exit %d message %q, want the chdir error", args, code, message)
		}
	}
}

func TestRoot_GivenABrokenMemberPickedInTheTUI_ShouldShowTheErrorAndRunNothingThere(t *testing.T) {
	for _, broken := range []struct{ name, content, hint string }{
		{"syntax error", unterminatedMember, "check HCL syntax"},
		{"root-only block", rootOnlyMember, "move it to the root"},
	} {
		t.Run(broken.name, func(t *testing.T) {
			s := newMemberProject(t, "member \"good\" {}\nmember \"m\" {}\n", map[string]string{"good": "", "m": broken.content})
			root, session, _ := buildRoot()
			root.SetArgs([]string{"--project", s.dir, "--terraform-bin", s.bin})
			controller, terminal, screen := useTerminal(t)
			session.effects = Effects{Stdout: terminal, Stderr: terminal}
			press := func(key string) {
				if _, err := controller.WriteString(key); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() { done <- root.Execute() }()

			waitFor(t, screen, "▸ good")
			press("j")
			waitFor(t, screen, "▸ m")
			press("\r")
			waitFor(t, screen, broken.hint)
			press("k")
			drawn := len(screen.String())
			press("\r")
			waitForAfter(t, screen, drawn, "Press a key")
			drawn = len(screen.String())
			press("s")
			waitForCall(t, s, filepath.Join(s.dir, "good")+" show ")
			// ctrl+c while terraform runs would end tfui with 130.
			waitForAfter(t, screen, drawn, "Error")
			press(keyCtrlC)

			select {
			case err := <-done:
				if err != nil {
					t.Errorf("tfui ended with %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("tfui did not exit; the terminal shows %q", screen.String())
			}
			if got := s.calls(t); strings.Contains(got, filepath.Join(s.dir, "m")+" ") {
				t.Errorf("terraform ran in the refused member: %q", got)
			}
		})
	}
}

func TestRoot_GivenALoneMemberThatBreaksUnderAView_ShouldRunNothingWhenItIsPickedAgain(t *testing.T) {
	for _, tc := range []struct{ name, key, shown, shows, then string }{
		{"plan that a pin made stale", "p", "plan.json", "aws_instance.web", " "},
		{"state", "s", "state.json", "aws_instance.web", ""},
		{"state that failed to load", "s", "", "Error", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newMemberProject(t, "member \"m\" {}\n", map[string]string{"m": ""})
			if tc.shown != "" {
				shown, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", tc.shown))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(s.dir, "shown.json"), shown, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			root, session, _ := buildRoot()
			root.SetArgs([]string{"--project", s.dir, "--terraform-bin", s.bin})
			controller, terminal, screen := useTerminal(t)
			session.effects = Effects{Stdout: terminal, Stderr: terminal}
			press := func(keys string) (drawn int) {
				drawn = len(screen.String())
				if _, err := controller.WriteString(keys); err != nil {
					t.Fatal(err)
				}
				return drawn
			}
			done := make(chan error, 1)
			go func() { done <- root.Execute() }()

			waitFor(t, screen, "Press a key")
			press(tc.key)
			waitFor(t, screen, tc.shows)
			if tc.then != "" {
				waitForAfter(t, screen, press(tc.then), "[*]")
			}
			if err := os.WriteFile(filepath.Join(s.dir, "m", "tfui.hcl"), []byte(unterminatedMember), 0o600); err != nil {
				t.Fatal(err)
			}
			before := s.calls(t)
			// Keys that arrive together are read as one, which the command bar ignores.
			for i, key := range ":chdir" {
				waitForAfter(t, screen, press(string(key)), ":chdir"[:i+1])
			}
			waitForAfter(t, screen, press("\r"), "check HCL syntax")
			// Validate runs next and waits for the directory, so a call that the refusal
			// started is logged before it.
			waitForAfter(t, screen, press("q"), "Press a key")
			drawn := press("v")
			waitForCall(t, s, " validate ")
			waitForAfter(t, screen, drawn, "Error")
			press(keyCtrlC)
			if err := waitForExit(t, done, controller, &lockedBuffer{}); err != nil {
				t.Errorf("tfui ended with %v", err)
			}

			after := strings.TrimPrefix(s.calls(t), before)
			for _, call := range []string{"/m plan ", "/m show "} {
				if strings.Contains(after, call) {
					t.Errorf("terraform calls after the refusal = %q, want no%s", after, strings.TrimPrefix(call, "/m"))
				}
			}
		})
	}
}

// waitForAfter waits for text in what the terminal shows after its first drawn bytes.
func waitForAfter(t *testing.T, screen *lockedBuffer, drawn int, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(screen.String()[drawn:], text) {
		if time.Now().After(deadline) {
			t.Fatalf("the terminal never showed %q; it got:\n%q", text, screen.String()[drawn:])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForCall(t *testing.T, s seededApply, call string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(s.calls(t), call) {
		if time.Now().After(deadline) {
			t.Fatalf("terraform calls = %q, want %q", s.calls(t), call)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForExit returns the error of a run that ends by itself or that the caller ended.
// It presses no key, because one could arrive before what the run ends with.
func waitForExit(t *testing.T, done <-chan error, controller *os.File, screen *lockedBuffer) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		shown := screen.String()
		_, _ = controller.WriteString(keyCtrlC) // so that the TUI does not outlive the test
		<-done
		t.Fatalf("tfui did not exit; the terminal shows %q", shown)
		return nil
	}
}

func TestApplyCommand_GivenAutoApprove_ShouldPassExactlyTheTargetFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{name: "no --target"},
		{name: "--target", args: []string{"--target", "aws_instance.web"}, want: []string{"-target=aws_instance.web"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, sessionPlanJSON)
			writeProjectConfig(t, s, "defaults {\n  plugin \"plan\" {}\n}\n")

			code, message, _ := runSeededApplyCLI(t, s, append([]string{"--auto-approve"}, tc.args...)...)

			calls := s.calls(t)
			if code != 0 || !strings.Contains("\n"+calls, "\napply ") {
				t.Fatalf("exit %d message %q terraform calls %q, want an apply", code, message, calls)
			}
			var got []string
			for _, arg := range strings.Fields(calls) {
				if strings.Contains(arg, "-target") {
					got = append(got, arg)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("terraform calls = %q, want exactly the target flags %q", calls, tc.want)
			}
		})
	}
}
