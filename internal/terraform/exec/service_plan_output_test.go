package exec

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestExecService_Plan_ShouldStreamOnlyThePlanAndAskForTheVersionAtMostOnce(t *testing.T) {
	tests := map[string]struct {
		opts      sdk.PlanOptions
		vars      map[string]string
		wantCalls []string
	}{
		"plain": {wantCalls: []string{"plan", "show"}},
		"replace": {
			opts:      sdk.PlanOptions{Replace: []string{"aws_instance.web"}},
			wantCalls: []string{"version", "plan", "show"},
		},
		"refresh-only": {
			opts:      sdk.PlanOptions{Refresh: sdk.RefreshOnly},
			wantCalls: []string{"version", "plan", "show"},
		},
		"replace and refresh-only": {
			opts:      sdk.PlanOptions{Replace: []string{"aws_instance.web"}, Refresh: sdk.RefreshOnly},
			wantCalls: []string{"version", "plan", "show"},
		},
		"replace with log variables": {
			opts:      sdk.PlanOptions{Replace: []string{"aws_instance.web"}},
			vars:      map[string]string{"TF_LOG": "DEBUG", "TF_LOG_PATH": os.DevNull},
			wantCalls: []string{"version", "plan", "show"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			setOnlyLogVariables(t, tt.vars)
			svc, dir := newConsoleService(t, `echo "$1" >> "$(dirname "$0")/calls"
case $1 in
version) echo '{"terraform_version":"1.14.0"}'; echo "version warning" >&2 ;;
show) echo '{"format_version":"1.2"}' ;;
plan) echo "plan output" ;;
esac`)
			var out strings.Builder
			tt.opts.Writer = &out

			if _, err := svc.Plan(context.Background(), tt.opts); err != nil {
				t.Fatal(err)
			}

			if got, want := out.String(), "plan output\n"; got != want {
				t.Errorf("the writer got %q, want %q", got, want)
			}
			calls := strings.Fields(string(readFile(t, filepath.Join(dir, "calls"))))
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("terraform was called with %q, want %q", calls, tt.wantCalls)
			}
		})
	}
}
