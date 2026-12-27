package config

import (
	"os"
	"path/filepath"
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
