package sdk_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestNewTempPlanFile_WhenCleanedUp_ShouldLeaveNoFolder(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)

	f, err := sdk.NewTempPlanFile()
	if err != nil || f.IsZero() {
		t.Fatalf("NewTempPlanFile() = %q, %v; want a path", f.Path(), err)
	}
	if err := os.WriteFile(f.Path(), []byte("plan data"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Dir(f.Path()))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Errorf("folder mode = %o, want 700", mode)
	}

	f.Cleanup()

	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("temp folder holds %v after Cleanup (%v), want nothing", left, err)
	}
}

func TestNewTempPlanFile_WhenTheFolderCannotBeMade_ShouldReturnTheError(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	f, err := sdk.NewTempPlanFile()

	if !errors.Is(err, os.ErrNotExist) || !f.IsZero() {
		t.Errorf("NewTempPlanFile() = %q, %v; want no path and that the folder is missing", f.Path(), err)
	}
}

func TestNewUserPlanFile(t *testing.T) {
	t.Run("Path returns the provided path", func(t *testing.T) {
		f := sdk.NewUserPlanFile("/home/user/saved.plan")
		if f.Path() != "/home/user/saved.plan" {
			t.Errorf("Path() = %q, want %q", f.Path(), "/home/user/saved.plan")
		}
	})

	t.Run("IsZero returns false", func(t *testing.T) {
		f := sdk.NewUserPlanFile("/home/user/saved.plan")
		if f.IsZero() {
			t.Error("IsZero() = true, want false")
		}
	})

	t.Run("Cleanup does not remove the file", func(t *testing.T) {
		tmp := t.TempDir()
		path := filepath.Join(tmp, "user.plan")
		if err := os.WriteFile(path, []byte("plan data"), 0o600); err != nil {
			t.Fatal(err)
		}

		f := sdk.NewUserPlanFile(path)
		f.Cleanup()

		if _, err := os.Stat(path); err != nil {
			t.Errorf("file was removed after Cleanup, err = %v", err)
		}
	})
}

func TestPlanFile_ZeroValue(t *testing.T) {
	var f sdk.PlanFile

	t.Run("Path returns empty string", func(t *testing.T) {
		if f.Path() != "" {
			t.Errorf("Path() = %q, want empty", f.Path())
		}
	})

	t.Run("IsZero returns true", func(t *testing.T) {
		if !f.IsZero() {
			t.Error("IsZero() = false, want true")
		}
	})

	t.Run("Cleanup does not panic", func(t *testing.T) {
		f.Cleanup() // must not panic
	})
}
