package terraform

import (
	"context"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestCheckModeVariables_GivenAModeInTheEnvironment_ShouldRefuseIt(t *testing.T) {
	for value, flag := range map[string]string{
		"-destroy":                         "-destroy",
		"--destroy":                        "-destroy",
		"-destroy=true":                    "-destroy",
		"--destroy=1":                      "-destroy",
		"-destroy=T":                       "-destroy",
		"-lock=false   -destroy":           "-destroy",
		`-var 'a=b c' "-destroy"`:          "-destroy",
		`-des\troy`:                        "-destroy",
		"-destroy -destroy=false":          "-destroy",
		"-refresh-only":                    "-refresh-only",
		"--refresh-only=TRUE":              "-refresh-only",
		"-parallelism=5\n\t-refresh-only ": "-refresh-only",
	} {
		for _, name := range []string{"TF_CLI_ARGS", "TF_CLI_ARGS_plan"} {
			t.Run(name+"="+value, func(t *testing.T) {
				t.Setenv(name, value)

				err := CheckModeVariables("plan")

				if err == nil || !strings.HasPrefix(err.Error(), name+" holds "+flag+",") || !strings.Contains(err.Error(), "`tfui plan "+flag+"`") {
					t.Errorf("error = %v, want one that names %s and tfui plan %s", err, name, flag)
				}
			})
		}
	}
}

func TestCheckModeVariables_GivenNoModeInTheEnvironment_ShouldAcceptIt(t *testing.T) {
	for _, value := range []string{
		"", "-destroy=false", "--refresh-only=0", "-refresh=false", "-target=a.b -replace=c.d",
		"-var 'x=-destroy'", "'-var=note=use -destroy here'", "destroy", "-destroyed", "-destroy=maybe", "---destroy",
		`-var "unclosed -destroy`, // terraform refuses to parse it
	} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("TF_CLI_ARGS", value)
			t.Setenv("TF_CLI_ARGS_plan", value)
			t.Setenv("TF_CLI_ARGS_apply", "-destroy")

			if err := CheckModeVariables("plan"); err != nil {
				t.Errorf("error = %v, want none", err)
			}
		})
	}
}

func TestMacroService_GivenADestroyInTheEnvironment_ShouldRecordNothingThatDestroys(t *testing.T) {
	for _, name := range []string{"TF_CLI_ARGS", "TF_CLI_ARGS_plan", "TF_CLI_ARGS_apply"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "-destroy")
			svc := NewMacroService("", nil, "")

			_, planErr := svc.Plan(context.Background(), sdk.PlanOptions{})
			_, _, jsonErr := svc.PlanJSON(context.Background(), sdk.PlanOptions{})
			applyErr := svc.Apply(context.Background(), sdk.ApplyOptions{})

			forPlan, forApply := name != "TF_CLI_ARGS_apply", name != "TF_CLI_ARGS_plan"
			if (planErr != nil) != forPlan || (jsonErr != nil) != forPlan || (applyErr != nil) != forApply {
				t.Errorf("plan: %v, plan -json: %v, apply: %v", planErr, jsonErr, applyErr)
			}
			if refusal := svc.Refusal(); refusal == nil || !strings.HasPrefix(refusal.Error(), name+" holds") {
				t.Errorf("Refusal() = %v, want the one of %s", refusal, name)
			}
			for _, command := range svc.Commands() {
				if forPlan && command.Verb == "plan" || forApply && command.Verb == "apply" {
					t.Errorf("recorded %+v", command)
				}
			}
		})
	}
}

func TestMacroService_GivenADestroyForApplyInTheEnvironment_ShouldStillApplyASavedPlan(t *testing.T) {
	t.Setenv("TF_CLI_ARGS_apply", "-destroy")
	svc := NewMacroService("", nil, "")

	// Terraform ignores the planning flags when it applies a saved plan.
	if err := svc.Apply(context.Background(), sdk.ApplyOptions{PlanFile: "p"}); err != nil || len(svc.Commands()) != 1 {
		t.Errorf("error %v, commands %v; want the apply recorded", err, svc.Commands())
	}
}
