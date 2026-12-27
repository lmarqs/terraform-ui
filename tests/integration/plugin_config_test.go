//go:build integration

package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginConfig_GivenPlanTargets_ShouldExitBeforeTerraform(t *testing.T) {
	block := "plugin \"plan\" {\n  targets = [\"terraform_data.scoped\"]\n}\n"
	for _, tc := range []struct {
		name            string
		args            []string
		outsideDefaults bool
	}{
		{name: "no command"},
		{name: "plan -ci", args: []string{"plan", "-ci"}},
		{name: "plan -json", args: []string{"plan", "-json"}},
		{name: "apply -auto-approve", args: []string{"apply", "-auto-approve"}},
		{name: "apply -auto-approve, outside defaults", args: []string{"apply", "-auto-approve"}, outsideDefaults: true},
		{name: "risk -ci", args: []string{"risk", "-ci"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := "defaults {\n" + block + "}\n"
			if tc.outsideDefaults {
				config = block
			}
			project, ran := projectWithFakeTerraform(t, config)
			configPath := filepath.Join(project, "tfui.hcl")

			stdout, stderr, err := runTfui(append(tc.args, "-project", project)...)

			if !isExitCode(err, 1) {
				t.Errorf("tfui ended with %v, want exit code 1", err)
			}
			for _, want := range []string{configPath, `"targets"`, "-target", "pins"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want %q in it", stderr, want)
				}
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if calls, err := os.ReadFile(ran); !os.IsNotExist(err) {
				t.Errorf("terraform ran: %q (read error %v)", calls, err)
			}
		})
	}
}

func TestPluginConfig_GivenBlockNobodyReads_ShouldExitBeforeTerraform(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string // starts on line 5 of tfui.hcl
		want   string // the error after the path of tfui.hcl
	}{
		{
			name:   "plugin outside defaults",
			config: "plugin \"risk\" {\n  threshold = \"high\"\n}\n",
			want:   "5: block \"plugin\" is not read here\n\nhint: move it into defaults { plugin \"risk\" { ... } }",
		},
		{
			name:   "misspelt option",
			config: "defaults {\n  plugin \"risk\" {\n    threshhold = \"high\"\n  }\n}\n",
			want:   "7: plugin \"risk\" has no option \"threshhold\"\n\nhint: plugin \"risk\" reads enabled, threshold",
		},
		{
			name:   "unknown plugin",
			config: "defaults {\n  plugin \"rsk\" {\n    threshold = \"high\"\n  }\n}\n",
			want: "6: no plugin is called \"rsk\"\n\nhint: plugins are apply, blastradius, chdir, console, context, forceunlock, " +
				"import, init, output, phantom, plan, risk, state, taint, untaint, validate, version, workspace",
		},
		{
			name:   "invalid threshold",
			config: "defaults {\n  plugin \"risk\" {\n    threshold = \"hgih\"\n  }\n}\n",
			want: "7: plugin \"risk\" rejects option \"threshold\"\n\n" +
				"hint: risk setting threshold must be off, none, low, medium, high or critical",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, ran := projectWithFakeTerraform(t, tc.config)

			stdout, stderr, err := runTfui("apply", "-auto-approve", "-project", project)

			if !isExitCode(err, 1) {
				t.Errorf("tfui ended with %v, want exit code 1", err)
			}
			if want := "Error: " + filepath.Join(project, "tfui.hcl") + ":" + tc.want + "\n"; stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if calls, err := os.ReadFile(ran); !os.IsNotExist(err) {
				t.Errorf("terraform ran: %q (read error %v)", calls, err)
			}
		})
	}
}

func TestMemberConfig_GivenAFileThatDoesNotLoad_ShouldExitBeforeTerraform(t *testing.T) {
	for _, tc := range []struct{ name, member, want string }{
		{
			name:   "root-only block",
			member: "var_file \"m.tfvars\" {}\ndefaults {\n  parallelism = 3\n}\n",
			want:   "2: block \"defaults\" is not allowed in a member's tfui.hcl\n\nhint: move it to the root tfui.hcl\n",
		},
		{
			name:   "syntax error",
			member: "var_file \"m.tfvars\" {}\nvar \"region\" {\n",
			want:   "2: Unclosed configuration block: ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, ran := projectWithFakeTerraform(t, "member \"m\" {}\nmember \"other\" {}\n")
			member := filepath.Join(project, "m")
			if err := os.Mkdir(member, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{"main.tf": "# never read\n", "tfui.hcl": tc.member} {
				if err := os.WriteFile(filepath.Join(member, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			stdout, stderr, err := runTfui("apply", "-auto-approve", "-chdir", "m", "-project", project)

			if !isExitCode(err, 1) {
				t.Errorf("tfui ended with %v, want exit code 1", err)
			}
			if want := "Error: " + filepath.Join(member, "tfui.hcl") + ":" + tc.want; !strings.HasPrefix(stderr, want) {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if calls, err := os.ReadFile(ran); !os.IsNotExist(err) {
				t.Errorf("terraform ran: %q (read error %v)", calls, err)
			}
		})
	}
}

// projectWithFakeTerraform writes a project whose terraform only appends its
// arguments to the file ran. config follows a terraform block of four lines.
func projectWithFakeTerraform(t *testing.T, config string) (project, ran string) {
	t.Helper()
	project = t.TempDir()
	bin := filepath.Join(project, "terraform.sh")
	ran = filepath.Join(project, "ran.log")
	for path, content := range map[string]string{
		bin:                                "#!/bin/sh\necho \"$@\" >> '" + ran + "'\n",
		filepath.Join(project, "main.tf"):  "# never read\n",
		filepath.Join(project, "tfui.hcl"): fmt.Sprintf("terraform {\n  bin = %q\n}\n\n%s", bin, config),
	} {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return project, ran
}

// TestPluginConfig_Disabled_ShouldRefuseTheCommand keeps `enabled = false` from
// producing a silent success: the plugin is absent from the registry, so there
// is nothing to run.
func TestPluginConfig_Disabled_ShouldRefuseTheCommand(t *testing.T) {
	project := copyFixtureWithoutInit(t, "plugin-config")
	initInDir(t, filepath.Join(project, "envs", "demo"))

	stdout, stderr, err := runTfui("state", "-project", project, "-chdir", "envs/demo", "-ci")
	if err == nil {
		t.Fatalf("expected a failure for a disabled plugin\nstdout: %q\nstderr: %q", stdout, stderr)
	}
	if !strings.Contains(stderr, "disabled in tfui.hcl") {
		t.Errorf("expected the error to name the disabled plugin, got: %q", stderr)
	}
}
