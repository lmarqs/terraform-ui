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
// has no root block; with one, it is still checked, as LoadRoot checks it.
func LoadMember(projectDir, dir string) (*ChildConfig, error) {
	file, err := parseConfigFile(dir)
	if isConfigNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if filepath.Clean(projectDir) == filepath.Clean(dir) && file.declaresRootBlock() {
		_, err := decodeRoot(file)
		return nil, err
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
	if err := file.rejectUnread(unreadItems(file.body, nil, memberPlacementHint)); err != nil {
		return nil, err
	}
	content, err := memberContent(file, file.body, memberSchema)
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

	cfg.VarFiles, cfg.Vars, err = decodeVariables(file, content.Blocks)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func decodeWorkspace(file *configFile, block *hcl.Block) (WorkspaceConfig, error) {
	if _, err := filepath.Match(block.Labels[0], ""); err != nil {
		return WorkspaceConfig{}, &FileError{
			Path:    file.path,
			Line:    block.LabelRanges[0].Start.Line,
			Message: fmt.Sprintf("workspace %q is not a valid name or pattern", block.Labels[0]),
			Hint:    `in a pattern, close [ with ] and do not end with \`,
		}
	}
	content, err := memberContent(file, block.Body, workspaceSchema)
	if err != nil {
		return WorkspaceConfig{}, err
	}

	ws := WorkspaceConfig{
		Name:       block.Labels[0],
		RiskPolicy: file.redefinitions.readSelector(block.Body, content.Attributes[riskPolicyAttribute], file.dir),
	}
	if attr, ok := content.Attributes["lock_timeout"]; ok {
		if ws.LockTimeout, err = stringValue(file, attr); err != nil {
			return WorkspaceConfig{}, err
		}
	}
	if ws.VarFiles, ws.Vars, err = decodeVariables(file, content.Blocks); err != nil {
		return WorkspaceConfig{}, err
	}
	return ws, nil
}

func memberContent(file *configFile, body hcl.Body, schema *hcl.BodySchema) (*hcl.BodyContent, error) {
	content, diags := body.Content(schema)
	if diags.HasErrors() {
		return nil, newDecodeError(file, diags)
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
			Path:    file.path,
			Line:    block.TypeRange.Start.Line,
			Message: fmt.Sprintf("block %q is not allowed in a member's tfui.hcl", block.Type),
			Hint:    hint,
		}
	}
	if err := file.rejectRepeated(body, "workspace", mergeHint); err != nil {
		return nil, err
	}
	if err := file.rejectRepeated(body, "var", "remove one; the other is on line %d"); err != nil {
		return nil, err
	}
	return content, nil
}

// memberPlacementHint knows the settings a member file could mean for another
// place; HCL reports the other unread ones.
func memberPlacementHint(name string, labels []string) string {
	switch name {
	case "lock", "parallelism", "bin":
		return rootPlacementHint(name, labels) + " in the root tfui.hcl"
	case "lock_timeout":
		return "move it into a workspace block"
	}
	return ""
}

func decodeVariables(file *configFile, blocks hcl.Blocks) ([]string, map[string]string, error) {
	var varFiles []string
	for _, block := range blocks.OfType("var_file") {
		if _, diags := block.Body.Content(&hcl.BodySchema{}); diags.HasErrors() {
			return nil, nil, newDecodeError(file, diags)
		}
		varFiles = append(varFiles, block.Labels[0])
	}

	var vars map[string]string
	for _, block := range blocks.OfType("var") {
		content, diags := block.Body.Content(varSchema)
		if diags.HasErrors() {
			return nil, nil, newDecodeError(file, diags)
		}
		value, err := stringValue(file, content.Attributes["value"])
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
