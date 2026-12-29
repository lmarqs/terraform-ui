//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestForceUnlock_GivenEmptyStdin_ShouldUnlockOnlyWithForce(t *testing.T) {
	var unlocks atomic.Int32
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "UNLOCK":
			unlocks.Add(1)
		case http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer backend.Close()
	dir := t.TempDir()
	config := fmt.Sprintf("terraform {\n  backend \"http\" {\n    address        = %q\n    lock_address   = %q\n    unlock_address = %q\n  }\n}\n",
		backend.URL, backend.URL, backend.URL)
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("terraform", "-chdir="+dir, "init", "-input=false").CombinedOutput(); err != nil {
		t.Fatalf("terraform init: %v\n%s", err, out)
	}

	_, stderr, err := runTfui("force-unlock", "abc", "-project", dir)
	if !isExitCode(err, 1) || !strings.Contains(stderr, "Error asking for confirmation") {
		t.Errorf("without -force: err %v stderr %q, want exit 1 and terraform's error", err, stderr)
	}
	if got := unlocks.Load(); got != 0 {
		t.Fatalf("without -force: %d unlock requests, want none", got)
	}

	if _, stderr, err := runTfui("force-unlock", "-force", "abc", "-project", dir); err != nil {
		t.Errorf("with -force: %v\n%s", err, stderr)
	}
	if got := unlocks.Load(); got != 1 {
		t.Errorf("with -force: %d unlock requests, want 1", got)
	}
}
