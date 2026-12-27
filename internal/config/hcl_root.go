package config

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

const HCLConfigFileName = "tfui.hcl"

// DefaultMemberPath is the implicit single member used when a tfui.hcl defines
// no member blocks: the project root itself.
const DefaultMemberPath = "."

var rootBlocks = []string{"terraform", "member", "defaults"}

// configFile is one parsed tfui.hcl. Its body is incomplete when syntax has errors.
type configFile struct {
	path          string
	dir           string
	body          *hclsyntax.Body
	syntax        hcl.Diagnostics
	redefinitions *riskPolicyRedefinitions
}

func parseConfigFile(dir string) (*configFile, error) {
	path := filepath.Join(dir, HCLConfigFileName)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &ConfigNotFoundError{Dir: dir}
		}
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	file, diags := hclsyntax.ParseConfig(data, path, hcl.InitialPos)
	syntax, redefinitions := splitRiskPolicyRedefinitions(data, diags)
	return &configFile{
		path:          path,
		dir:           dir,
		body:          file.Body.(*hclsyntax.Body),
		syntax:        syntax,
		redefinitions: redefinitions,
	}, nil
}

// declaresRootBlock reports whether the file configures the project. One that
// does not is also the file of the project's only member, the project root.
func (f *configFile) declaresRootBlock() bool {
	return slices.ContainsFunc(f.body.Blocks, func(block *hclsyntax.Block) bool {
		return slices.Contains(rootBlocks, block.Type)
	})
}

func LoadRoot(dir string) (*RootConfig, error) {
	file, err := parseConfigFile(dir)
	if err != nil {
		return nil, err
	}
	if err := file.rejectPlanTargets(); err != nil {
		return nil, err
	}
	if file.syntax.HasErrors() {
		return nil, newSyntaxError(file.path, file.syntax)
	}

	var raw hclRootFile
	if diags := gohcl.DecodeBody(file.body, nil, &raw); diags.HasErrors() {
		return nil, newDiagnosticError(file.path, diags)
	}
	cfg, err := convertRootFile(file.path, &raw)
	if err != nil {
		return nil, err
	}
	if raw.Defaults != nil {
		cfg.Defaults.RiskPolicy = file.redefinitions.readSelector(raw.Defaults.Body, raw.Defaults.RiskPolicy, dir)
	}
	if file.redefinitions.pending.HasErrors() {
		return nil, newSyntaxError(file.path, file.redefinitions.pending)
	}

	if err := file.rejectUnreadAtRoot(); err != nil {
		return nil, err
	}
	if !file.declaresRootBlock() {
		if _, err := decodeMember(file); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// rejectPlanTargets runs before every other check, even on a file with syntax
// errors, because targets left its author believing that an apply is limited. It
// ignores diagnostics: HCL still returns the blocks and attributes it found.
func (f *configFile) rejectPlanTargets() error {
	bodies := []*hclsyntax.Body{f.body}
	for _, block := range f.body.Blocks {
		if block.Type == "defaults" {
			bodies = append(bodies, block.Body)
		}
	}
	schema := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "plugin", LabelNames: []string{"name"}}}}
	for _, body := range bodies {
		content, _, _ := body.PartialContent(schema)
		for _, plugin := range content.Blocks {
			if plugin.Labels[0] != "plan" {
				continue
			}
			attrs, _ := plugin.Body.JustAttributes()
			if attr, ok := attrs["targets"]; ok {
				return &FileError{
					Path:    f.path,
					Line:    attr.NameRange.Start.Line,
					Message: `plugin "plan" no longer has a "targets" option`,
					Hint:    "remove it and use -target or pins; a run with neither covers every resource",
				}
			}
		}
	}
	return nil
}

type unreadItem struct {
	kind string
	name string
	hint string
	at   hcl.Pos
}

// rejectUnreadAtRoot reports the first top-level item that no part of tfui reads
// from a root file. Without a root block the member settings are read, except
// risk_policy, which ResolveRiskPolicy takes from the defaults block alone.
func (f *configFile) rejectUnreadAtRoot() error {
	reads := rootBlocks
	if !f.declaresRootBlock() {
		reads = []string{"var_file", "var", "workspace"}
	}

	var unread []unreadItem
	for name, attr := range f.body.Attributes {
		unread = append(unread, unreadItem{"argument", name, rootPlacementHint(name, nil), attr.NameRange.Start})
	}
	for _, block := range f.body.Blocks {
		if !slices.Contains(reads, block.Type) {
			unread = append(unread, unreadItem{"block", block.Type, rootPlacementHint(block.Type, block.Labels), block.TypeRange.Start})
			continue
		}
		if block.Type != "workspace" {
			continue
		}
		if attr, ok := block.Body.Attributes[riskPolicyAttribute]; ok {
			unread = append(unread, unreadItem{"argument", attr.Name, rootPlacementHint(attr.Name, nil), attr.NameRange.Start})
		}
	}
	if len(unread) == 0 {
		return nil
	}

	first := slices.MinFunc(unread, func(a, b unreadItem) int { return cmp.Compare(a.at.Byte, b.at.Byte) })
	return &FileError{
		Path:    f.path,
		Line:    first.at.Line,
		Message: fmt.Sprintf("%s %q is not read here", first.kind, first.name),
		Hint:    first.hint,
	}
}

func rootPlacementHint(name string, labels []string) string {
	switch name {
	case "plugin":
		id := "<id>"
		if len(labels) > 0 {
			id = labels[0]
		}
		return fmt.Sprintf("move it into defaults { plugin %q { ... } }", id)
	case "parallelism", "lock", riskPolicyAttribute:
		return "move it into defaults { ... }"
	case "bin":
		return "move it into terraform { ... }"
	case "var_file":
		return "move it into defaults { ... }, or into the member's own tfui.hcl"
	case "var", "workspace":
		return "move it into the member's own tfui.hcl"
	case "lock_timeout":
		return "move it into defaults { ... }, or into a workspace block of the member's tfui.hcl"
	}
	return "the root tfui.hcl reads terraform, member and defaults blocks"
}

type hclRootFile struct {
	Terraform *hclTerraformBlock `hcl:"terraform,block"`
	Members   []hclMemberBlock   `hcl:"member,block"`
	Defaults  *hclDefaultsBlock  `hcl:"defaults,block"`
	Remain    hcl.Body           `hcl:",remain"`
}

type hclTerraformBlock struct {
	Bin string `hcl:"bin,optional"`
}

type hclMemberBlock struct {
	Path string `hcl:"path,label"`
}

type hclDefaultsBlock struct {
	Parallelism int              `hcl:"parallelism,optional"`
	Lock        *bool            `hcl:"lock"`
	LockTimeout *hcl.Attribute   `hcl:"lock_timeout,optional"`
	VarFiles    []hclVarFile     `hcl:"var_file,block"`
	Plugins     []hclPluginBlock `hcl:"plugin,block"`
	RiskPolicy  *hcl.Attribute   `hcl:"risk_policy,optional"`
	Body        hcl.Body         `hcl:",body"`
}

type hclVarFile struct {
	Path string `hcl:"path,label"`
}

type hclPluginBlock struct {
	Name      string    `hcl:"name,label"`
	Enabled   *bool     `hcl:"enabled"`
	Remain    hcl.Body  `hcl:",remain"`
	TypeRange hcl.Range `hcl:",type_range"`
}

func convertRootFile(path string, raw *hclRootFile) (*RootConfig, error) {
	cfg := &RootConfig{}

	if raw.Terraform != nil {
		cfg.Terraform.Bin = raw.Terraform.Bin
	}

	for _, m := range raw.Members {
		cfg.Members = append(cfg.Members, MemberConfig(m))
	}
	if len(cfg.Members) == 0 {
		cfg.Members = []MemberConfig{{Path: DefaultMemberPath}}
	}

	if raw.Defaults != nil {
		cfg.Defaults.Parallelism = raw.Defaults.Parallelism
		cfg.Defaults.Lock = raw.Defaults.Lock

		for _, vf := range raw.Defaults.VarFiles {
			cfg.Defaults.VarFiles = append(cfg.Defaults.VarFiles, vf.Path)
		}

		if raw.Defaults.LockTimeout != nil {
			lockTimeout, err := stringValue(path, raw.Defaults.LockTimeout)
			if err != nil {
				return nil, err
			}
			cfg.Defaults.LockTimeout = lockTimeout
		}

		plugins, err := convertPluginBlocks(path, raw.Defaults.Plugins)
		if err != nil {
			return nil, err
		}
		cfg.Defaults.Plugins = plugins
	}

	return cfg, nil
}

func convertPluginBlocks(path string, blocks []hclPluginBlock) (map[string]PluginSettings, error) {
	if len(blocks) == 0 {
		return nil, nil
	}
	plugins := make(map[string]PluginSettings, len(blocks))
	for _, block := range blocks {
		line := block.TypeRange.Start.Line
		if first, ok := plugins[block.Name]; ok {
			return nil, &FileError{
				Path:    path,
				Line:    line,
				Message: fmt.Sprintf("plugin %q is configured twice", block.Name),
				Hint:    fmt.Sprintf("merge it with the block on line %d", first.Source.Line),
			}
		}
		options, lines, diags := extractPluginOptions(block.Remain)
		if diags.HasErrors() {
			return nil, newDiagnosticError(path, diags)
		}
		plugins[block.Name] = PluginSettings{
			Enabled: block.Enabled == nil || *block.Enabled,
			Options: options,
			Source:  PluginSource{Path: path, Line: line, OptionLines: lines},
		}
	}
	return plugins, nil
}

func extractPluginOptions(body hcl.Body) (map[string]interface{}, map[string]int, hcl.Diagnostics) {
	attrs, diags := body.JustAttributes()
	if len(attrs) == 0 {
		return nil, nil, diags
	}
	opts := make(map[string]interface{}, len(attrs))
	lines := make(map[string]int, len(attrs))
	for name, attr := range attrs {
		val, valueDiags := attr.Expr.Value(nil)
		diags = append(diags, valueDiags...)
		opts[name] = pluginOptionValue(val)
		lines[name] = attr.NameRange.Start.Line
	}
	return opts, lines, diags
}

// stringValue reads an argument that takes a string and nothing else.
func stringValue(path string, attr *hcl.Attribute) (string, error) {
	val, diags := attr.Expr.Value(nil)
	if diags.HasErrors() {
		return "", newDiagnosticError(path, diags)
	}
	if val.IsNull() || val.Type() != cty.String {
		return "", &FileError{
			Path:    path,
			Line:    attr.NameRange.Start.Line,
			Message: fmt.Sprintf("argument %q must be a string", attr.Name),
			Hint:    "put the value in quotes",
		}
	}
	return val.AsString(), nil
}

// pluginOptionValue converts one HCL attribute into the plugin option types the
// SDK exposes to plugins: string, bool, float64, and []string. Anything else has
// no reader on the plugin side, so it becomes nil: the option stays in the
// settings for the plugin's validation to reject.
func pluginOptionValue(val cty.Value) interface{} {
	switch {
	case val.IsNull() || !val.IsKnown():
		return nil
	case val.Type() == cty.String:
		return val.AsString()
	case val.Type() == cty.Bool:
		return val.True()
	case val.Type() == cty.Number:
		f, _ := val.AsBigFloat().Float64()
		return f
	case isStringSequence(val.Type()):
		return stringsFromCty(val)
	}
	return nil
}

// isStringSequence reports whether a value can be read as an ordered sequence.
// Maps and objects iterate too, but they carry keys no plugin option consumes —
// and AsValueSlice does not accept them.
func isStringSequence(t cty.Type) bool {
	return t.IsTupleType() || t.IsListType() || t.IsSetType()
}

// stringsFromCty collects the string elements of a tuple or list value and skips
// the others. A list given to an option that takes one value, such as the risk
// threshold, must stay in the options for its validation to reject it.
func stringsFromCty(val cty.Value) []string {
	out := []string{}
	for _, elem := range val.AsValueSlice() {
		if elem.Type() == cty.String && !elem.IsNull() {
			out = append(out, elem.AsString())
		}
	}
	return out
}
