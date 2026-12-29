package config

import (
	"cmp"
	"maps"
	"slices"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type RootTerraformConfig struct {
	Bin string
}

type MemberConfig struct {
	Path string
}

// PluginSource is where a plugin block is declared. OptionLines holds the line of
// each of its options.
type PluginSource struct {
	Path        string
	Line        int
	OptionLines map[string]int
}

// PluginSettings is one declared plugin block. An option whose value no plugin
// can read is nil in Options.
type PluginSettings struct {
	Enabled bool
	Options map[string]interface{}
	Source  PluginSource
}

// PolicySelector is one declared risk_policy. Value is the raw declared string,
// relative to Origin, the directory of the declaring tfui.hcl; "" selects the
// built-in policy. Invalid marks a declaration that cannot select a policy, which
// the loaders record as data so Plan stays available.
type PolicySelector struct {
	Value   string
	Origin  string
	Invalid bool
}

type DefaultsConfig struct {
	Parallelism int
	Lock        *bool
	LockTimeout string
	VarFiles    []string
	Plugins     map[string]PluginSettings
	RiskPolicy  *PolicySelector
}

type RootConfig struct {
	Terraform RootTerraformConfig
	Members   []MemberConfig
	Defaults  DefaultsConfig
}

type WorkspaceConfig struct {
	Name        string
	VarFiles    []string
	Vars        map[string]string
	LockTimeout string
	RiskPolicy  *PolicySelector
}

type ChildConfig struct {
	VarFiles   []string
	Vars       map[string]string
	Workspaces []WorkspaceConfig
	RiskPolicy *PolicySelector
}

type ResolvedConfig struct {
	varFiles    []string
	vars        map[string]string
	parallelism int
	lock        *bool
	lockTimeout string
	plugins     map[string]PluginSettings
	riskPolicy  *PolicySelector
}

func (r *ResolvedConfig) Vars() map[string]string { return r.vars }

// TerraformSettings returns the settings terraform runs with: flags, where set, over
// what tfui.hcl resolved. The var-files of both are passed, those of tfui.hcl first.
func (r *ResolvedConfig) TerraformSettings(flags CommandFlags) sdk.TerraformSettings {
	vars := maps.Clone(r.vars)
	if vars == nil {
		vars = maps.Clone(flags.Vars)
	} else {
		maps.Copy(vars, flags.Vars)
	}
	return sdk.TerraformSettings{
		VarFiles:    slices.Concat(r.varFiles, flags.VarFiles),
		Vars:        vars,
		Parallelism: cmp.Or(flags.Parallelism, r.parallelism),
		Lock:        flags.Lock.Or(sdk.LockModeFromPtr(r.lock)),
		LockTimeout: flags.LockTimeout.Or(sdk.LockTimeout(r.lockTimeout)),
	}
}

// RiskPolicy returns the selector of the last layer that declares one, or nil.
func (r *ResolvedConfig) RiskPolicy() *PolicySelector { return r.riskPolicy }

// PluginConfigs converts the resolved per-plugin settings into the shape the
// plugin registry consumes, so a `plugin` block in tfui.hcl reaches the plugin
// it names. Returns nil when no plugin block was declared anywhere.
func (r *ResolvedConfig) PluginConfigs() map[string]PluginConfig {
	if len(r.plugins) == 0 {
		return nil
	}
	out := make(map[string]PluginConfig, len(r.plugins))
	for id, ps := range r.plugins {
		enabled := ps.Enabled
		out[id] = PluginConfig{Enabled: &enabled, Options: ps.Options, Source: ps.Source}
	}
	return out
}
