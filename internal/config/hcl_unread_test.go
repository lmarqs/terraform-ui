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
			want := fmt.Sprintf("%s:%d: %s\n\nhint: see https://lmarqs.github.io/terraform-ui/guides/configuration.html", path, tt.line, strings.ReplaceAll(tt.message, "%FILE%", path))
			if err.Error() != want {
				t.Errorf("error =\n%s\nwant\n%s", err, want)
			}
		})
	}
}

func unexpectedArgument(name string) string {
	return fmt.Sprintf("Unsupported argument: An argument named %q is not expected here.", name)
}

func unexpectedBlock(name string) string {
	return fmt.Sprintf("Unsupported block type: Blocks of type %q are not expected here.", name)
}

func empty(name string) string {
	return fmt.Sprintf("Empty value: The argument %q would be ignored.", name)
}

const (
	noVars    = "Variables not allowed: Variables may not be used here."
	wrongType = "Unsuitable value type: Unsuitable value: "
	nullValue = wrongType + "null value is not allowed"
	syntax    = "Argument or block definition required: An argument or block definition is required here."
)

func TestLoadRoot_GivenASettingTfuiCannotUse_ShouldNameFileAndLine(t *testing.T) {
	assertFileErrors(t, []fileErrorCase{
		{"plugin", "terraform {}\nplugin \"risk\" {}", 2, unexpectedBlock("plugin")},
		{"parallelism", "terraform {}\nparallelism = 5", 2, unexpectedArgument("parallelism")},
		{"risk_policy", "terraform {}\nrisk_policy = \"p.rego\"", 2, unexpectedArgument("risk_policy")},
		{"workspace", "terraform {}\nworkspace \"prod\" {}", 2, unexpectedBlock("workspace")},
		{"misspelt block", "terraform {}\ndefualts {}", 2, unexpectedBlock("defualts") + ` Did you mean "defaults"?`},
		{"a root block written as an argument", "member = [\"a\"]", 1, unexpectedArgument("member")},
		{"the first of several in source order", "terraform {}\nchdir {}\nlock = true\nbin = \"tofu\"\nplugin \"risk\" {}", 2, unexpectedBlock("chdir")},
		{"the first across the blocks", "defaults {\n  lock = \"x\"\n}\nterraform {\n  version = 1\n}\nfoo = 1", 2, wrongType + "a bool is required"},

		{"only member: plugin", "var_file \"a.tfvars\" {}\nplugin \"risk\" {}", 2, unexpectedBlock("plugin")},
		{"only member: argument in a workspace", "workspace \"prod\" {\n  color = 1\n}", 2, unexpectedArgument("color")},

		{"terraform argument", "terraform {\n  version = \"1\"\n}", 2, unexpectedArgument("version")},
		{"second terraform block", "terraform {}\nterraform {}", 2, "Duplicate block: The block terraform is already on line 1."},
		{"second defaults block", "defaults {}\n\ndefaults {}", 3, "Duplicate block: The block defaults is already on line 1."},
		{"member argument", "member \"a\" {\n  bin = \"tofu\"\n}", 2, unexpectedArgument("bin")},
		{"defaults argument", "defaults {\n  lock_timout = \"1s\"\n}", 2, unexpectedArgument("lock_timout") + ` Did you mean "lock_timeout"?`},
		{"defaults block", "defaults {\n  var \"a\" { value = \"x\" }\n}", 2, unexpectedBlock("var")},
		{"defaults var_file argument", "defaults {\n  var_file \"a\" {\n    x = 1\n  }\n}", 3, unexpectedArgument("x")},
		{"argument given twice", "defaults {\n  parallelism = 1\n  parallelism = 2\n}", 3, `Attribute redefined: The argument "parallelism" was already set at %FILE%:2,3-14. Each argument may be set only once.`},

		{"plugin nested block", "defaults {\n  plugin \"risk\" {\n    nested \"x\" {}\n  }\n}", 3, `Unexpected "nested" block: Blocks are not allowed here.`},
		{"plugin option unquoted", "defaults {\n  plugin \"risk\" {\n    threshold = high\n  }\n}", 3, noVars},
		{"plugin option template", "defaults {\n  plugin \"risk\" {\n    threshold = \"a-${high}\"\n  }\n}", 3, noVars},
		{"plugin enabled wrong type", "defaults {\n  plugin \"risk\" {\n    enabled = \"maybe\"\n  }\n}", 3, wrongType + "a bool is required"},
		{"plugin enabled null", "defaults {\n  plugin \"risk\" {\n    enabled = null\n  }\n}", 3, nullValue},
		{"second block of a plugin", "defaults {\n  plugin \"risk\" {}\n  plugin \"plan\" {}\n  plugin \"risk\" {}\n}", 4, `Duplicate block: The block plugin "risk" is already on line 2.`},

		{"lock wrong type", "defaults {\n  lock = \"x\"\n}", 2, wrongType + "a bool is required"},
		{"lock unquoted", "defaults {\n  lock = yes\n}", 2, noVars},
		{"lock null", "defaults {\n  lock = null\n}", 2, nullValue},
		{"parallelism wrong type", "defaults {\n  parallelism = \"many\"\n}", 2, wrongType + "a number is required"},
		{"parallelism null", "defaults {\n  parallelism = null\n}", 2, nullValue},
		{"lock_timeout null", "defaults {\n  lock_timeout = null\n}", 2, nullValue},
		{"lock_timeout empty", "defaults {\n  lock_timeout = \"\"\n}", 2, empty("lock_timeout")},
		{"bin wrong type", "terraform {\n  bin = [\"tofu\"]\n}", 2, wrongType + "string required, but have tuple"},
		{"bin null", "terraform {\n  bin = null\n}", 2, nullValue},
		{"bin empty", "terraform {\n  bin = \"\"\n}", 2, empty("bin")},

		{"syntax", "terraform {\n  bin = \"terraform\"\n  this is {{{{ not valid\n}", 3, syntax},
	}, func(dir string) error { _, err := LoadRoot(dir); return err })
}

func TestLoadMember_GivenASettingTfuiCannotUse_ShouldNameFileAndLine(t *testing.T) {
	assertFileErrors(t, []fileErrorCase{
		{"terraform", "var_file \"a\" {}\nterraform {}", 2, unexpectedBlock("terraform")},
		{"defaults", "var_file \"a\" {}\ndefaults {}", 2, unexpectedBlock("defaults")},
		{"plugin in a workspace", "workspace \"prod\" {\n  lock_timeout = \"30s\"\n  plugin \"phantom\" {}\n}", 3, unexpectedBlock("plugin")},
		{"lock", "\nlock = true", 2, unexpectedArgument("lock")},
		{"lock_timeout at the top level", "\nlock_timeout = \"30s\"", 2, unexpectedArgument("lock_timeout")},
		{"workspace argument", "workspace \"prod\" {\n  lock_timeout = \"30s\"\n  color = 1\n}", 3, unexpectedArgument("color")},
		{"workspace without a label", "\nworkspace {}", 2, "Missing name for workspace: All workspace blocks must have 1 labels (name)."},

		{"lock_timeout empty", "workspace \"prod\" {\n  lock_timeout = \"\"\n}", 2, empty("lock_timeout")},
		{"lock_timeout unquoted", "workspace \"prod\" {\n  lock_timeout = soon\n}", 2, noVars},
		{"workspace without a name", "\nworkspace \"\" {}", 2, `Invalid workspace: No workspace can match "".`},

		{"second workspace of a name", "workspace \"p\" {}\nworkspace \"q\" {}\nworkspace \"p\" {}", 3, `Duplicate block: The block workspace "p" is already on line 1.`},
		{"second var of a name", "var \"a\" { value = \"1\" }\nvar \"a\" { value = \"2\" }", 2, `Duplicate block: The block var "a" is already on line 1.`},
		{"second var of a name in a workspace", "workspace \"p\" {\n  var \"a\" { value = \"1\" }\n  var \"a\" { value = \"2\" }\n}", 3, `Duplicate block: The block var "a" is already on line 2.`},

		{"var without a value", "\nvar \"a\" {}", 2, `Missing required argument: The argument "value" is required, but no definition was found.`},
		{"var list", "var \"a\" {\n  value = [\"x\"]\n}", 2, wrongType + "string required, but have tuple"},
		{"var null", "var \"a\" {\n  value = null\n}", 2, nullValue},
		{"var unquoted", "var \"a\" {\n  value = east\n}", 2, noVars},
		{"var argument", "var \"a\" {\n  value = \"x\"\n  extra = 1\n}", 3, unexpectedArgument("extra")},
		{"var_file argument", "var_file \"a\" {\n  optional = true\n}", 2, unexpectedArgument("optional")},

		{"syntax", "\nvar \"a\" {{", 2, syntax},
	}, func(dir string) error { _, err := loadChild(dir); return err })
}

func TestLoad_GivenValuesThatTerraformJudges_ShouldPassThemOn(t *testing.T) {
	project, member := t.TempDir(), t.TempDir()
	writeHCL(t, project, "defaults {\n  parallelism  = -1\n  lock_timeout = \"soon\"\n}")
	writeHCL(t, member, "var \"count\" { value = 3 }")

	settings, err := Load(project, member, nil)
	if err != nil {
		t.Fatal(err)
	}

	got := settings.Resolve("").TerraformSettings(CommandFlags{})
	if got.Parallelism != -1 || got.LockTimeout != "soon" || got.Vars["count"] != "3" {
		t.Errorf("settings = %+v, want them as written", got)
	}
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

func TestLoadMember_GivenUnreadableFile_ShouldReturnTheReadError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, HCLConfigFileName), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadMember(filepath.Dir(dir), dir)

	if err == nil || !strings.HasPrefix(err.Error(), "read "+filepath.Join(dir, HCLConfigFileName)) {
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
		if got := Resolve(root, child, workspace).lockTimeout; got != want {
			t.Errorf("workspace %q: lockTimeout = %q, want %q", workspace, got, want)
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
		"list":         `["high"]`,
		"number":       "3",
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

			got, declared := cfg.Defaults.Plugins["risk"].Options["threshold"]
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
