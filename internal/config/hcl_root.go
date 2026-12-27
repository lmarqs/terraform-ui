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

// HasConfigFile reports whether dir has a tfui.hcl, readable or not.
func HasConfigFile(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, HCLConfigFileName))
	return err == nil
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

// LoadBinAndEnabled reads only the binary and which plugins are enabled from the root file
// in dir, for a command that needs nothing else of a file that Load rejects. It returns nil
// when it cannot read them.
func LoadBinAndEnabled(dir string) *RootConfig {
	file, err := parseConfigFile(dir)
	if err != nil || file.syntax.HasErrors() {
		return nil
	}
	var raw struct {
		Terraform *struct {
			Bin    string   `hcl:"bin,optional"`
			Remain hcl.Body `hcl:",remain"`
		} `hcl:"terraform,block"`
		Defaults *struct {
			Plugins []hclPluginBlock `hcl:"plugin,block"`
			Remain  hcl.Body         `hcl:",remain"`
		} `hcl:"defaults,block"`
		Remain hcl.Body `hcl:",remain"`
	}
	if diags := gohcl.DecodeBody(file.body, nil, &raw); diags.HasErrors() {
		return nil
	}
	root := &RootConfig{Defaults: DefaultsConfig{Plugins: map[string]PluginSettings{}}}
	if raw.Terraform != nil {
		root.Terraform.Bin = raw.Terraform.Bin
	}
	if raw.Defaults != nil {
		for _, plugin := range raw.Defaults.Plugins {
			root.Defaults.Plugins[plugin.Name] = PluginSettings{Enabled: plugin.Enabled == nil || *plugin.Enabled}
		}
	}
	return root
}

// declaresRootBlock reports whether the file configures the project. One that
// does not is also the file of the project's only member, the project root.
func (f *configFile) declaresRootBlock() bool {
	return slices.ContainsFunc(f.body.Blocks, func(block *hclsyntax.Block) bool {
		return slices.Contains(rootBlocks, block.Type)
	})
}

func (f *configFile) defaultsBodies() []*hclsyntax.Body {
	var bodies []*hclsyntax.Body
	for _, block := range f.body.Blocks {
		if block.Type == "defaults" {
			bodies = append(bodies, block.Body)
		}
	}
	return bodies
}

// decodeRoot also returns the member settings of a file without a root block.
func decodeRoot(file *configFile) (*RootConfig, *ChildConfig, error) {
	if err := file.rejectPlanTargets(); err != nil {
		return nil, nil, err
	}
	if file.syntax.HasErrors() {
		return nil, nil, newSyntaxError(file.path, file.syntax)
	}

	for _, body := range file.defaultsBodies() {
		if err := file.rejectUnread(unreadItems(body, nil, defaultsPlacementHint)); err != nil {
			return nil, nil, err
		}
	}

	if err := file.rejectNull(); err != nil {
		return nil, nil, err
	}

	var raw hclRootFile
	if diags := gohcl.DecodeBody(file.body, nil, &raw); diags.HasErrors() {
		return nil, nil, newDecodeError(file, diags)
	}
	cfg, err := convertRootFile(file, &raw)
	if err != nil {
		return nil, nil, err
	}
	if raw.Defaults != nil {
		cfg.Defaults.RiskPolicy = file.redefinitions.readSelector(raw.Defaults.Body, raw.Defaults.RiskPolicy, file.dir)
	}
	if file.redefinitions.pending.HasErrors() {
		return nil, nil, newSyntaxError(file.path, file.redefinitions.pending)
	}

	if err := file.rejectUnreadAtRoot(); err != nil {
		return nil, nil, err
	}
	if file.declaresRootBlock() {
		return cfg, nil, nil
	}
	member, err := decodeMember(file)
	if err != nil {
		return nil, nil, err
	}
	return cfg, member, nil
}

// rejectPlanTargets runs before every other check, even on a file with syntax
// errors, because targets left its author believing that an apply is limited. It
// ignores diagnostics: HCL still returns the blocks and attributes it found.
func (f *configFile) rejectPlanTargets() error {
	bodies := append([]*hclsyntax.Body{f.body}, f.defaultsBodies()...)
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

// rejectNull reports the first lock or enabled that is null, which gohcl reads as not
// set. It rejects null for the other root arguments itself.
func (f *configFile) rejectNull() error {
	reads := map[string]string{"defaults": "lock", "plugin": "enabled"}
	blocks := slices.Clone(f.body.Blocks)
	for _, body := range f.defaultsBodies() {
		blocks = append(blocks, body.Blocks...)
	}
	for _, block := range blocks {
		attr, ok := block.Body.Attributes[reads[block.Type]]
		if !ok {
			continue
		}
		if val, diags := attr.Expr.Value(nil); !diags.HasErrors() && val.IsNull() {
			return f.newArgumentError(attr.NameRange.Start.Line, attr.Name, "has no value", "remove it, or give it true or false")
		}
	}
	return nil
}

func (f *configFile) newArgumentError(line int, name, problem, hint string) error {
	return &FileError{Path: f.path, Line: line, Message: fmt.Sprintf("argument %q %s", name, problem), Hint: hint}
}

type unreadItem struct {
	kind string
	name string
	hint string
	at   hcl.Pos
}

// unreadItems lists the arguments and the blocks of body that are not in reads
// and that placementHint has a hint for.
func unreadItems(body *hclsyntax.Body, reads []string, placementHint func(name string, labels []string) string) []unreadItem {
	var unread []unreadItem
	add := func(kind, name string, labels []string, at hcl.Pos) {
		if hint := placementHint(name, labels); hint != "" {
			unread = append(unread, unreadItem{kind, name, hint, at})
		}
	}
	for name, attr := range body.Attributes {
		add("argument", name, nil, attr.NameRange.Start)
	}
	for _, block := range body.Blocks {
		if !slices.Contains(reads, block.Type) {
			add("block", block.Type, block.Labels, block.TypeRange.Start)
		}
	}
	return unread
}

// rejectUnread reports the first item in source order.
func (f *configFile) rejectUnread(unread []unreadItem) error {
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

// rejectUnreadAtRoot reports the first top-level item that no part of tfui reads
// from a root file. Without a root block the member settings are read, except
// risk_policy, which ResolveRiskPolicy takes from the defaults block alone.
func (f *configFile) rejectUnreadAtRoot() error {
	if f.declaresRootBlock() {
		return f.rejectUnread(unreadItems(f.body, rootBlocks, rootPlacementHint))
	}
	unread := unreadItems(f.body, []string{"var_file", "var", "workspace"}, rootPlacementHint)
	for _, block := range f.body.Blocks {
		if attr, ok := block.Body.Attributes[riskPolicyAttribute]; ok && block.Type == "workspace" {
			unread = append(unread, unreadItem{"argument", attr.Name, rootPlacementHint(attr.Name, nil), attr.NameRange.Start})
		}
	}
	return f.rejectUnread(unread)
}

// rejectRepeated reports the second block of blockType that has the same label.
// hint takes the line of the first one.
func (f *configFile) rejectRepeated(body hcl.Body, blockType, hint string) error {
	lines := make(map[string]int)
	for _, block := range body.(*hclsyntax.Body).Blocks {
		if block.Type != blockType {
			continue
		}
		label, line := block.Labels[0], block.TypeRange.Start.Line
		if first, ok := lines[label]; ok {
			return &FileError{
				Path:    f.path,
				Line:    line,
				Message: fmt.Sprintf("%s %q is configured twice", blockType, label),
				Hint:    fmt.Sprintf(hint, first),
			}
		}
		lines[label] = line
	}
	return nil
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

// defaultsPlacementHint knows the settings whose place is outside defaults; HCL
// reports the other unread ones.
func defaultsPlacementHint(name string, labels []string) string {
	switch name {
	case "var", "workspace", "bin":
		return rootPlacementHint(name, labels)
	}
	return ""
}

type hclRootFile struct {
	Terraform *hclTerraformBlock `hcl:"terraform,block"`
	Members   []hclMemberBlock   `hcl:"member,block"`
	Defaults  *hclDefaultsBlock  `hcl:"defaults,block"`
	Remain    hcl.Body           `hcl:",remain"`
}

type hclTerraformBlock struct {
	Bin  string   `hcl:"bin,optional"`
	Body hcl.Body `hcl:",body"`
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

func convertRootFile(file *configFile, raw *hclRootFile) (*RootConfig, error) {
	cfg := &RootConfig{}

	if raw.Terraform != nil {
		if attr, ok := raw.Terraform.Body.(*hclsyntax.Body).Attributes["bin"]; ok && raw.Terraform.Bin == "" {
			return nil, file.newArgumentError(attr.NameRange.Start.Line, "bin", "is empty", "remove it to run terraform from your PATH")
		}
		cfg.Terraform.Bin = raw.Terraform.Bin
	}

	for _, m := range raw.Members {
		cfg.Members = append(cfg.Members, MemberConfig(m))
	}
	if len(cfg.Members) == 0 {
		cfg.Members = []MemberConfig{{Path: DefaultMemberPath}}
	}

	if raw.Defaults != nil {
		if raw.Defaults.Parallelism < 0 {
			attr := raw.Defaults.Body.(*hclsyntax.Body).Attributes["parallelism"]
			return nil, file.newArgumentError(attr.NameRange.Start.Line, "parallelism", "must not be negative", "terraform takes 1 or more, and 0 for its default of 10")
		}
		cfg.Defaults.Parallelism = raw.Defaults.Parallelism
		cfg.Defaults.Lock = raw.Defaults.Lock

		for _, vf := range raw.Defaults.VarFiles {
			cfg.Defaults.VarFiles = append(cfg.Defaults.VarFiles, vf.Path)
		}

		if raw.Defaults.LockTimeout != nil {
			lockTimeout, err := lockTimeoutValue(file, raw.Defaults.LockTimeout)
			if err != nil {
				return nil, err
			}
			cfg.Defaults.LockTimeout = lockTimeout
		}

		if err := file.rejectRepeated(raw.Defaults.Body, "plugin", mergeHint); err != nil {
			return nil, err
		}
		plugins, err := convertPluginBlocks(file, raw.Defaults.Plugins)
		if err != nil {
			return nil, err
		}
		cfg.Defaults.Plugins = plugins
	}

	return cfg, nil
}

func convertPluginBlocks(file *configFile, blocks []hclPluginBlock) (map[string]PluginSettings, error) {
	if len(blocks) == 0 {
		return nil, nil
	}
	plugins := make(map[string]PluginSettings, len(blocks))
	for _, block := range blocks {
		options, lines, diags := extractPluginOptions(block.Remain)
		if diags.HasErrors() {
			return nil, newDecodeError(file, diags)
		}
		plugins[block.Name] = PluginSettings{
			Enabled: block.Enabled == nil || *block.Enabled,
			Options: options,
			Source:  PluginSource{Path: file.path, Line: block.TypeRange.Start.Line, OptionLines: lines},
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
func stringValue(file *configFile, attr *hcl.Attribute) (string, error) {
	val, diags := attr.Expr.Value(nil)
	if diags.HasErrors() {
		return "", newDecodeError(file, diags)
	}
	if val.IsNull() || val.Type() != cty.String {
		return "", &FileError{
			Path:    file.path,
			Line:    attr.NameRange.Start.Line,
			Message: fmt.Sprintf("argument %q must be a string", attr.Name),
			Hint:    quoteHint,
		}
	}
	return val.AsString(), nil
}

// lockTimeoutValue rejects "", which terraform rejects and tfui would take for no setting.
func lockTimeoutValue(file *configFile, attr *hcl.Attribute) (string, error) {
	value, err := stringValue(file, attr)
	if err == nil && value == "" {
		err = file.newArgumentError(attr.NameRange.Start.Line, attr.Name, "is empty", `remove it, or give a duration such as "30s"`)
	}
	return value, err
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
