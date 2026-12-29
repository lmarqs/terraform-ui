package plan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestActivate_GivenAJSONPlan_WhenTheContextSwitches_ShouldStillPlanInJSON(t *testing.T) {
	svc := jsonService(jsonSummary())
	p, h := newTestPluginWithHarness(svc)
	drainActivate(t, p, Input{JSON: true})

	h.Ctx = &sdk.Context{WorkingDir: "/project/next"}
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextSwitched})
	drainActivate(t, p, Input{})

	if len(svc.PlanJSONCalls) != 2 || len(svc.PlanCalls) != 0 {
		t.Errorf("PlanJSON ran %d times and Plan %d, want 2 and 0", len(svc.PlanJSONCalls), len(svc.PlanCalls))
	}
}

// Apply gets the path as typed, and only terraform writes the file.
func TestRunPlan_GivenATypedPlanFile_ShouldPlanToItEachTimeAndNeverDeleteIt(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mine.tfplan")
	svc := &sdktest.MockService{PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return jsonSummary(), os.WriteFile(opts.PlanFile, nil, 0o600)
	}}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Typed = sdk.TypedFlags{"-out=" + file}
	drainActivate(t, p, Input{})

	drainAssessmentPlan(t, p, p.Refresh(), nil)

	if len(svc.PlanCalls) != 2 || svc.PlanCalls[0].PlanFile != file || svc.PlanCalls[1].PlanFile != file {
		t.Fatalf("plans = %+v, want 2 to %s", svc.PlanCalls, file)
	}
	if req := findApplyRequest(p.requestApply()); req == nil || req.PlanFile != file {
		t.Errorf("apply request = %+v, want the plan file %s", req, file)
	}
	p.Shutdown()
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the plan file is gone: %v", err)
	}
}

func TestRefresh_GivenAFailedCommandLinePlan_ShouldPlanWithItAgain(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Typed = sdk.TypedFlags{"-target=aws_instance.web"}
	p.Activate(Input{})
	p.Update(PlanResultMsg{Err: errors.New("boom")})

	p.Refresh()().(tea.BatchMsg)[0]()

	if len(svc.PlanCalls) != 1 {
		t.Fatalf("plans run = %d, want the refresh's only", len(svc.PlanCalls))
	}
	got := svc.PlanCalls[0]
	assertTargets(t, got.Targets, []string{"aws_instance.web"})
}
