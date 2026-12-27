package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// LoadMember is Load for tests of the file of dir. It adds the root file that a member's
// file needs.
func LoadMember(projectDir, dir string) (*ChildConfig, error) {
	if !HasConfigFile(projectDir) {
		if err := os.WriteFile(filepath.Join(projectDir, HCLConfigFileName), nil, 0o600); err != nil {
			return nil, err
		}
	}
	settings, err := Load(projectDir, dir, nil)
	if err != nil {
		return nil, err
	}
	return settings.Member, nil
}

func TestLoad_GivenAMemberFileWithoutARootFile_ShouldSayThatItIsNotRead(t *testing.T) {
	project := t.TempDir()
	member := filepath.Join(project, "m")
	if err := os.Mkdir(member, 0o700); err != nil {
		t.Fatal(err)
	}
	writeHCL(t, member, "")

	_, err := Load(project, member, nil)

	want := filepath.Join(member, HCLConfigFileName) + " is not read: "
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Load() error = %v, want prefix %q", err, want)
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
		if !errors.Is(err, want) || (settings == nil) != (want != nil) {
			t.Errorf("Load() = %v, %v, want error %v", settings, err, want)
		}
	}
}

func TestLoadBinAndEnabled_GivenAFileThatLoadRejects_ShouldReadThemAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		content  string
		readable bool
		bin      string
		disabled bool
	}{
		"an unread argument": {"terraform {\n  bin = \"tofu\"\n  foo = 1\n}\nfoo = 1\n", true, "tofu", false},
		"neither":            {"foo = 1\n", true, "", false},
		"disabled":           {"defaults {\n  foo = 1\n  plugin \"version\" {\n    enabled = false\n    foo = 1\n  }\n}\n", true, "", true},
		"enabled":            {"defaults {\n  plugin \"version\" {\n    foo = 1\n  }\n}\n", true, "", false},
		"an unquoted word":   {"terraform {\n  bin = tofu\n}\n", false, "", false},
		"a syntax error":     {"terraform {\n  bin = \"tofu\"\n", false, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, HCLConfigFileName), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			root := LoadBinAndEnabled(dir)
			if (root != nil) != tc.readable {
				t.Fatalf("LoadBinAndEnabled() = %+v, want readable %t", root, tc.readable)
			}
			if root == nil {
				return
			}
			version, set := root.Defaults.Plugins["version"]
			if root.Terraform.Bin != tc.bin || (set && !version.Enabled) != tc.disabled {
				t.Errorf("LoadBinAndEnabled() = %+v, want bin %q, disabled %t", root, tc.bin, tc.disabled)
			}
		})
	}
}
