package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fileErrorCase struct {
	name    string
	hcl     string
	line    int
	message string
	hint    string
}

func assertFileErrors(t *testing.T, tests []fileErrorCase, load func(dir string) error) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeHCL(t, dir, tt.hcl)

			err := load(dir)

			var fileErr *FileError
			if !errors.As(err, &fileErr) {
				t.Fatalf("error = %v (%T), want a *FileError", err, err)
			}
			path := filepath.Join(dir, "tfui.hcl")
			want := fmt.Sprintf("%s:%d: %s", path, tt.line, strings.ReplaceAll(tt.message, "%FILE%", path))
			if tt.hint != "" {
				want += "\n\nhint: " + tt.hint
			}
			if err.Error() != want {
				t.Errorf("error =\n%s\nwant\n%s", err, want)
			}
		})
	}
}

func TestLoadRoot_GivenUnreadSetting_ShouldNameFileLineAndPlace(t *testing.T) {
	const (
		toDefaults = "move it into defaults { ... }"
		toMember   = "move it into the member's own tfui.hcl"
		rootReads  = "the root tfui.hcl reads terraform, member and defaults blocks"
		noVars     = "Variables not allowed: Variables may not be used here."
		quotes     = "put the value in quotes"
	)
	assertFileErrors(t, []fileErrorCase{
		{"plugin", "terraform {}\nplugin \"risk\" {\n  enabled = false\n}", 2, `block "plugin" is not read here`, `move it into defaults { plugin "risk" { ... } }`},
		{"plugin without a label", "terraform {}\nplugin {}", 2, `block "plugin" is not read here`, `move it into defaults { plugin "<id>" { ... } }`},
		{"parallelism", "terraform {}\nparallelism = 5", 2, `argument "parallelism" is not read here`, toDefaults},
		{"lock", "terraform {}\nlock = false", 2, `argument "lock" is not read here`, toDefaults},
		{"risk_policy", "terraform {}\nrisk_policy = \"p.rego\"", 2, `argument "risk_policy" is not read here`, toDefaults},
		{"bin", "member \"a\" {}\nbin = \"tofu\"", 2, `argument "bin" is not read here`, "move it into terraform { ... }"},
		{"var_file", "terraform {}\nvar_file \"a.tfvars\" {}", 2, `block "var_file" is not read here`, "move it into defaults { ... }, or into the member's own tfui.hcl"},
		{"var", "terraform {}\nvar \"region\" { value = \"x\" }", 2, `block "var" is not read here`, toMember},
		{"workspace", "terraform {}\nworkspace \"prod\" {}", 2, `block "workspace" is not read here`, toMember},
		{"lock_timeout", "terraform {}\nlock_timeout = \"30s\"", 2, `argument "lock_timeout" is not read here`, "move it into defaults { ... }, or into a workspace block of the member's tfui.hcl"},
		{"unknown block", "terraform {}\nchdir {}", 2, `block "chdir" is not read here`, rootReads},
		{"unknown argument", "terraform {}\ncolor = true", 2, `argument "color" is not read here`, rootReads},
		{"a root block written as an argument", "member = [\"a\"]", 1, `argument "member" is not read here`, rootReads},
		{"the first of several in source order", "terraform {}\nchdir {}\nlock = true\nbin = \"tofu\"\nplugin \"risk\" {}", 2, `block "chdir" is not read here`, rootReads},

		{"only member: plugin", "var_file \"a.tfvars\" {}\nplugin \"risk\" {}", 2, `block "plugin" is not read here`, `move it into defaults { plugin "risk" { ... } }`},
		{"only member: a member block written as an argument", "var_file = \"a.tfvars\"", 1, `argument "var_file" is not read here`, "move it into defaults { ... }, or into the member's own tfui.hcl"},
		{"only member: risk_policy", "var_file \"a.tfvars\" {}\nrisk_policy = \"p.rego\"", 2, `argument "risk_policy" is not read here`, toDefaults},
		{"only member: risk_policy in a workspace", "workspace \"prod\" {\n  risk_policy = \"p.rego\"\n}\nlock = true", 2, `argument "risk_policy" is not read here`, toDefaults},
		{"only member: bad workspace argument", "workspace \"prod\" {\n  color = 1\n}", 2, `Unsupported argument: An argument named "color" is not expected here.`, ""},

		{"terraform argument", "terraform {\n  version = \"1\"\n}", 2, `Unsupported argument: An argument named "version" is not expected here.`, ""},
		{"second terraform block", "terraform {}\nterraform {}", 2, "Duplicate terraform block: Only one terraform block is allowed. Another was defined at %FILE%:1,1-10.", ""},
		{"member argument", "member \"a\" {\n  bin = \"tofu\"\n}", 2, `Unsupported argument: An argument named "bin" is not expected here.`, ""},
		{"member block", "member \"a\" {\n  var_file \"x\" {}\n}", 2, `Unsupported block type: Blocks of type "var_file" are not expected here.`, ""},
		{"defaults argument", "defaults {\n  color = 1\n}", 2, `Unsupported argument: An argument named "color" is not expected here.`, ""},
		{"defaults block", "defaults {\n  chdir {}\n}", 2, `Unsupported block type: Blocks of type "chdir" are not expected here.`, ""},
		{"first of several defaults arguments", "defaults {\n  aa = 1\n  bb = 1\n  cc = 1\n  dd = 1\n}", 2, `Unsupported argument: An argument named "aa" is not expected here.`, ""},
		{"defaults var_file argument", "defaults {\n  var_file \"a\" {\n    x = 1\n  }\n}", 3, `Unsupported argument: An argument named "x" is not expected here.`, ""},
		{"defaults lock_timeout number", "defaults {\n  lock_timeout = 30\n}", 2, `argument "lock_timeout" must be a string`, "put the value in quotes"},

		{"plugin nested block", "defaults {\n  plugin \"risk\" {\n    nested \"x\" {}\n  }\n}", 3, `Unexpected "nested" block: Blocks are not allowed here.`, ""},
		{"plugin option unquoted", "defaults {\n  plugin \"risk\" {\n    label     = \"ok\"\n    threshold = high\n  }\n}", 4, `plugin "risk" option "threshold": ` + noVars, quotes},
		{"plugin option template", "defaults {\n  plugin \"risk\" {\n    threshold = \"a-${high}\"\n  }\n}", 3, `plugin "risk" option "threshold": ` + noVars, ""},
		{"plugin option list with an unquoted word", "defaults {\n  plugin \"risk\" {\n    threshold = [\n      high\n    ]\n  }\n}", 4, `plugin "risk" option "threshold": ` + noVars, ""},
		{"plugin enabled wrong type", "defaults {\n  plugin \"risk\" {\n    enabled = \"maybe\"\n  }\n}", 3, `argument "enabled": Unsuitable value type: Unsuitable value: a bool is required`, ""},
		{"plugin enabled unquoted", "defaults {\n  plugin \"risk\" {\n    enabled = maybe\n  }\n}", 3, `argument "enabled": ` + noVars, ""},
		{"lock wrong type", "defaults {\n  lock = \"x\"\n}", 2, `argument "lock": Unsuitable value type: Unsuitable value: a bool is required`, ""},
		{"lock unquoted", "defaults {\n  lock = yes\n}", 2, `argument "lock": ` + noVars, ""},
		{"parallelism wrong type", "defaults {\n  parallelism = \"many\"\n}", 2, `argument "parallelism": Unsuitable value type: Unsuitable value: a number is required`, ""},
		{"defaults lock_timeout unquoted", "defaults {\n  lock_timeout = soon\n}", 2, `argument "lock_timeout": ` + noVars, quotes},
		{"bin wrong type", "terraform {\n  bin = [\"tofu\"]\n}", 2, `argument "bin": Unsuitable value type: Unsuitable value: string required, but have tuple`, ""},
		{"bin null", "terraform {\n  bin = null\n}", 2, `argument "bin": Unsuitable value type: Unsuitable value: null value is not allowed`, ""},
		{"bin empty", "terraform {\n  bin = \"\"\n}", 2, `argument "bin" is empty`, "remove it to run terraform from your PATH"},
		{"parallelism negative", "defaults {\n  parallelism = -1\n}", 2, `argument "parallelism" must not be negative`, "terraform takes 1 or more, and 0 for its default of 10"},
		{"parallelism null", "defaults {\n  parallelism = null\n}", 2, `argument "parallelism": Unsuitable value type: Unsuitable value: null value is not allowed`, ""},
		{"lock null", "defaults {\n  lock = null\n}", 2, `argument "lock" has no value`, "remove it, or give it true or false"},
		{"plugin enabled null", "defaults {\n  plugin \"risk\" {\n    enabled = null\n  }\n}", 3, `argument "enabled" has no value`, "remove it, or give it true or false"},
		{"defaults lock_timeout empty", "defaults {\n  lock_timeout = \"\"\n}", 2, `argument "lock_timeout" is empty`, `remove it, or give a duration such as "30s"`},
		{"bin unquoted", "terraform {\n  bin = tofu\n}", 2, `argument "bin": ` + noVars, quotes},

		{"var in defaults", "defaults {\n  var \"a\" { value = \"x\" }\n}", 2, `block "var" is not read here`, toMember},
		{"workspace in defaults", "defaults {\n  color = 1\n  workspace \"prod\" {}\n}", 3, `block "workspace" is not read here`, toMember},
		{"bin in defaults", "defaults {\n  bin = \"tofu\"\n}", 2, `argument "bin" is not read here`, "move it into terraform { ... }"},
		{"second block of a plugin", "defaults {\n  plugin \"risk\" {}\n  plugin \"plan\" {}\n  plugin \"risk\" {}\n}", 4, `plugin "risk" is configured twice`, "merge it with the block on line 2"},

		{"syntax", "terraform {\n  bin = \"terraform\"\n  this is {{{{ not valid\n}", 3, "Argument or block definition required: An argument or block definition is required here.", "check HCL syntax in tfui.hcl"},
	}, func(dir string) error { _, err := LoadRoot(dir); return err })
}

func TestLoadChild_GivenUnreadSetting_ShouldNameFileLineAndPlace(t *testing.T) {
	const (
		toRoot  = "move it to the root tfui.hcl"
		noVars  = "Variables not allowed: Variables may not be used here."
		noValue = `Missing required argument: The argument "value" is required, but no definition was found.`
		quotes  = "put the value in quotes"
	)
	pluginHint := func(id string) string {
		return fmt.Sprintf("configure it in defaults { plugin %q { ... } } in the root tfui.hcl", id)
	}
	assertFileErrors(t, []fileErrorCase{
		{"terraform", "var_file \"a\" {}\nterraform {}", 2, `block "terraform" is not allowed in a member's tfui.hcl`, toRoot},
		{"member", "var_file \"a\" {}\nmember \"x\" {}", 2, `block "member" is not allowed in a member's tfui.hcl`, toRoot},
		{"defaults", "var_file \"a\" {}\ndefaults {}", 2, `block "defaults" is not allowed in a member's tfui.hcl`, toRoot},
		{"plugin", "var_file \"a\" {}\nplugin \"risk\" {}", 2, `block "plugin" is not allowed in a member's tfui.hcl`, pluginHint("risk")},
		{"plugin in a workspace", "workspace \"prod\" {\n  lock_timeout = \"30s\"\n  plugin \"phantom\" {}\n}", 3, `block "plugin" is not allowed in a member's tfui.hcl`, pluginHint("phantom")},
		{"plugin in a workspace without a label", "workspace \"prod\" {\n  plugin {}\n}", 2, "Missing name for plugin: All plugin blocks must have 1 labels (name).", ""},
		{"plugin in a workspace with two labels", "workspace \"prod\" {\n  plugin \"a\" \"b\" {}\n}", 2, "Extraneous label for plugin: Only 1 labels (name) are expected for plugin blocks.", ""},
		{"unknown block", "\nchdir {}", 2, `Unsupported block type: Blocks of type "chdir" are not expected here.`, ""},
		{"unknown argument", "\ncolor = 1", 2, `Unsupported argument: An argument named "color" is not expected here.`, ""},

		{"workspace argument", "workspace \"prod\" {\n  lock_timeout = \"30s\"\n  color = 1\n}", 3, `Unsupported argument: An argument named "color" is not expected here.`, ""},
		{"workspace block", "workspace \"prod\" {\n  chdir {}\n}", 2, `Unsupported block type: Blocks of type "chdir" are not expected here.`, ""},
		{"lock_timeout number", "workspace \"prod\" {\n  lock_timeout = 30\n}", 2, `argument "lock_timeout" must be a string`, quotes},
		{"lock_timeout empty", "workspace \"prod\" {\n  lock_timeout = \"\"\n}", 2, `argument "lock_timeout" is empty`, `remove it, or give a duration such as "30s"`},
		{"workspace without a name", "\nworkspace \"\" {}", 2, `workspace "" matches no workspace`, `name a workspace, or give a pattern such as "dev-*"`},
		{"lock_timeout unquoted", "workspace \"prod\" {\n  lock_timeout = soon\n}", 2, `argument "lock_timeout": ` + noVars, quotes},

		{"lock", "\nlock = true", 2, `argument "lock" is not read here`, "move it into defaults { ... } in the root tfui.hcl"},
		{"parallelism", "\nparallelism = 5", 2, `argument "parallelism" is not read here`, "move it into defaults { ... } in the root tfui.hcl"},
		{"bin", "\nbin = \"tofu\"", 2, `argument "bin" is not read here`, "move it into terraform { ... } in the root tfui.hcl"},
		{"lock_timeout at the top level", "\nlock_timeout = \"30s\"", 2, `argument "lock_timeout" is not read here`, "move it into a workspace block"},

		{"second workspace of a name", "workspace \"p\" {}\nworkspace \"q\" {}\nworkspace \"p\" {}", 3, `workspace "p" is configured twice`, "merge it with the block on line 1"},
		{"second var of a name", "var \"a\" { value = \"1\" }\nvar \"a\" { value = \"2\" }", 2, `var "a" is configured twice`, "remove one; the other is on line 1"},
		{"second var of a name in a workspace", "workspace \"p\" {\n  var \"a\" { value = \"1\" }\n  var \"a\" { value = \"2\" }\n}", 3, `var "a" is configured twice`, "remove one; the other is on line 2"},

		{"var without a value", "\nvar \"a\" {}", 2, noValue, ""},
		{"var number", "var \"a\" {\n  value = 42\n}", 2, `argument "value" must be a string`, quotes},
		{"var null", "var \"a\" {\n  value = null\n}", 2, `argument "value" must be a string`, quotes},
		{"var unquoted", "var \"a\" {\n  value = east\n}", 2, `argument "value": ` + noVars, quotes},
		{"var argument", "var \"a\" {\n  value = \"x\"\n  extra = 1\n}", 3, `Unsupported argument: An argument named "extra" is not expected here.`, ""},
		{"var in a workspace", "workspace \"prod\" {\n  var \"a\" {\n    value = 42\n  }\n}", 3, `argument "value" must be a string`, quotes},
		{"var_file argument", "var_file \"a\" {\n  optional = true\n}", 2, `Unsupported argument: An argument named "optional" is not expected here.`, ""},
		{"var_file argument in a workspace", "workspace \"prod\" {\n  var_file \"a\" {\n    x = 1\n  }\n}", 3, `Unsupported argument: An argument named "x" is not expected here.`, ""},

		{"syntax", "\nvar \"a\" {{", 2, "Argument or block definition required: An argument or block definition is required here.", "check HCL syntax in tfui.hcl"},
	}, func(dir string) error { _, err := loadChild(dir); return err })
}

func TestLoadChild_GivenOneNameAtTwoLevels_ShouldLetTheMoreSpecificWin(t *testing.T) {
	dir := t.TempDir()
	writeHCL(t, dir, `var "region" { value = "top" }
workspace "prod-*" {
  var "region" { value = "glob" }
}
workspace "prod-eu" {
  var "region" { value = "exact" }
}`)

	child, err := loadChild(dir)
	if err != nil {
		t.Fatalf("LoadChild() error = %v", err)
	}

	for workspace, want := range map[string]string{"": "top", "prod-us": "glob", "prod-eu": "exact"} {
		if got := Resolve(&RootConfig{}, child, workspace).Vars()["region"]; got != want {
			t.Errorf("workspace %q: region = %q, want %q", workspace, got, want)
		}
	}
}

func TestLoadRoot_GivenParallelismZero_ShouldLeaveTerraformItsDefault(t *testing.T) {
	dir := t.TempDir()
	writeHCL(t, dir, "defaults {\n  parallelism = 0\n}")

	cfg, err := LoadRoot(dir)

	if err != nil || cfg.Defaults.Parallelism != 0 {
		t.Errorf("LoadRoot() = %+v, %v, want parallelism 0", cfg, err)
	}
}

func TestLoadRoot_GivenOnlyMemberSettings_ShouldLoad(t *testing.T) {
	dir := t.TempDir()
	writeHCL(t, dir, `var_file "base.tfvars" {}
var "region" { value = "us-east-1" }
workspace "prod" { lock_timeout = "30s" }`)

	cfg, err := LoadRoot(dir)
	if err != nil {
		t.Fatalf("LoadRoot() error = %v", err)
	}

	if len(cfg.Members) != 1 || cfg.Members[0].Path != DefaultMemberPath {
		t.Errorf("Members = %v, want only %q", cfg.Members, DefaultMemberPath)
	}
}

func TestLoadMember_GivenLoadableDirectory_ShouldReturnWhatItDeclares(t *testing.T) {
	const memberFile = `var "region" { value = "us-east-1" }`
	tests := []struct {
		name       string
		root       string
		member     string // no file when empty
		dir        string // relative to the project
		wantRegion string // no settings when empty
	}{
		{name: "no file", root: "", dir: "member"},
		{name: "own file", root: `member "member" {}`, member: memberFile, dir: "member", wantRegion: "us-east-1"},
		{name: "project directory without root blocks", root: memberFile, dir: ".", wantRegion: "us-east-1"},
		{name: "project directory with a terraform block", root: "terraform {}", dir: "."},
		{name: "project directory with a member block", root: `member "." {}`, dir: "."},
		{name: "project directory with a defaults block", root: "defaults {}", dir: "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := t.TempDir()
			writeHCL(t, project, tt.root)
			if tt.member != "" {
				if err := os.Mkdir(filepath.Join(project, "member"), 0o755); err != nil {
					t.Fatal(err)
				}
				writeHCL(t, filepath.Join(project, "member"), tt.member)
			}

			cfg, err := LoadMember(project+"/", project+"/"+tt.dir)
			if err != nil {
				t.Fatalf("LoadMember() error = %v", err)
			}

			if tt.wantRegion == "" {
				if cfg != nil {
					t.Errorf("LoadMember() = %+v, want nil", cfg)
				}
				return
			}
			if cfg == nil || cfg.Vars["region"] != tt.wantRegion {
				t.Errorf("LoadMember() = %+v, want region %q", cfg, tt.wantRegion)
			}
		})
	}
}

func TestLoadMember_GivenBrokenFile_ShouldReturnItsError(t *testing.T) {
	assertFileErrors(t, []fileErrorCase{
		{"root block", "terraform {}", 1, `block "terraform" is not allowed in a member's tfui.hcl`, "move it to the root tfui.hcl"},
		{"syntax", "var \"a\" {{", 1, "Argument or block definition required: An argument or block definition is required here.", "check HCL syntax in tfui.hcl"},
	}, func(dir string) error { _, err := LoadMember(filepath.Dir(dir), dir); return err })
}

func TestLoadMember_GivenUnreadableFile_ShouldReturnTheReadError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, HCLConfigFileName), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadMember(filepath.Dir(dir), dir)

	if err == nil || !strings.HasPrefix(err.Error(), "reading "+filepath.Join(dir, HCLConfigFileName)) {
		t.Errorf("LoadMember() error = %v, want the read error", err)
	}
}

func TestResolve_GivenDefaultsLockTimeout_ShouldYieldToWorkspace(t *testing.T) {
	project, member := t.TempDir(), t.TempDir()
	writeHCL(t, project, `defaults { lock_timeout = "30s" }`)
	writeHCL(t, member, `workspace "prod" { lock_timeout = "5m" }
workspace "dev" {}`)
	root, err := LoadRoot(project)
	if err != nil {
		t.Fatalf("LoadRoot() error = %v", err)
	}
	child, err := loadChild(member)
	if err != nil {
		t.Fatalf("LoadChild() error = %v", err)
	}

	for workspace, want := range map[string]string{"": "30s", "dev": "30s", "other": "30s", "prod": "5m"} {
		if got := Resolve(root, child, workspace).LockTimeout(); got != want {
			t.Errorf("workspace %q: LockTimeout() = %q, want %q", workspace, got, want)
		}
	}
}

func TestLoadRoot_GivenPluginOptions_ShouldRecordTheirLines(t *testing.T) {
	dir := t.TempDir()
	writeHCL(t, dir, `defaults {
  plugin "risk" {
    enabled   = false
    threshold = "high"

    label = "x"
  }
  plugin "plan" {}
}`)
	cfg, err := LoadRoot(dir)
	if err != nil {
		t.Fatalf("LoadRoot() error = %v", err)
	}

	plugins := Resolve(cfg, nil, "").PluginConfigs()

	path := filepath.Join(dir, HCLConfigFileName)
	want := map[string]PluginSource{
		"risk": {Path: path, Line: 2, OptionLines: map[string]int{"threshold": 4, "label": 6}},
		"plan": {Path: path, Line: 8},
	}
	for id, source := range want {
		got := plugins[id].Source
		if got.Path != source.Path || got.Line != source.Line || !maps.Equal(got.OptionLines, source.OptionLines) {
			t.Errorf("plugin %q Source = %+v, want %+v", id, got, source)
		}
	}
}

func TestLoadRoot_GivenPluginOptionNoPluginReads_ShouldKeepItAsNil(t *testing.T) {
	for name, value := range map[string]string{
		"null":         "null",
		"typed null":   `true ? null : "high"`,
		"object":       "{ high = 3 }",
		"empty object": "{}",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeHCL(t, dir, "defaults {\n  plugin \"risk\" {\n    threshold = "+value+"\n  }\n}")

			cfg, err := LoadRoot(dir)
			if err != nil {
				t.Fatalf("LoadRoot() error = %v", err)
			}

			got, declared := cfg.Defaults.PluginConfig("risk").Options["threshold"]
			if !declared || got != nil {
				t.Errorf("threshold = %#v, declared = %v, want a declared nil", got, declared)
			}
		})
	}
}

func TestLoaders_GivenRepositoryConfigs_ShouldLoadEveryOne(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	wrong := filepath.Join(repo, "tests/fixtures/config/locked-violation/modules/bad")
	loaded := 0
	for _, tree := range []string{"tests/fixtures", "demo"} {
		top := filepath.Join(repo, tree)
		err := filepath.WalkDir(top, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			dir := filepath.Dir(path)
			if entry.Name() != HCLConfigFileName || dir == wrong {
				return nil
			}
			loaded++
			load := func(dir string) error { _, err := LoadRoot(dir); return err }
			if hasConfigAbove(dir, top) {
				load = func(dir string) error { _, err := loadChild(dir); return err }
			}
			if err := load(dir); err != nil {
				t.Errorf("%s does not load: %v", path, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if loaded == 0 {
		t.Fatal("found no tfui.hcl to load")
	}
}

func hasConfigAbove(dir, top string) bool {
	for dir != top {
		dir = filepath.Dir(dir)
		if _, err := os.Stat(filepath.Join(dir, HCLConfigFileName)); err == nil {
			return true
		}
	}
	return false
}
