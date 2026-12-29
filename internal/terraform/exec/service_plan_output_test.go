package exec

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Terraform ends with 2 when TF_CLI_ARGS_plan holds -detailed-exitcode.
func TestExecService_Plan_GivenTheExitCodeOfAPlanWithChanges_ShouldStreamOnlyThePlanAndReadIt(t *testing.T) {
	for _, code := range []string{"0", "2"} {
		t.Run(code, func(t *testing.T) {
			svc, dir := newConsoleService(t, `echo "$1" >> "$(dirname "$0")/calls"
case $1 in
show) echo '{"format_version":"1.2"}' ;;
plan) echo "plan output"; exit `+code+` ;;
esac`)
			var out strings.Builder
			opts := sdk.PlanOptions{Replace: []string{"aws_instance.web"}, Refresh: sdk.RefreshOnly, Writer: &out}

			if _, err := svc.Plan(context.Background(), opts); err != nil {
				t.Fatal(err)
			}

			if got, want := out.String(), "plan output\n"; got != want {
				t.Errorf("the writer got %q, want %q", got, want)
			}
			calls := strings.Fields(string(readFile(t, filepath.Join(dir, "calls"))))
			if want := []string{"plan", "show"}; !slices.Equal(calls, want) {
				t.Errorf("terraform was called with %q, want %q", calls, want)
			}
		})
	}
}
