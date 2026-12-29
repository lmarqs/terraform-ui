package terraform

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// A shell can run the recorded commands after tfui has ended and removed its folder.
func TestMacroService_GivenAPlanFile_ShouldRecordAPathThatOutlivesTfui(t *testing.T) {
	own := filepath.Join(os.TempDir(), "tfui-plan-123")
	for name, tc := range map[string]struct{ file, want string }{
		"in tfui's own folder":        {filepath.Join(own, "plan.tfplan"), own + ".tfplan"},
		"of the user":                 {"/work/my.tfplan", "/work/my.tfplan"},
		"in a folder named like ours": {"/work/tfui-plan-123/plan.tfplan", "/work/tfui-plan-123/plan.tfplan"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := NewMacroService("", nil, "")
			_, _ = svc.Plan(context.Background(), sdk.PlanOptions{PlanFile: tc.file})
			_, _, _ = svc.PlanJSON(context.Background(), sdk.PlanOptions{PlanFile: tc.file})
			_ = svc.Apply(context.Background(), sdk.ApplyOptions{PlanFile: tc.file})

			var got []string
			for _, command := range svc.Commands() {
				got = append(got, command.String())
			}
			want := []string{"terraform plan -out=" + tc.want, "terraform plan -out=" + tc.want + " -json", "terraform apply " + tc.want}
			if !slices.Equal(got, want) {
				t.Errorf("recorded %q, want %q", got, want)
			}
		})
	}
}
