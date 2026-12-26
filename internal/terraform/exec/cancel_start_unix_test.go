//go:build unix

package exec

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// terraformExecCalls are the operations that run terraform through terraform-exec.
var terraformExecCalls = map[string]func(context.Context, *ExecService) error{
	"plan": func(ctx context.Context, s *ExecService) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err },
	"plan json": func(ctx context.Context, s *ExecService) error {
		_, err := s.PlanJSON(ctx, sdk.PlanOptions{})
		return err
	},
	"apply":            func(ctx context.Context, s *ExecService) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
	"state":            func(ctx context.Context, s *ExecService) error { _, err := s.StateList(ctx); return err },
	"validate":         func(ctx context.Context, s *ExecService) error { _, err := s.Validate(ctx); return err },
	"output":           func(ctx context.Context, s *ExecService) error { _, err := s.Output(ctx); return err },
	"refresh":          func(ctx context.Context, s *ExecService) error { return s.Refresh(ctx) },
	"init":             func(ctx context.Context, s *ExecService) error { return s.Init(ctx, sdk.InitOptions{}) },
	"version":          func(ctx context.Context, s *ExecService) error { _, err := s.Version(ctx); return err },
	"force-unlock":     func(ctx context.Context, s *ExecService) error { return s.ForceUnlock(ctx, "id") },
	"state rm":         func(ctx context.Context, s *ExecService) error { return s.StateRm(ctx, "a.b") },
	"state mv":         func(ctx context.Context, s *ExecService) error { return s.StateMove(ctx, "a.b", "a.c") },
	"import":           func(ctx context.Context, s *ExecService) error { return s.Import(ctx, "a.b", "id") },
	"taint":            func(ctx context.Context, s *ExecService) error { return s.Taint(ctx, "a.b") },
	"untaint":          func(ctx context.Context, s *ExecService) error { return s.Untaint(ctx, "a.b") },
	"workspace show":   func(ctx context.Context, s *ExecService) error { _, err := s.Workspace(ctx); return err },
	"workspace list":   func(ctx context.Context, s *ExecService) error { _, err := s.WorkspaceList(ctx); return err },
	"workspace select": func(ctx context.Context, s *ExecService) error { return s.WorkspaceSelect(ctx, "dev") },
	"workspace new": func(ctx context.Context, s *ExecService) error {
		return s.WorkspaceNew(ctx, "dev", sdk.WorkspaceNewOptions{})
	},
	"workspace delete": func(ctx context.Context, s *ExecService) error {
		return s.WorkspaceDelete(ctx, "dev", sdk.WorkspaceDeleteOptions{})
	},
}

// The fake overfills the pipe, so a terraform that nothing reads from or waits for never ends.
func TestExecService_WhenCancelledWhileTerraformStarts_ShouldReturnACancellationAndLeaveNoProcess(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "terraform")
	script := `#!/bin/sh
[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; exit 0; }
head -c 200000 /dev/zero
`
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, call := range terraformExecCalls {
		t.Run(name, func(t *testing.T) {
			svc := NewExecService(dir, binary, terraform.NewServiceCache())
			start := time.Now()
			_ = call(context.Background(), svc)
			whole := time.Since(start)

			for range 40 {
				ctx, cancel := context.WithCancel(context.Background())
				timer := time.AfterFunc(time.Duration(rand.Int63n(int64(whole))), cancel)
				err := call(ctx, NewExecService(dir, binary, terraform.NewServiceCache()))
				timer.Stop()
				if err != nil && strings.Contains(err.Error(), "PANIC") {
					t.Fatalf("error = %q, want one that can be formatted", err)
				}
				cancel()
				if pid, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil); !errors.Is(err, syscall.ECHILD) {
					t.Fatalf("terraform is still running or was not reaped (wait4 = %d, %v)", pid, err)
				}
			}
		})
	}
}
