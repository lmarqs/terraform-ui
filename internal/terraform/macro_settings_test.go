package terraform

import (
	"context"
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var allSettings = sdk.TerraformSettings{
	VarFiles:    []string{"b.tfvars", "a.tfvars"},
	Vars:        map[string]string{"c": "3", "a": "1", "b": "2"},
	Parallelism: "5",
	Lock:        sdk.LockDisabled,
	LockTimeout: "9s",
}

func recorded(svc *MacroService) []string {
	var lines []string
	for _, command := range svc.Commands() {
		lines = append(lines, command.String())
	}
	return lines
}

func TestMacroService_WithSettings_ShouldRecordThemOnThePlansAndTheApplyOfTheCopyAlone(t *testing.T) {
	const flags = " -var-file=b.tfvars -var-file=a.tfvars -var a=1 -var b=2 -var c=3 -parallelism=5 -lock=false -lock-timeout=9s"
	svc := newRecorder()
	ctx := context.Background()

	bound := svc.WithSettings(allSettings)
	_, _ = bound.Plan(ctx, sdk.PlanOptions{})
	_, _, _ = bound.PlanJSON(ctx, sdk.PlanOptions{})
	_ = bound.Apply(ctx, sdk.ApplyOptions{})
	_, _ = svc.Plan(ctx, sdk.PlanOptions{})
	_, _ = bound.WithSettings(sdk.TerraformSettings{Parallelism: "2"}).Plan(ctx, sdk.PlanOptions{})

	want := []string{
		"terraform plan" + flags,
		"terraform plan" + flags + " -json",
		"terraform apply" + flags,
		"terraform plan",
		"terraform plan -parallelism=2",
	}
	if got := recorded(svc); !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestMacroService_WithDir_GivenABoundService_ShouldLeaveTheSettingsBehind(t *testing.T) {
	svc := newRecorder()

	_, _ = svc.WithSettings(allSettings).WithDir("/next").Plan(context.Background(), sdk.PlanOptions{})

	if got, want := recorded(svc), []string{"terraform -chdir=/next plan"}; !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestMacroService_WithSettings_ShouldServeTheSeededPlanAndState(t *testing.T) {
	cache := NewServiceCache()
	if err := cache.SeedPlan("../../tests/fixtures/plan.json", nil); err != nil {
		t.Fatal(err)
	}
	cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "aws_instance.web"}}, nil)
	bound := NewMacroService("", cache, "").WithSettings(allSettings)

	if plan, err := bound.Plan(context.Background(), sdk.PlanOptions{}); err != nil || len(plan.Changes) == 0 {
		t.Errorf("Plan() = %+v, %v, want the seeded plan", plan, err)
	}
	if state, err := bound.StateList(context.Background()); err != nil || len(state) != 1 {
		t.Errorf("StateList() = %v, %v, want the seeded resource", state, err)
	}
}
