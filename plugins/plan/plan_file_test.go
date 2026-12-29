package plan

import (
	"context"
	"os"
	"path/filepath"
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
		end  func(*Plugin)
		want int
	}{
		"shutdown": {func(p *Plugin) { p.Shutdown() }, 0},
		"reset":    {func(p *Plugin) { p.reset() }, 0},
		"replan":   {func(p *Plugin) { p.Refresh() }, 1}, // the folder of the new plan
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

			tc.end(p)

			left, err := os.ReadDir(temp)
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != tc.want {
				t.Errorf("temp folder holds %v, want %d entries", left, tc.want)
			}
		})
	}
}

type recordingService struct{ sdktest.MockService }

func (*recordingService) Commands() []sdk.Command { return nil }

// The user can pipe the recorded commands to a shell, which runs them after tfui ended.
func TestPlanFile_GivenARecordingSession_ShouldBeWritableAfterShutdown(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	p := newTestPlugin(&recordingService{})
	p = drainActivate(t, p, Input{})

	p.Shutdown()

	if err := os.WriteFile(p.planFile.Path(), []byte("plan-bytes"), 0o600); err != nil {
		t.Errorf("terraform could not write the recorded plan file: %v", err)
	}
}
