package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

const HCLConfigFileName = "tfui.hcl"

// configFile is one parsed tfui.hcl. Reading it adds to diags and goes on, so that
// err knows every error.
type configFile struct {
	path      string
	dir       string
	body      *hclsyntax.Body
	diags     hcl.Diagnostics
	redefined hcl.Diagnostics // each risk_policy given again
}

func parseConfigFile(dir string) (*configFile, error) {
	path := filepath.Join(dir, HCLConfigFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	parsed, diags := hclsyntax.ParseConfig(data, path, hcl.InitialPos)
	file := &configFile{path: path, dir: dir, body: parsed.Body.(*hclsyntax.Body)}
	var syntax hcl.Diagnostics
	for _, diag := range diags {
		switch {
		case diag.Summary != "Attribute redefined":
			syntax = append(syntax, diag)
		case string(diag.Subject.SliceBytes(data)) == riskPolicyAttribute:
			file.redefined = append(file.redefined, diag)
		default:
			file.diags = append(file.diags, diag)
		}
	}
	if syntax.HasErrors() {
		return nil, newFileError(path, syntax)
	}
	return file, nil
}

func (f *configFile) err() error {
	if !f.diags.HasErrors() {
		return nil
	}
	return newFileError(f.path, f.diags)
}

func (f *configFile) reject(at hcl.Range, summary, detail string) {
	f.diags = append(f.diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: summary, Detail: detail, Subject: &at})
}

// content reads body by schema. HCL accepts a second block of a name; here it is an error,
// except where both blocks count.
func (f *configFile) content(body hcl.Body, schema *hcl.BodySchema) *hcl.BodyContent {
	content, diags := body.Content(schema)
	f.diags = append(f.diags, diags...)
	lines := make(map[string]int)
	for _, block := range content.Blocks {
		if block.Type == "member" || block.Type == "var_file" {
			continue
		}
		name := block.Type
		for _, label := range block.Labels {
			name += fmt.Sprintf(" %q", label)
		}
		if line, repeated := lines[name]; repeated {
			f.reject(block.TypeRange, "Duplicate block", fmt.Sprintf("The block %s is already on line %d.", name, line))
			continue
		}
		lines[name] = block.TypeRange.Start.Line
	}
	return content
}

// decode reads the argument name into target and reports whether it did. HCL rejects a
// null and a value that does not convert to the type of target.
func (f *configFile) decode(attrs hcl.Attributes, name string, target any) bool {
	attr, ok := attrs[name]
	if !ok {
		return false
	}
	if diags := gohcl.DecodeExpression(attr.Expr, nil, target); diags.HasErrors() {
		f.diags = append(f.diags, diags[0]) // the others follow from it
		return false
	}
	return true
}

// decodeSet is decode for a text that tfui takes for not set when it is empty.
func (f *configFile) decodeSet(attrs hcl.Attributes, name string, target *string) {
	if f.decode(attrs, name, target) && *target == "" {
		f.reject(attrs[name].NameRange, "Empty value", fmt.Sprintf("The argument %q would be ignored.", name))
	}
}

// labels reads the blocks that hold only their label.
func (f *configFile) labels(blocks hcl.Blocks) []string {
	var labels []string
	for _, block := range blocks {
		f.content(block.Body, &hcl.BodySchema{})
		labels = append(labels, block.Labels[0])
	}
	return labels
}
