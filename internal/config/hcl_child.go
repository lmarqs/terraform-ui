package config

import (
	"fmt"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
)

var memberSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{{Name: riskPolicyAttribute}},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "var_file", LabelNames: []string{"path"}},
		{Type: "var", LabelNames: []string{"name"}},
		{Type: "workspace", LabelNames: []string{"name"}},
	},
}

var workspaceSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "lock_timeout"},
		{Name: riskPolicyAttribute},
	},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "var_file", LabelNames: []string{"path"}},
		{Type: "var", LabelNames: []string{"name"}},
	},
}

var varSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{{Name: "value", Required: true}},
}

func (f *configFile) member() *ChildConfig {
	content := f.content(f.body, memberSchema)
	cfg := &ChildConfig{
		VarFiles:   f.labels(content.Blocks.OfType("var_file")),
		Vars:       f.vars(content.Blocks),
		RiskPolicy: f.riskPolicy(content.Attributes),
	}
	for _, block := range content.Blocks.OfType("workspace") {
		cfg.Workspaces = append(cfg.Workspaces, f.workspace(block))
	}
	return cfg
}

func (f *configFile) workspace(block *hcl.Block) WorkspaceConfig {
	name := block.Labels[0]
	if _, err := filepath.Match(name, ""); err != nil || name == "" {
		f.reject(block.LabelRanges[0], "Invalid workspace", fmt.Sprintf("No workspace can match %q.", name))
	}
	content := f.content(block.Body, workspaceSchema)
	ws := WorkspaceConfig{
		Name:       name,
		VarFiles:   f.labels(content.Blocks.OfType("var_file")),
		Vars:       f.vars(content.Blocks),
		RiskPolicy: f.riskPolicy(content.Attributes),
	}
	f.decodeSet(content.Attributes, "lock_timeout", &ws.LockTimeout)
	return ws
}

func (f *configFile) vars(blocks hcl.Blocks) map[string]string {
	vars := make(map[string]string)
	for _, block := range blocks.OfType("var") {
		var value string
		f.decode(f.content(block.Body, varSchema).Attributes, "value", &value)
		vars[block.Labels[0]] = value
	}
	return vars
}
