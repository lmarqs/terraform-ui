package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var allSettings = sdk.TerraformSettings{
	VarFiles:    []string{"b.tfvars", "a.tfvars"},
	Vars:        map[string]string{"c": "3", "a": "1", "b": "2"},
	Parallelism: 5,
	Lock:        sdk.LockDisabled,
	LockTimeout: "9s",
}

// settingFlags are the flags of allSettings.
var settingFlags = []string{"-var-file=b.tfvars", "-var-file=a.tfvars", "-var a=1", "-var b=2", "-var c=3", "-parallelism=5", "-lock=false", "-lock-timeout=9s"}

// loggingTerraform returns a service whose terraform logs its arguments, and a
// function that returns the one logged line that starts with verb.
func loggingTerraform(t *testing.T) (svc *ExecService, ran func(verb string) string) {
	t.Helper()
	svc, dir := newConsoleService(t, `echo "$*" >> "$(dirname "$0")/calls"
case "$1" in
version) echo '{"terraform_version":"1.14.0"}' ;;
plan) exit 2 ;;
show) echo '{"format_version":"1.2","resource_changes":[]}' ;;
esac`)
	calls := filepath.Join(dir, "calls")
	return svc, func(verb string) string {
		t.Helper()
		var found []string
		for _, line := range strings.Split(string(readFile(t, calls)), "\n") {
			if strings.HasPrefix(line, verb+" ") {
				found = append(found, line)
			}
		}
		if len(found) != 1 {
			t.Fatalf("terraform ran %q, want one %s", found, verb)
		}
		return found[0]
	}
}

func TestExecService_WithSettings_ShouldPassEachToTheCommandsThatTakeIt(t *testing.T) {
	ctx := context.Background()
	lock := settingFlags[6:]
	for name, tc := range map[string]struct {
		verb string
		run  func(sdk.Service) error
		want []string
	}{
		"plan": {"plan", func(s sdk.Service) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err }, settingFlags},
		"plan json": {"plan", func(s sdk.Service) error {
			_, _, err := s.PlanJSON(ctx, sdk.PlanOptions{})
			return err
		}, settingFlags},
		"apply":         {"apply", func(s sdk.Service) error { return s.Apply(ctx, sdk.ApplyOptions{}) }, settingFlags},
		"workspace new": {"workspace new", func(s sdk.Service) error { return s.WorkspaceNew(ctx, "dev") }, lock},
		"workspace delete": {"workspace delete", func(s sdk.Service) error {
			return s.WorkspaceDelete(ctx, "dev", sdk.WorkspaceDeleteOptions{})
		}, lock},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ran := loggingTerraform(t)

			if err := tc.run(svc.WithSettings(allSettings)); err != nil {
				t.Fatal(err)
			}

			line := ran(tc.verb)
			for _, flag := range settingFlags {
				if got, want := strings.Contains(line, " "+flag), slices.Contains(tc.want, flag); got != want {
					t.Errorf("terraform ran %q: has %s = %t, want %t", line, flag, got, want)
				}
			}
		})
	}
}

func TestExecService_WithSettings_ShouldPassTheVarFilesThenTheVariablesByName(t *testing.T) {
	ctx := context.Background()
	for verb, run := range map[string]func(sdk.Service) error{
		"plan":  func(s sdk.Service) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err },
		"apply": func(s sdk.Service) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
	} {
		svc, ran := loggingTerraform(t)
		if err := run(svc.WithSettings(allSettings)); err != nil {
			t.Fatal(err)
		}
		line, last := ran(verb), -1
		for _, flag := range settingFlags[:5] {
			at := strings.Index(line, " "+flag)
			if at <= last {
				t.Errorf("terraform ran %q, want %q in this order", line, settingFlags[:5])
				break
			}
			last = at
		}
	}
}

func TestExecService_WithDir_GivenABoundService_ShouldLeaveTheSettingsBehind(t *testing.T) {
	svc, ran := loggingTerraform(t)
	bound := svc.WithSettings(allSettings)

	if _, err := bound.WithDir(t.TempDir()).Plan(context.Background(), sdk.PlanOptions{}); err != nil {
		t.Fatal(err)
	}

	line := ran("plan")
	for _, flag := range []string{"-var", "-parallelism=5", "-lock=false", "-lock-timeout=9s"} {
		if strings.Contains(line, flag) {
			t.Errorf("terraform ran %q, want no %s", line, flag)
		}
	}
}

func TestExecService_WithSettings_ShouldServeTheSeededPlanAndState(t *testing.T) {
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(planFixturePath(t), nil); err != nil {
		t.Fatal(err)
	}
	cache.SetState([]sdk.Resource{{Address: "aws_instance.web"}}, nil)
	bound := NewExecService(t.TempDir(), "/nonexistent/terraform", cache).WithSettings(allSettings)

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
	svc, _ := loggingTerraform(t)
	before := svc.WithSettings(allSettings)

	svc.RefuseTerraform(refusal)

	for when, bound := range map[string]sdk.Service{"before": before, "after": svc.WithSettings(allSettings)} {
		if _, err := bound.Version(context.Background()); !errors.Is(err, refusal) {
			t.Errorf("bound %s the refusal: error = %v, want %v", when, err, refusal)
		}
	}
	if _, err := os.Stat(filepath.Join(svc.workingDir, "calls")); err == nil {
		t.Error("terraform ran")
	}
}
