package exec

import (
	"context"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestTerraformService_WhenNewTerraformFails_ShouldWrapErrorWithOperationContext(t *testing.T) {
	svc := NewExecService(t.TempDir(), "", nil)
	ctx := context.Background()

	tests := []struct {
		name    string
		call    func() error
		wantMsg string
	}{
		{
			"ShouldWrapPlanError",
			func() error { _, err := svc.Plan(ctx, sdk.PlanOptions{}); return err },
			"planning",
		},
		{
			"ShouldWrapApplyError",
			func() error { return svc.Apply(ctx, sdk.ApplyOptions{PlanFile: "/dev/null/missing.tfplan"}) },
			"applying",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantMsg)
			}
			if !strings.Contains(err.Error(), "creating terraform instance") {
				t.Errorf("error %q does not preserve underlying cause", err.Error())
			}
		})
	}
}
