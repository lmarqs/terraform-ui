package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestInit_GivenASessionLogThatCannotBeMadePrivate_ShouldCloseItAndDiscardTheLog(t *testing.T) {
	resetLogger(t)
	logDir := t.TempDir()
	// A file of /proc is a regular file that refuses chmod, also from its owner.
	refusesChmod := fmt.Sprintf("/proc/%d/comm", os.Getpid())
	if err := os.Symlink(refusesChmod, filepath.Join(logDir, "session.log")); err != nil {
		t.Fatal(err)
	}

	Init(true, "1.0.0", "/work", "terraform", logDir)

	descriptors, err := filepath.Glob("/proc/self/fd/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if target, _ := os.Readlink(descriptor); target == refusesChmod {
			t.Errorf("descriptor %s still holds %s open", descriptor, target)
		}
	}
}
