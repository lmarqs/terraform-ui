//go:build linux

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
)

// A forced exit does not wait for terraform, nor for the code that started it.
func TestRunPlugin_WhenRiskIsSignalledTwice_ShouldHaveRemovedThePlanFileAtTheExit(t *testing.T) {
	registered := holdSignals(t, true)
	dir, temp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temp)
	planFiles := func() []string {
		files, _ := filepath.Glob(filepath.Join(temp, "*", "*"))
		return files
	}
	binary := fakeTerraform(t, dir, namesWorkspace+`[ "$1" = plan ] || exit 1
trap '' INT
for arg; do case "$arg" in -out=*) echo secret > "${arg#-out=}" ;; esac; done
: > started
while [ ! -e release ]; do sleep 0.02; done
exit 1`)
	exited := make(chan []string, 1)
	exit := exitProcess
	t.Cleanup(func() { exitProcess = exit })
	exitProcess = func(int) { exited <- planFiles() }
	session := &Session{
		cfg:          config.Config{Dir: dir, Terraform: config.TerraformConfig{Bin: binary}},
		silentStderr: true,
		effects:      Effects{Stdout: io.Discard, Stderr: io.Discard},
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = session.RunPlugin(context.Background(), "risk", func(p sdk.Plugin) tea.Cmd {
			return p.(*tfuirisk.Plugin).Activate(tfuirisk.Input{})
		})
	}()
	waitForFile(t, filepath.Join(dir, "started"))
	if len(planFiles()) != 1 {
		t.Fatalf("plan files while terraform runs = %v, want one", planFiles())
	}

	signals := <-registered
	signals <- syscall.SIGINT
	signals <- syscall.SIGINT
	left := awaitInterrupt(t, exited, "the exit")
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	awaitInterrupt(t, ended, "the run to end")

	if len(left) != 0 {
		t.Errorf("plan files at the exit = %v, want none", left)
	}
}
