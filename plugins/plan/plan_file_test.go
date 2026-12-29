package plan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestPlanFile_WhileTerraformRuns_ShouldBeInAFolderOnlyTheUserCanRead(t *testing.T) {
	for _, input := range []Input{{}, {JSON: true}} {
		temp := t.TempDir()
		t.Setenv("TMPDIR", temp)
		var mode os.FileMode
		write := func(opts sdk.PlanOptions) error {
			info, err := os.Stat(filepath.Dir(opts.PlanFile))
			if err != nil {
				return err
			}
			mode = info.Mode().Perm()
			return os.WriteFile(opts.PlanFile, []byte("plan-bytes"), 0o644)
		}
		p := newTestPlugin(&sdktest.MockService{
			PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
				return &sdk.PlanSummary{}, write(opts)
			},
			PlanJSONFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
				return &sdk.PlanSummary{}, []byte("{}"), write(opts)
			},
		})

		p = drainActivate(t, p, input)

		if p.status != sdk.StatusDone || mode != 0o700 {
			t.Errorf("%+v: status = %v, folder mode = %o; want done and 700", input, p.status, mode)
		}
	}
}

func TestPlanFile_WhenItsPlanEnds_ShouldBeRemovedWithItsFolder(t *testing.T) {
	for name, tc := range map[string]struct {
		end         func(*Plugin)
		wantAnother bool
	}{
		"shutdown": {end: (*Plugin).Shutdown},
		"reset":    {end: (*Plugin).reset},
		"replan":   {end: func(p *Plugin) { p.Refresh() }, wantAnother: true},
	} {
		t.Run(name, func(t *testing.T) {
			temp := t.TempDir()
			t.Setenv("TMPDIR", temp)
			p := newTestPlugin(&sdktest.MockService{
				PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
					return &sdk.PlanSummary{}, os.WriteFile(opts.PlanFile, []byte("plan-bytes"), 0o644)
				},
			})
			p = drainActivate(t, p, Input{})
			first := filepath.Dir(p.planFile.Path())
			if _, err := os.Stat(p.planFile.Path()); err != nil {
				t.Fatal(err)
			}

			tc.end(p)

			if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the plan's folder %s is still there: %v", first, err)
			}
			left, err := filepath.Glob(filepath.Join(temp, "*"))
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if tc.wantAnother {
				want = []string{filepath.Dir(p.planFile.Path())}
			}
			if !slices.Equal(left, want) {
				t.Errorf("temp folder holds %v, want %v", left, want)
			}
		})
	}
}

func TestPlanFile_WhenItsFolderCannotBeMade_ShouldFailThePlanWithoutRunningTerraform(t *testing.T) {
	for _, input := range []Input{{}, {JSON: true}} {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		svc := &sdktest.MockService{}
		p := newTestPlugin(svc)

		p = drainActivate(t, p, input)

		if p.status != sdk.StatusError || !strings.Contains(p.errMsg, "missing") {
			t.Errorf("%+v: status = %v, error = %q; want an error that names the folder", input, p.status, p.errMsg)
		}
		if len(svc.PlanCalls)+len(svc.PlanJSONCalls) != 0 {
			t.Errorf("%+v: terraform ran without a plan file", input)
		}
	}
}
