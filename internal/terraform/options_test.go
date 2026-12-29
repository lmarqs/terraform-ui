package terraform

import (
	"context"
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func newRecorder() *MacroService {
	return NewMacroService("terraform", nil, "")
}

func TestMacroService_Plan_ShouldRecordTheFlagsOfItsOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		opts sdk.PlanOptions
		want string
	}{
		"plan file":         {sdk.PlanOptions{PlanFile: "/tmp/x.tfplan"}, "terraform plan -out=/tmp/x.tfplan"},
		"targets":           {sdk.PlanOptions{Targets: []string{"a.b", "c.d"}}, "terraform plan -target=a.b -target=c.d"},
		"arguments as said": {sdk.PlanOptions{ExtraArgs: []string{"-compact-warnings", "-no-color"}}, "terraform plan -compact-warnings -no-color"},
		"all": {
			sdk.PlanOptions{PlanFile: "/tmp/x.tfplan", Targets: []string{"a.b"}, ExtraArgs: []string{"-no-color"}},
			"terraform plan -out=/tmp/x.tfplan -target=a.b -no-color",
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newRecorder()

			_, _ = svc.Plan(context.Background(), tc.opts)

			if got := recorded(svc); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("recorded %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMacroService_Apply_ShouldRecordTheFlagsOfItsOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		opts sdk.ApplyOptions
		want string
	}{
		"approved":          {sdk.ApplyOptions{AutoApprove: true}, "terraform apply -auto-approve"},
		"arguments as said": {sdk.ApplyOptions{ExtraArgs: []string{"-no-color", "-input=false"}}, "terraform apply -no-color -input=false"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newRecorder()

			_ = svc.Apply(context.Background(), tc.opts)

			if got := recorded(svc); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("recorded %q, want %q", got, tc.want)
			}
		})
	}
}
