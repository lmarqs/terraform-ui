package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// LoadRoot is Load for tests of the root file.
func LoadRoot(dir string) (*RootConfig, error) {
	settings, err := Load(dir, dir, nil)
	if err != nil {
		return nil, err
	}
	return settings.Root, nil
}

// LoadMember is Load for tests of the file of dir.
func LoadMember(projectDir, dir string) (*ChildConfig, error) {
	settings, err := Load(projectDir, dir, nil)
	if err != nil {
		return nil, err
	}
	return settings.Member, nil
}

// loadChild is LoadMember in a project without a root file.
func loadChild(dir string) (*ChildConfig, error) { return LoadMember(filepath.Dir(dir), dir) }

func TestLoad_GivenAMemberFileWithoutARootFile_ShouldReadItAsBesideAnEmptyOne(t *testing.T) {
	project := t.TempDir()
	member := filepath.Join(project, "m")
	if err := os.Mkdir(member, 0o700); err != nil {
		t.Fatal(err)
	}
	writeHCL(t, member, "var_file \"m.tfvars\" {}\nworkspace \"prod\" {\n  var \"size\" { value = \"large\" }\n}")

	settings, err := Load(project, member, nil)
	if err != nil {
		t.Fatal(err)
	}

	got := settings.Resolve("prod").TerraformSettings(CommandFlags{})
	if len(got.VarFiles) != 1 || got.VarFiles[0] != "m.tfvars" || got.Vars["size"] != "large" {
		t.Errorf("settings = %+v, want those of the member file", got)
	}
}

func TestLoad_GivenPluginBlocks_ShouldReturnTheErrorOfTheirCheck(t *testing.T) {
	dir := t.TempDir()
	writeHCL(t, dir, "defaults {\n  plugin \"risk\" {}\n}")
	refused := errors.New("refused")
	for _, want := range []error{nil, refused} {
		var checked map[string]PluginConfig

		settings, err := Load(dir, dir, func(plugins map[string]PluginConfig) error {
			checked = plugins
			return want
		})

		if _, ok := checked["risk"]; !ok || len(checked) != 1 {
			t.Errorf("checked %v, want the risk block", checked)
		}
		if !errors.Is(err, want) || settings.Root == nil {
			t.Errorf("Load() = %v, %v, want error %v", settings, err, want)
		}
	}
}

func TestLoad_GivenAnErrorInTheRootFile_ShouldKeepARootWhoseBinaryIsCertain(t *testing.T) {
	const bin = "terraform {\n  bin = \"tofu\"\n}\n"
	for name, tc := range map[string]struct {
		content string
		bin     string // "" when no Root is certain
	}{
		"an unknown argument":        {bin + "foo = 1\n", "tofu"},
		"a repeated argument":        {bin + "defaults {\n  lock = true\n  lock = false\n}\n", "tofu"},
		"a misspelt terraform block": {"terraform {\n  bni = \"tofu\"\n}\n", ""},
		"an unquoted binary":         {"terraform {\n  bin = tofu\n}\n", ""},
		"a second terraform block":   {bin + bin, ""},
		"a file that is cut off":     {bin + "defaults {\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeHCL(t, dir, tc.content)

			settings, err := Load(dir, dir, nil)

			if err == nil {
				t.Fatal("Load() reports no error")
			}
			if (settings.Root != nil) != (tc.bin != "") || settings.Root != nil && settings.Root.Terraform.Bin != tc.bin {
				t.Errorf("Root = %+v, want binary %q", settings.Root, tc.bin)
			}
		})
	}
}
