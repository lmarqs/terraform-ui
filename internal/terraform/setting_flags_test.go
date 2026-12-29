package terraform

import (
	"context"
	"maps"
	"slices"
	"strings"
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
			if got := TakesSettings(command); got != (want != nil) {
				t.Errorf("TakesSettings() = %t, want %t", got, want != nil)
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
func TestMacroService_Apply_GivenAPlanFile_ShouldRecordItAfterEveryFlagAndExtraArg(t *testing.T) {
	svc := newRecorder()

	_ = svc.WithSettings(allSettings).Apply(context.Background(), sdk.ApplyOptions{
		PlanFile: "/tmp/x.tfplan", AutoApprove: true, ExtraArgs: []string{"-compact-warnings"},
	})

	want := []string{"terraform apply -var-file=b.tfvars -var-file=a.tfvars -var a=1 -var b=2 -var c=3 -parallelism=5 -lock=false -lock-timeout=9s -auto-approve -compact-warnings /tmp/x.tfplan"}
	if got := recorded(svc); !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestSettingFlags_GivenANegativeParallelism_ShouldLeaveItForTerraformToReject(t *testing.T) {
	got := SettingFlags("plan", sdk.TerraformSettings{Parallelism: "-1"})

	if want := []string{"-parallelism=-1"}; !slices.Equal(got, want) {
		t.Errorf("SettingFlags() = %q, want %q", got, want)
	}
}

func TestMacroService_GivenTypedFlags_ShouldRecordEachOnTheCommandThatHasIt(t *testing.T) {
	typed := sdk.TypedFlags{"-var=a=1", "-target=a.b", "-lock", "-backup=b", "-upgrade=false"}
	svc := newRecorder().WithSettings(sdk.TerraformSettings{Parallelism: "5", Typed: typed}).(*MacroService)

	_, _ = svc.Plan(context.Background(), sdk.PlanOptions{PlanFile: "p"})
	_ = svc.Apply(context.Background(), sdk.ApplyOptions{PlanFile: "p"})
	_ = svc.Apply(context.Background(), sdk.ApplyOptions{AutoApprove: true})
	_ = svc.Taint(context.Background(), "a.b")
	_ = svc.Init(context.Background(), sdk.InitOptions{})

	want := []string{
		"terraform plan -parallelism=5 -out=p -var=a=1 -target=a.b -lock",
		"terraform apply -parallelism=5 -var=a=1 -lock -backup=b p",
		"terraform apply -parallelism=5 -auto-approve -var=a=1 -target=a.b -lock -backup=b",
		"terraform taint -lock -backup=b a.b",
		"terraform init -lock -upgrade=false",
	}
	if got := recorded(svc); !slices.Equal(got, want) {
		t.Errorf("recorded %q, want %q", got, want)
	}
}

func TestMacroService_Plan_GivenAPlanFileInTheExtraArgs_ShouldRecordNoneOfItsOwn(t *testing.T) {
	for _, extra := range [][]string{{"-out=new"}, {"-out", "new"}, {"--out=new"}, {"--out", "new"}} {
		text := strings.Join(extra, " ")
		t.Run(text, func(t *testing.T) {
			svc := newRecorder()

			_, _ = svc.Plan(context.Background(), sdk.PlanOptions{PlanFile: "new", ExtraArgs: extra})

			if got, want := recorded(svc), []string{"terraform plan " + text}; !slices.Equal(got, want) {
				t.Errorf("recorded %q, want %q", got, want)
			}
		})
	}
}

func TestWithoutVariables_ShouldLeaveOutThoseOfTheSettingsAndTheTypedFlags(t *testing.T) {
	settings := allSettings
	settings.Typed = sdk.TypedFlags{"-var=a=1", "-lock", "-var-file=f"}

	got := WithoutVariables(settings)

	if !HasVariables(settings) || HasVariables(got) || !slices.Equal(got.Typed, sdk.TypedFlags{"-lock"}) {
		t.Errorf("WithoutVariables() = %+v, want no variables and the typed -lock", got)
	}
}

func TestFlags_ShouldSayWhichTakeAValue(t *testing.T) {
	flags := Flags("workspace new")

	if want := map[string]bool{"lock": false, "lock-timeout": true, "state": true}; !maps.Equal(flags, want) {
		t.Errorf("Flags() = %v, want %v", flags, want)
	}
}

func TestTakesValue_ShouldKnowTheFlagsOfEveryCommand(t *testing.T) {
	for name, want := range map[string]bool{"state-out": true, "generate-config-out": true, "lock-timeout": true, "lock": false, "nothing": false} {
		if got := TakesValue(name); got != want {
			t.Errorf("TakesValue(%q) = %t, want %t", name, got, want)
		}
	}
}
