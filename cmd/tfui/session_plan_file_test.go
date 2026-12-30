package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
)

// tempWatcher lists what the temp folder holds at the first write to stdout.
type tempWatcher struct {
	dir     string
	written bool
	left    []string
}

func (w *tempWatcher) Write(data []byte) (int, error) {
	if !w.written {
		w.written = true
		w.left, _ = filepath.Glob(filepath.Join(w.dir, "*"))
	}
	return len(data), nil
}

// The reader of stdout can close it early, and that write then ends tfui.
func TestRunPlugin_WhenItWritesStdout_ShouldHaveRemovedThePlanFile(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		activate func(sdk.Plugin) tea.Cmd
	}{
		{"plan", "plan", func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{}) }},
		{"plan -json", "plan", func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{JSON: true}) }},
		{"risk", "risk", func(p sdk.Plugin) tea.Cmd { return p.(*tfuirisk.Plugin).Activate(tfuirisk.Input{}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, temp := t.TempDir(), t.TempDir()
			t.Setenv("TMPDIR", temp)
			if err := os.WriteFile(filepath.Join(dir, "show.json"), []byte(sessionPlanJSON), 0o600); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "terraform")
			script := `#!/bin/sh
case "$1" in
version) echo '{"terraform_version":"1.14.0"}' ;;
workspace) echo default ;;
plan) for arg; do case "$arg" in -out=*) echo secret > "${arg#-out=}" && : > planned ;; esac; done; exit 2 ;;
show) cat show.json ;;
*) exit 1 ;;
esac
`
			if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			stdout := &tempWatcher{dir: temp}
			session := &Session{
				cfg:          config.Config{Dir: dir, Terraform: config.TerraformConfig{Bin: binary}},
				silentStderr: true,
				effects:      Effects{Stdout: stdout, Stderr: io.Discard},
			}

			err := session.RunPlugin(context.Background(), tc.id, tc.activate)

			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "planned")); err != nil {
				t.Fatalf("terraform wrote no plan file: %v", err)
			}
			if !stdout.written || len(stdout.left) != 0 {
				t.Errorf("wrote stdout = %v with %v in the temp folder; want true and nothing",
					stdout.written, stdout.left)
			}
		})
	}
}
