package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestRefuseTerraform_ShouldStartNoCommand(t *testing.T) {
	for name, call := range map[string]func(context.Context, sdk.Service) error{
		"plan": func(ctx context.Context, s sdk.Service) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err },
		"plan json": func(ctx context.Context, s sdk.Service) error {
			_, _, err := s.PlanJSON(ctx, sdk.PlanOptions{})
			return err
		},
		"apply":         func(ctx context.Context, s sdk.Service) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
		"validate":      func(ctx context.Context, s sdk.Service) error { _, err := s.Validate(ctx); return err },
		"validate json": func(ctx context.Context, s sdk.Service) error { _, err := s.ValidateJSON(ctx); return err },
		"output":        func(ctx context.Context, s sdk.Service) error { _, err := s.Output(ctx); return err },
		"output json":   func(ctx context.Context, s sdk.Service) error { _, err := s.OutputJSON(ctx); return err },
		"version":       func(ctx context.Context, s sdk.Service) error { _, err := s.Version(ctx); return err },
		"passthrough": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Passthrough(ctx, []string{"output"}, []string{"-raw", "url"}, false)
			return err
		},
		"version json": func(ctx context.Context, s sdk.Service) error { _, err := s.VersionJSON(ctx); return err },
		"init":         func(ctx context.Context, s sdk.Service) error { return s.Init(ctx, sdk.InitOptions{}) },
		"force-unlock": func(ctx context.Context, s sdk.Service) error {
			return s.ForceUnlock(ctx, "id", sdk.ForceUnlockOptions{Force: true})
		},
		"console":    func(ctx context.Context, s sdk.Service) error { _, err := s.Console(ctx, "1"); return err },
		"state list": func(ctx context.Context, s sdk.Service) error { _, err := s.StateList(ctx); return err },
		"state show": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Show(ctx, sdk.InstanceKey{Address: "a.b"}, "")
			return err
		},
		"state rm":         func(ctx context.Context, s sdk.Service) error { return s.StateRm(ctx, "a.b") },
		"state mv":         func(ctx context.Context, s sdk.Service) error { return s.StateMove(ctx, "a.b", "a.c") },
		"import":           func(ctx context.Context, s sdk.Service) error { return s.Import(ctx, "a.b", "id") },
		"taint":            func(ctx context.Context, s sdk.Service) error { return s.Taint(ctx, "a.b") },
		"untaint":          func(ctx context.Context, s sdk.Service) error { return s.Untaint(ctx, "a.b") },
		"workspace show":   func(ctx context.Context, s sdk.Service) error { _, err := s.Workspace(ctx); return err },
		"workspace list":   func(ctx context.Context, s sdk.Service) error { _, err := s.WorkspaceList(ctx); return err },
		"workspace select": func(ctx context.Context, s sdk.Service) error { return s.WorkspaceSelect(ctx, "w") },
		"workspace new": func(ctx context.Context, s sdk.Service) error {
			return s.WorkspaceNew(ctx, "w")
		},
		"workspace delete": func(ctx context.Context, s sdk.Service) error {
			return s.WorkspaceDelete(ctx, "w", sdk.WorkspaceDeleteOptions{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			ran := filepath.Join(dir, "ran")
			binary := filepath.Join(dir, "terraform")
			if err := os.WriteFile(binary, []byte("#!/bin/sh\necho \"$*\" >> '"+ran+"'\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			svc := NewExecService(dir, binary, terraform.NewServiceCache())
			refusal := errors.New("no workspace")
			svc.RefuseTerraform(refusal)

			for copied, s := range map[string]sdk.Service{"itself": svc, "WithSettings": svc.WithSettings(everySetting)} {
				if err := call(context.Background(), s); !errors.Is(err, refusal) {
					t.Errorf("%s: error = %v, want %v", copied, err, refusal)
				}
			}
			if calls, err := os.ReadFile(ran); err == nil {
				t.Errorf("terraform ran %q", calls)
			}
		})
	}
}

func TestRefuseTerraform_ShouldStillServeTheSeededPlan(t *testing.T) {
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(planFixturePath(t), nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	svc.RefuseTerraform(errors.New("no workspace"))

	if plan, err := svc.Plan(context.Background(), sdk.PlanOptions{}); err != nil || len(plan.Changes) == 0 {
		t.Errorf("Plan() = %v, %v, want the seeded plan", plan, err)
	}
}
