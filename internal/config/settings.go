package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Settings are what the tfui.hcl files say for one directory.
type Settings struct {
	Root   *RootConfig  // nil without a root file
	Member *ChildConfig // nil when the directory has no member file
}

// PluginCheck returns the first plugin setting that no plugin reads.
type PluginCheck func(map[string]PluginConfig) error

// Load reads and checks every tfui.hcl that applies to dir: the project's root file and
// dir's own. A root file without a root block is also the member file of the project root.
// Every Context is built from what Load returned for its directory.
func Load(projectDir, dir string, checkPlugins PluginCheck) (*Settings, error) {
	settings, err := loadSettings(projectDir, dir, checkPlugins)
	if err != nil {
		return nil, err
	}
	if settings.Root == nil && HasConfigFile(dir) {
		return nil, fmt.Errorf("%s is not read: a member's file is only read in a project with a root tfui.hcl\n\n"+
			"hint: create %s; an empty file is enough",
			filepath.Join(dir, HCLConfigFileName), filepath.Join(projectDir, HCLConfigFileName))
	}
	return settings, nil
}

func loadSettings(projectDir, dir string, checkPlugins PluginCheck) (*Settings, error) {
	file, err := parseConfigFile(projectDir)
	if isConfigNotFound(err) {
		return &Settings{}, nil
	}
	if err != nil {
		return nil, err
	}
	root, ownMember, err := decodeRoot(file)
	if err != nil {
		return nil, err
	}
	if checkPlugins != nil {
		if err := checkPlugins(Resolve(root, nil, "").PluginConfigs()); err != nil {
			return nil, err
		}
	}
	if sameDir(projectDir, dir) {
		return &Settings{Root: root, Member: ownMember}, nil
	}
	member, err := loadChild(dir)
	if err != nil && !isConfigNotFound(err) {
		return nil, err
	}
	return &Settings{Root: root, Member: member}, nil
}

// sameDir follows links: a root file is no member file, whatever path leads to it.
func sameDir(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// Resolve combines the settings for workspace.
func (s *Settings) Resolve(workspace string) *ResolvedConfig {
	return Resolve(s.Root, s.Member, workspace)
}
