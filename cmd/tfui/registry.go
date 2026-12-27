package main

import (
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiblastradius "github.com/lmarqs/terraform-ui/plugins/blastradius"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	tfuiconsole "github.com/lmarqs/terraform-ui/plugins/console"
	tfuicontext "github.com/lmarqs/terraform-ui/plugins/context"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiphantom "github.com/lmarqs/terraform-ui/plugins/phantom"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuivalidate "github.com/lmarqs/terraform-ui/plugins/validate"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

// loadSettings is the only way from tfui.hcl to a run: at startup, for the commands that
// call terraform directly, and for each Context switch.
func loadSettings(projectDir, dir string) (*config.Settings, error) {
	return config.Load(projectDir, dir, newRegistry().Check)
}

func newRegistry() *plugin.Registry {
	registry := plugin.NewRegistry()
	registry.RegisterFactory("context", tfuicontext.New, plugin.PluginMeta{Keybinding: "C", MenuVisible: true})
	registry.RegisterFactory("chdir", tfuichdir.New, plugin.PluginMeta{Keybinding: "", MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{Keybinding: "a", MenuVisible: false})
	registry.RegisterFactory("workspace", tfuiworkspace.New, plugin.PluginMeta{Keybinding: "w", MenuVisible: true, Nav: plugin.NavPush})
	registry.RegisterFactory("console", tfuiconsole.New, plugin.PluginMeta{Keybinding: "~", MenuVisible: true})
	registry.RegisterFactory("output", tfuioutput.New, plugin.PluginMeta{Keybinding: "o", MenuVisible: true})
	registry.RegisterFactory("validate", tfuivalidate.New, plugin.PluginMeta{Keybinding: "v", MenuVisible: true})
	registry.RegisterFactory("init", tfuiinit.New, plugin.PluginMeta{Keybinding: "i", MenuVisible: true})
	registry.RegisterFactory("risk", tfuirisk.New, plugin.PluginMeta{Keybinding: "R", MenuVisible: true, Nav: plugin.NavSwitch})
	registry.RegisterFactory("phantom", tfuiphantom.New, plugin.PluginMeta{Keybinding: "P", MenuVisible: true, Nav: plugin.NavSwitch})
	registry.RegisterFactory("blastradius", tfuiblastradius.New, plugin.PluginMeta{Keybinding: "B", MenuVisible: true, Nav: plugin.NavSwitch})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("untaint", tfuitaint.NewUntaint, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("import", tfuiimport.New, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("forceunlock", tfuiforceunlock.New, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("version", tfuiversion.New, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})

	return registry
}

func buildRegistry(svc sdk.Service, cfg config.Config, rootCfg *config.RootConfig) (*plugin.Registry, error) {
	registry := newRegistry()
	if err := registry.Build(svc, cfg.Plugins); err != nil {
		return nil, err
	}

	var memberPaths []string
	if rootCfg != nil && len(rootCfg.Members) > 0 {
		memberPaths = make([]string, len(rootCfg.Members))
		for i, m := range rootCfg.Members {
			memberPaths[i] = m.Path
		}
	}

	if ctxPlugin, ok := registry.ByID("context"); ok {
		if cp, ok := ctxPlugin.(*tfuicontext.Plugin); ok {
			cp.SetProjectDir(cfg.Dir)
			if len(memberPaths) > 0 {
				cp.SetMembers(memberPaths)
			}
		}
	}
	if chdirPlugin, ok := registry.ByID("chdir"); ok {
		if cp, ok := chdirPlugin.(*tfuichdir.Plugin); ok {
			// Zero-config has no members: the implicit "." lets chdir
			// auto-select the current directory instead of an empty picker.
			chdirMembers := memberPaths
			if len(chdirMembers) == 0 {
				chdirMembers = []string{config.DefaultMemberPath}
			}
			cp.SetMembers(chdirMembers)
		}
	}
	if versionPlugin, ok := registry.ByID("version"); ok {
		_ = versionPlugin.Configure(map[string]interface{}{"tfui_version": version})
	}

	return registry, nil
}
