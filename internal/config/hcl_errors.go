package config

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/hashicorp/hcl/v2"
)

// FileError is a setting tfui cannot use, at its place in a tfui.hcl.
type FileError struct {
	Path    string
	Line    int
	Message string
}

func (e *FileError) Error() string {
	return fmt.Sprintf("%s:%d: %s\n\nhint: see https://lmarqs.github.io/terraform-ui/guides/configuration.html", e.Path, e.Line, e.Message)
}

// newFileError reports the diagnostic nearest the top of the file: HCL walks
// arguments in map order, so its own order changes between runs.
func newFileError(path string, diags hcl.Diagnostics) *FileError {
	first := slices.MinFunc(diags, func(a, b *hcl.Diagnostic) int {
		return cmp.Compare(a.Subject.Start.Byte, b.Subject.Start.Byte)
	})
	return &FileError{Path: path, Line: first.Subject.Start.Line, Message: first.Summary + ": " + first.Detail}
}
