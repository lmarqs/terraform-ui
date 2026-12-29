package config

import (
	"errors"
	"io/fs"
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
// Every Context is built from what Load returned for its directory. Beside an error in the
// root file, Root is still set when the error leaves no doubt about the terraform binary.
func Load(projectDir, dir string, checkPlugins PluginCheck) (*Settings, error) {
	settings := &Settings{}
	var ownMember *ChildConfig
	file, err := parseConfigFile(projectDir)
	if err == nil {
		settings.Root, ownMember = file.root()
		err = file.err()
		if file.binaryInDoubt() {
			settings.Root = nil
		}
		if err == nil && checkPlugins != nil {
			err = checkPlugins(settings.Resolve("").PluginConfigs())
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return settings, err
	}
	if filepath.Clean(projectDir) == filepath.Clean(dir) {
		settings.Member = ownMember
		return settings, nil
	}
	file, err = parseConfigFile(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	settings.Member = file.member()
	return settings, file.err()
}

// Resolve combines the settings for workspace.
func (s *Settings) Resolve(workspace string) *ResolvedConfig {
	return Resolve(s.Root, s.Member, workspace)
}
