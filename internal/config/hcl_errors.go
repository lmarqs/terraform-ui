package config

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

const (
	quoteHint = "put the value in quotes"
	mergeHint = "merge it with the block on line %d"
)

type ConfigNotFoundError struct {
	Dir string
}

func (e *ConfigNotFoundError) Error() string {
	return "config file not found in " + e.Dir
}

// FileError is a setting tfui cannot use, at its place in a tfui.hcl.
type FileError struct {
	Path    string
	Line    int
	Message string
	Hint    string
}

func (e *FileError) Error() string {
	text := fmt.Sprintf("%s:%d: %s", e.Path, e.Line, e.Message)
	if e.Hint != "" {
		text += "\n\nhint: " + e.Hint
	}
	return text
}

// firstDiagnostic returns the one nearest the top of the file: HCL walks
// attributes in map order, so its own order changes between runs.
func firstDiagnostic(diags hcl.Diagnostics) *hcl.Diagnostic {
	return slices.MinFunc(diags, func(a, b *hcl.Diagnostic) int {
		return cmp.Compare(a.Subject.Start.Byte, b.Subject.Start.Byte)
	})
}

func newDiagnosticError(path string, first *hcl.Diagnostic) *FileError {
	return &FileError{Path: path, Line: first.Subject.Start.Line, Message: first.Summary + ": " + first.Detail}
}

// newDecodeError names the setting that holds a value HCL rejects, which HCL's
// own text leaves out.
func newDecodeError(file *configFile, diags hcl.Diagnostics) *FileError {
	first := firstDiagnostic(diags)
	err := newDiagnosticError(file.path, first)
	setting, attr := settingAt(file.body, first.Subject.Start.Byte)
	if attr == nil {
		return err
	}
	err.Message = setting + ": " + err.Message
	// Quotes do not help an argument that takes a bool or a number.
	if isUnquotedWord(attr.Expr) && !slices.Contains([]string{"enabled", "lock", "parallelism"}, attr.Name) {
		err.Hint = quoteHint
	}
	return err
}

// settingAt finds the argument whose value covers offset, and names it.
func settingAt(body *hclsyntax.Body, offset int) (string, *hclsyntax.Attribute) {
	for _, attr := range body.Attributes {
		if attr.Expr.Range().ContainsOffset(offset) {
			return fmt.Sprintf("argument %q", attr.Name), attr
		}
	}
	for _, block := range body.Blocks {
		setting, attr := settingAt(block.Body, offset)
		if attr == nil {
			continue
		}
		if block.Type == "plugin" && attr.Name != "enabled" {
			setting = fmt.Sprintf("plugin %q option %q", block.Labels[0], attr.Name)
		}
		return setting, attr
	}
	return "", nil
}

func isUnquotedWord(expr hclsyntax.Expression) bool {
	traversal, ok := expr.(*hclsyntax.ScopeTraversalExpr)
	return ok && len(traversal.Traversal) == 1
}

func newSyntaxError(path string, diags hcl.Diagnostics) *FileError {
	err := newDiagnosticError(path, firstDiagnostic(diags))
	err.Hint = "check HCL syntax in tfui.hcl"
	return err
}
