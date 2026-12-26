//go:build unix

package terraform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// The commands reach sh one at a time, so whatever sh has not read yet is
// there for a console that inherits its stdin to consume.
func TestMacroService_WhenConsoleReplayedInAShell_ShouldLeaveTheNextCommandToTheShell(t *testing.T) {
	dir := t.TempDir()
	stub, ran := filepath.Join(dir, "terraform"), filepath.Join(dir, "ran")
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\n[ \"$1\" != console ] || cat > /dev/null\n", ran)
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := NewMacroService(stub, nil, "")
	if _, err := svc.Console(context.Background(), "var.secret"); !errors.Is(err, sdk.ErrNotRun) {
		t.Fatal(err)
	}
	if err := svc.Taint(context.Background(), "aws_instance.web"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sh := exec.CommandContext(ctx, "sh")
	stdin, err := sh.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.Start(); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range svc.Commands() {
		if _, err := fmt.Fprintln(stdin, cmd.String()); err != nil {
			t.Fatal(err)
		}
		for ctx.Err() == nil {
			if _, err := os.Stat(ran); err == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := sh.Wait(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(ran)
	if err != nil {
		t.Fatal(err)
	}
	if want := "console\ntaint aws_instance.web\n"; string(got) != want {
		t.Errorf("sh ran %q, want %q", got, want)
	}
}
