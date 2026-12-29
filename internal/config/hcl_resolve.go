package config

import "path/filepath"

func Resolve(root *RootConfig, child *ChildConfig, workspace string) *ResolvedConfig {
	r := &ResolvedConfig{}
	if root == nil {
		root = &RootConfig{}
	}

	r.parallelism = root.Defaults.Parallelism
	r.lock = root.Defaults.Lock
	r.lockTimeout = root.Defaults.LockTimeout
	r.varFiles = append(r.varFiles, root.Defaults.VarFiles...)
	r.plugins = root.Defaults.Plugins
	r.riskPolicy = root.Defaults.RiskPolicy

	if child == nil {
		return r
	}

	r.varFiles = append(r.varFiles, child.VarFiles...)
	mergeVars(r, child.Vars)
	overrideRiskPolicy(r, child.RiskPolicy)

	if workspace == "" {
		return r
	}

	ws := matchWorkspace(child.Workspaces, workspace)
	if ws == nil {
		return r
	}

	r.varFiles = append(r.varFiles, ws.VarFiles...)
	mergeVars(r, ws.Vars)
	if ws.LockTimeout != "" {
		r.lockTimeout = ws.LockTimeout
	}
	overrideRiskPolicy(r, ws.RiskPolicy)

	return r
}

func matchWorkspace(workspaces []WorkspaceConfig, name string) *WorkspaceConfig {
	var globMatch *WorkspaceConfig
	for i := range workspaces {
		ws := &workspaces[i]
		if ws.Name == name {
			return ws
		}
		if globMatch == nil {
			if matched, _ := filepath.Match(ws.Name, name); matched {
				globMatch = ws
			}
		}
	}
	return globMatch
}

func overrideRiskPolicy(r *ResolvedConfig, selector *PolicySelector) {
	if selector != nil {
		r.riskPolicy = selector
	}
}

func mergeVars(r *ResolvedConfig, vars map[string]string) {
	if len(vars) == 0 {
		return
	}
	if r.vars == nil {
		r.vars = make(map[string]string)
	}
	for k, v := range vars {
		r.vars[k] = v
	}
}
