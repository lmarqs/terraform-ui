package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_GivenAnEntryThatCannotBeRead_ShouldNotTakeItForNoFile(t *testing.T) {
	for name, create := range map[string]func(path string) error{
		"link without target": func(path string) error { return os.Symlink("gone.hcl", path) },
		"directory":           func(path string) error { return os.Mkdir(path, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, HCLConfigFileName)
			if err := create(path); err != nil {
				t.Fatal(err)
			}

			_, rootErr := LoadRoot(dir)
			_, memberErr := LoadMember(t.TempDir(), dir)

			for _, err := range []error{rootErr, memberErr} {
				if err == nil || isConfigNotFound(err) || !strings.Contains(err.Error(), path) {
					t.Errorf("error = %v, want one that names %s", err, path)
				}
			}
			if !HasConfigFile(dir) {
				t.Error("HasConfigFile = false, want true")
			}
		})
	}
}

func TestLoadMember_GivenAWorkspaceLabel_ShouldRejectOnlyAMalformedPattern(t *testing.T) {
	for label, valid := range map[string]bool{
		"prod": true, "dev-*": true, "dev-[ab]": true, "[": false, "dev-[a": false, "dev-[]": false, `dev\\`: false,
	} {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			source := "var_file \"a.tfvars\" {}\nworkspace \"" + label + "\" {}\n"
			if err := os.WriteFile(filepath.Join(dir, HCLConfigFileName), []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := LoadMember(t.TempDir(), dir)

			if valid && err != nil {
				t.Errorf("error = %v, want none", err)
			}
			if !valid && (err == nil || !strings.Contains(err.Error(), "tfui.hcl:2: workspace ")) {
				t.Errorf("error = %v, want one for line 2", err)
			}
		})
	}
}
