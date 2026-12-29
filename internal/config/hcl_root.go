package config

import (
	"slices"
	"strconv"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// DefaultMemberPath is the implicit single member used when a tfui.hcl defines
// no member blocks: the project root itself.
const DefaultMemberPath = "."

var rootSchema = &hcl.BodySchema{
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "terraform"},
		{Type: "member", LabelNames: []string{"path"}},
		{Type: "defaults"},
	},
}

var terraformSchema = &hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "bin"}}}

var defaultsSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "parallelism"},
		{Name: "lock"},
		{Name: "lock_timeout"},
		{Name: riskPolicyAttribute},
	},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "var_file", LabelNames: []string{"path"}},
		{Type: "plugin", LabelNames: []string{"id"}},
	},
}

// root reads the file of the project root. One without a root block is the file of the
// project's only member, the project root.
func (f *configFile) root() (*RootConfig, *ChildConfig) {
	cfg := &RootConfig{}
	var member *ChildConfig
	if f.declaresRootBlock() {
		content := f.content(f.body, rootSchema)
		for _, path := range f.labels(content.Blocks.OfType("member")) {
			cfg.Members = append(cfg.Members, MemberConfig{Path: path})
		}
		for _, block := range content.Blocks.OfType("terraform") {
			f.decodeSet(f.content(block.Body, terraformSchema).Attributes, "bin", &cfg.Terraform.Bin)
		}
		for _, block := range content.Blocks.OfType("defaults") {
			cfg.Defaults = f.defaults(block.Body)
		}
	} else {
		member = f.member()
	}
	if len(cfg.Members) == 0 {
		cfg.Members = []MemberConfig{{Path: DefaultMemberPath}}
	}
	return cfg, member
}

func (f *configFile) declaresRootBlock() bool {
	return slices.ContainsFunc(f.body.Blocks, func(block *hclsyntax.Block) bool {
		return slices.ContainsFunc(rootSchema.Blocks, func(root hcl.BlockHeaderSchema) bool { return root.Type == block.Type })
	})
}

// binaryInDoubt reports whether an error is in a terraform block.
func (f *configFile) binaryInDoubt() bool {
	return slices.ContainsFunc(f.body.Blocks, func(block *hclsyntax.Block) bool {
		return block.Type == "terraform" && slices.ContainsFunc(f.diags, func(diag *hcl.Diagnostic) bool {
			return block.Range().ContainsOffset(diag.Subject.Start.Byte)
		})
	})
}

func (f *configFile) defaults(body hcl.Body) DefaultsConfig {
	content := f.content(body, defaultsSchema)
	cfg := DefaultsConfig{
		VarFiles:   f.labels(content.Blocks.OfType("var_file")),
		Plugins:    make(map[string]PluginSettings),
		RiskPolicy: f.riskPolicy(content.Attributes),
	}
	var parallelism int
	if f.decode(content.Attributes, "parallelism", &parallelism) {
		cfg.Parallelism = strconv.Itoa(parallelism)
	}
	var lock bool
	if f.decode(content.Attributes, "lock", &lock) {
		cfg.Lock = &lock
	}
	f.decodeSet(content.Attributes, "lock_timeout", &cfg.LockTimeout)
	for _, block := range content.Blocks.OfType("plugin") {
		cfg.Plugins[block.Labels[0]] = f.plugin(block)
	}
	return cfg
}

// plugin keeps the options that no plugin reads, for the check of the plugins.
func (f *configFile) plugin(block *hcl.Block) PluginSettings {
	attrs, diags := block.Body.JustAttributes()
	f.diags = append(f.diags, diags...)
	cfg := PluginSettings{
		Enabled: true,
		Options: make(map[string]interface{}),
		Source:  PluginSource{Path: f.path, Line: block.TypeRange.Start.Line, OptionLines: make(map[string]int)},
	}
	f.decode(attrs, "enabled", &cfg.Enabled)
	delete(attrs, "enabled")
	for name, attr := range attrs {
		value, diags := attr.Expr.Value(nil)
		f.diags = append(f.diags, diags...)
		cfg.Options[name] = nil
		if value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
			cfg.Options[name] = value.AsString()
		}
		cfg.Source.OptionLines[name] = attr.NameRange.Start.Line
	}
	return cfg
}
