package terraform

import (
	"context"
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestSettingFlags_ShouldHoldTheSettingsTheCommandHasAFlagFor(t *testing.T) {
	variables := []string{"-var-file=b.tfvars", "-var-file=a.tfvars", "-var", "a=1", "-var", "b=2", "-var", "c=3"}
	lock := []string{"-lock=false", "-lock-timeout=9s"}
	for command, want := range map[string][]string{
		"plan":    slices.Concat(variables, []string{"-parallelism=5"}, lock),
		"import":  slices.Concat(variables, lock),
		"console": variables,
		"taint":   lock,
		"output":  nil,
	} {
		t.Run(command, func(t *testing.T) {
			if got := SettingFlags(command, allSettings); !slices.Equal(got, want) {
				t.Errorf("SettingFlags() = %q, want %q", got, want)
			}
			if got := SettingFlags(command, sdk.TerraformSettings{}); got != nil {
				t.Errorf("SettingFlags() of no settings = %q, want nil", got)
			}
		})
	}
}

func TestSettingFlags_GivenALockThatIsEnabled_ShouldSaySo(t *testing.T) {
	got := SettingFlags("taint", sdk.TerraformSettings{Lock: sdk.LockEnabled})

	if want := []string{"-lock=true"}; !slices.Equal(got, want) {
		t.Errorf("SettingFlags() = %q, want %q", got, want)
	}
}

// terraform reads what follows the plan file as more positional arguments.
func TestMacroService_Apply_GivenAPlanFile_ShouldRecordItAfterEveryFlag(t *testing.T) {
	svc := newRecorder()

	_ = svc.WithSettings(allSettings).Apply(context.Background(), sdk.ApplyOptions{
		PlanFile: "/tmp/x.tfplan", AutoApprove: true, ExtraArgs: []string{"-compact-warnings"},
	})

	want := []string{"terraform apply -var-file=b.tfvars -var-file=a.tfvars -var a=1 -var b=2 -var c=3 -parallelism=5 -lock=false -lock-timeout=9s -auto-approve -compact-warnings /tmp/x.tfplan"}
	if got := recorded(svc); !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestMacroService_WorkspaceDelete_GivenForce_ShouldRecordIt(t *testing.T) {
	svc := newRecorder()

	_ = svc.WorkspaceDelete(context.Background(), "old", sdk.WorkspaceDeleteOptions{Force: true})

	if got, want := recorded(svc), []string{"terraform workspace delete -force old"}; !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestSettingFlags_GivenANegativeParallelism_ShouldLeaveItForTerraformToReject(t *testing.T) {
	got := SettingFlags("plan", sdk.TerraformSettings{Parallelism: -1})

	if want := []string{"-parallelism=-1"}; !slices.Equal(got, want) {
		t.Errorf("SettingFlags() = %q, want %q", got, want)
	}
}
