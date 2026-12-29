package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestExecService_WithDir_GivenABoundService_ShouldLeaveTheSettingsBehind(t *testing.T) {
	svc, calls := answeringTerraform(t)
	bound := svc.WithSettings(everySetting)

	if _, err := bound.WithDir(t.TempDir()).Plan(context.Background(), sdk.PlanOptions{}); err != nil {
		t.Fatal(err)
	}

	for _, line := range calls() {
		for _, flag := range []string{"-var", "-parallelism=3", "-lock=false", "-lock-timeout=7s"} {
			if strings.Contains(line, flag) {
				t.Errorf("terraform ran %q, want no %s", line, flag)
			}
		}
	}
}

func TestExecService_WithSettings_ShouldServeTheSeededPlanAndState(t *testing.T) {
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(planFixturePath(t), nil); err != nil {
		t.Fatal(err)
	}
	cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "aws_instance.web"}}, nil)
	bound := NewExecService(t.TempDir(), "/nonexistent/terraform", cache).WithSettings(everySetting)

	if plan, err := bound.Plan(context.Background(), sdk.PlanOptions{}); err != nil || len(plan.Changes) == 0 {
		t.Errorf("Plan() = %+v, %v, want the seeded plan", plan, err)
	}
	if state, err := bound.StateList(context.Background()); err != nil || len(state) != 1 {
		t.Errorf("StateList() = %v, %v, want the seeded resource", state, err)
	}
}

// A plugin can hold the bound copy of the first Context when the App learns that
// terraform must not run.
func TestExecService_WithSettings_GivenARefusalBeforeOrAfter_ShouldStartNoTerraform(t *testing.T) {
	refusal := errors.New("no workspace")
	svc, _ := answeringTerraform(t)
	before := svc.WithSettings(everySetting)

	svc.RefuseTerraform(refusal)

	for when, bound := range map[string]sdk.Service{"before": before, "after": svc.WithSettings(everySetting)} {
		if _, err := bound.Version(context.Background()); !errors.Is(err, refusal) {
			t.Errorf("bound %s the refusal: error = %v, want %v", when, err, refusal)
		}
	}
	if _, err := os.Stat(filepath.Join(svc.workingDir, "calls")); err == nil {
		t.Error("terraform ran")
	}
}

// The refusal is about one directory: a member that the user picks next gets its own
// lookup of the workspace.
func TestExecService_WithDir_GivenARefusal_ShouldStillStartTerraform(t *testing.T) {
	refusal := errors.New("no workspace")
	svc, _ := answeringTerraform(t)
	bound := svc.WithSettings(everySetting)
	before := svc.WithDir(t.TempDir())

	svc.RefuseTerraform(refusal)

	for name, member := range map[string]sdk.Service{
		"made before the refusal": before, "made after it": svc.WithDir(t.TempDir()), "made from a bound copy": bound.WithDir(t.TempDir()),
	} {
		if workspace, err := member.Workspace(context.Background()); err != nil || workspace != "default" {
			t.Errorf("%s: Workspace() = %q, %v, want default", name, workspace, err)
		}
	}
	if _, err := svc.Workspace(context.Background()); !errors.Is(err, refusal) {
		t.Errorf("the refused service: error = %v, want %v", err, refusal)
	}
}
