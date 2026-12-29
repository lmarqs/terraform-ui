package exec

import (
	"context"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestService_GivenAModeInTheEnvironment_ShouldStartNoCommand(t *testing.T) {
	plan := func(s sdk.Service) error { _, err := s.Plan(context.Background(), sdk.PlanOptions{}); return err }
	planJSON := func(s sdk.Service) error {
		_, _, err := s.PlanJSON(context.Background(), sdk.PlanOptions{})
		return err
	}
	apply := func(s sdk.Service) error { return s.Apply(context.Background(), sdk.ApplyOptions{}) }
	for _, tc := range []struct {
		name, variable, value string
		run                   func(sdk.Service) error
	}{
		{"plan", "TF_CLI_ARGS_plan", "-destroy", plan},
		{"plan, every command", "TF_CLI_ARGS", "-destroy", plan},
		{"plan, refresh-only", "TF_CLI_ARGS_plan", "-refresh-only", plan},
		{"plan json", "TF_CLI_ARGS_plan", "-destroy", planJSON},
		{"apply without a plan", "TF_CLI_ARGS_apply", "-destroy", apply},
		{"apply without a plan, every command", "TF_CLI_ARGS", "-refresh-only", apply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, log := newEnvLogService(t)
			t.Setenv(tc.variable, tc.value)

			err := tc.run(svc)

			if err == nil || !strings.Contains(err.Error(), tc.variable) || !strings.Contains(err.Error(), tc.value) {
				t.Errorf("error = %v, want one that names %s and %s", err, tc.variable, tc.value)
			}
			if calls := readEnvLog(t, log); calls != "" {
				t.Errorf("terraform ran:\n%s", calls)
			}
		})
	}
}

func TestService_GivenAModeForApplyInTheEnvironment_ShouldApplyASavedPlan(t *testing.T) {
	svc, log := newEnvLogService(t)
	t.Setenv("TF_CLI_ARGS_apply", "-destroy")

	if err := svc.Apply(context.Background(), sdk.ApplyOptions{PlanFile: "p"}); err != nil {
		t.Fatal(err)
	}
	if calls := readEnvLog(t, log); !strings.Contains(calls, "apply") {
		t.Errorf("calls = %q, want the apply", calls)
	}
}
