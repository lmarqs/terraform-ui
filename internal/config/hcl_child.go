package config

import (
	"fmt"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
)

func LoadChild(dir string) (*ChildConfig, error) {
	file, err := parseConfigFile(dir)
	if err != nil {
		return nil, err
	}
	return decodeMember(file)
}

// LoadMember returns the settings the member directory dir declares, or nil when
// it declares none. The project directory's file is a member file only while it
// has no root block.
func LoadMember(projectDir, dir string) (*ChildConfig, error) {
	file, err := parseConfigFile(dir)
	if isConfigNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if filepath.Clean(projectDir) == filepath.Clean(dir) && file.declaresRootBlock() {
		return nil, nil
	}
	return decodeMember(file)
}

var memberSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{{Name: riskPolicyAttribute}},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "terraform"},
		{Type: "member", LabelNames: []string{"path"}},
		{Type: "defaults"},
		{Type: "plugin", LabelNames: []string{"name"}},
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
		{Type: "plugin", LabelNames: []string{"name"}},
		{Type: "var_file", LabelNames: []string{"path"}},
		{Type: "var", LabelNames: []string{"name"}},
	},
}

var varSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{{Name: "value", Required: true}},
}

func decodeMember(file *configFile) (*ChildConfig, error) {
	if file.syntax.HasErrors() {
		return nil, newSyntaxError(file.path, file.syntax)
	}
	content, err := memberContent(file.path, file.body, memberSchema)
	if err != nil {
		return nil, err
	}

	cfg := &ChildConfig{
		RiskPolicy: file.redefinitions.readSelector(file.body, content.Attributes[riskPolicyAttribute], file.dir),
	}
	for _, block := range content.Blocks.OfType("workspace") {
		ws, err := decodeWorkspace(file, block)
		if err != nil {
			return nil, err
		}
		cfg.Workspaces = append(cfg.Workspaces, ws)
	}
	if file.redefinitions.pending.HasErrors() {
		return nil, newSyntaxError(file.path, file.redefinitions.pending)
	}

	cfg.VarFiles, cfg.Vars, err = decodeVariables(file.path, content.Blocks)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func decodeWorkspace(file *configFile, block *hcl.Block) (WorkspaceConfig, error) {
	content, err := memberContent(file.path, block.Body, workspaceSchema)
	if err != nil {
		return WorkspaceConfig{}, err
	}

	ws := WorkspaceConfig{
		Name:       block.Labels[0],
		RiskPolicy: file.redefinitions.readSelector(block.Body, content.Attributes[riskPolicyAttribute], file.dir),
	}
	if attr, ok := content.Attributes["lock_timeout"]; ok {
		if ws.LockTimeout, err = stringValue(file.path, attr); err != nil {
			return WorkspaceConfig{}, err
		}
	}
	if ws.VarFiles, ws.Vars, err = decodeVariables(file.path, content.Blocks); err != nil {
		return WorkspaceConfig{}, err
	}
	return ws, nil
}

func memberContent(path string, body hcl.Body, schema *hcl.BodySchema) (*hcl.BodyContent, error) {
	content, diags := body.Content(schema)
	if diags.HasErrors() {
		return nil, newDiagnosticError(path, diags)
	}
	for _, block := range content.Blocks {
		var hint string
		switch block.Type {
		case "terraform", "member", "defaults":
			hint = "move it to the root tfui.hcl"
		case "plugin":
			hint = fmt.Sprintf("configure it in defaults { plugin %q { ... } } in the root tfui.hcl", block.Labels[0])
		default:
			continue
		}
		return nil, &FileError{
			Path:    path,
			Line:    block.TypeRange.Start.Line,
			Message: fmt.Sprintf("block %q is not allowed in a member's tfui.hcl", block.Type),
			Hint:    hint,
		}
	}
	return content, nil
}

func decodeVariables(path string, blocks hcl.Blocks) ([]string, map[string]string, error) {
	var varFiles []string
	for _, block := range blocks.OfType("var_file") {
		if _, diags := block.Body.Content(&hcl.BodySchema{}); diags.HasErrors() {
			return nil, nil, newDiagnosticError(path, diags)
		}
		varFiles = append(varFiles, block.Labels[0])
	}

	var vars map[string]string
	for _, block := range blocks.OfType("var") {
		content, diags := block.Body.Content(varSchema)
		if diags.HasErrors() {
			return nil, nil, newDiagnosticError(path, diags)
		}
		value, err := stringValue(path, content.Attributes["value"])
		if err != nil {
			return nil, nil, err
		}
		if vars == nil {
			vars = make(map[string]string)
		}
		vars[block.Labels[0]] = value
	}
	return varFiles, vars, nil
}
