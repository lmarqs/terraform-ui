package sdk

import (
	"os"
	"path/filepath"
)

// TempPlanFolderPrefix starts the name of every folder NewTempPlanFile makes in
// the system's temp folder.
const TempPlanFolderPrefix = "tfui-plan-"

// PlanFile represents a reference to a terraform plan file on disk.
// It distinguishes between temporary plan files (owned by tfui, cleaned up
// automatically) and user-provided plan files (never deleted).
type PlanFile struct {
	path   string
	folder string // the folder tfui made for the file, empty for the user's
}

// NewTempPlanFile makes a folder for a plan file, which Cleanup removes with
// all it holds. Terraform makes a plan file readable by every user, so only this
// one can read the folder.
func NewTempPlanFile() (PlanFile, error) {
	folder, err := os.MkdirTemp("", TempPlanFolderPrefix+"*")
	if err != nil {
		return PlanFile{}, err
	}
	return PlanFile{path: filepath.Join(folder, "plan.tfplan"), folder: folder}, nil
}

// NewUserPlanFile creates a PlanFile that is never removed on Cleanup.
func NewUserPlanFile(path string) PlanFile {
	return PlanFile{path: path}
}

// Path returns the filesystem path to the plan file.
func (f PlanFile) Path() string {
	return f.path
}

// Cleanup removes a temporary plan file and its folder.
// For user-provided files this is a no-op. Safe to call on a zero-value PlanFile.
func (f PlanFile) Cleanup() {
	_ = os.RemoveAll(f.folder)
}

// IsZero reports whether this is an uninitialized PlanFile.
func (f PlanFile) IsZero() bool {
	return f.path == ""
}
