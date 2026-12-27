package config

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/hashicorp/hcl/v2"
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

// newDiagnosticError reports the diagnostic nearest the top of the file: HCL
// walks attributes in map order, so its own order changes between runs.
func newDiagnosticError(path string, diags hcl.Diagnostics) *FileError {
	first := slices.MinFunc(diags, func(a, b *hcl.Diagnostic) int {
		return cmp.Compare(a.Subject.Start.Byte, b.Subject.Start.Byte)
	})
	return &FileError{Path: path, Line: first.Subject.Start.Line, Message: first.Summary + ": " + first.Detail}
}

func newSyntaxError(path string, diags hcl.Diagnostics) *FileError {
	err := newDiagnosticError(path, diags)
	err.Hint = "check HCL syntax in tfui.hcl"
	return err
}
