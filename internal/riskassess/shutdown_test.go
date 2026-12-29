package riskassess

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestShutdown_GivenARunningHostPlan_ShouldRemoveItsFolder(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	started, release := make(chan string), make(chan struct{})
	h := newHarness(t, t.TempDir(), &sdktest.MockService{
		PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
			started <- opts.PlanFile
			<-release
			return &sdk.PlanSummary{}, nil
		},
	})
	_, cmd := h.coord.RequestPlan(requester, h.current)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		cmd()
	}()
	folder := filepath.Dir(<-started)

	h.coord.Shutdown()

	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("the plan's folder is still there while terraform runs: %v", err)
	}
	close(release)
	<-ended
}
