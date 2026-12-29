package plan

import (
	"context"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const loadedFile = "/work/plan.json"

// newLoadedPlan opens Plan on summary, which -plan loaded.
func newLoadedPlan(t *testing.T, summary *sdk.PlanSummary) (*Plugin, *sdktest.PluginDepsHarness) {
	t.Helper()
	summary.Preseeded, summary.AppliedFile = true, loadedFile
	svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return summary, nil }}
	p, h := newTestPluginWithHarness(svc)
	t.Cleanup(p.Shutdown)
	drainAssessmentPlan(t, p, p.Activate(Input{}), nil)
	return p, h
}

func TestApplyRequest_GivenALoadedPlan_ShouldApplyTheFileOfTheUser(t *testing.T) {
	for name, summary := range map[string]*sdk.PlanSummary{
		"with changes":           jsonSummary(),
		"without changes":        {},
		"failed":                 erroredSummary(jsonAddress),
		"failed without changes": erroredSummary(),
	} {
		for _, keys := range []string{"a", "A", "!a", "!A"} {
			t.Run(name+" "+keys, func(t *testing.T) {
				p, h := newLoadedPlan(t, summary)
				h.Ctx.Pins = sdk.Pins{jsonAddress}

				cmd := pressKeys(p, keys)

				assertAppliesSavedPlan(t, p, cmd, keys[len(keys)-1] == 'A')
				if got := p.planFile.Path(); got != loadedFile {
					t.Errorf("keys %q apply %q, want %q", keys, got, loadedFile)
				}
			})
		}
	}
}

func TestApplyRequest_GivenASwitchAwayFromALoadedPlan_ShouldApplyTheFileOfTheNewPlan(t *testing.T) {
	p, h := newLoadedPlan(t, jsonSummary())
	made := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return jsonSummary(), nil }}
	prev := h.Ctx
	h.Ctx = &sdk.Context{Service: made, WorkingDir: "/tmp/other", Workspace: "default"}
	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: h.Ctx})
	drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

	cmd := pressKeys(p, "a")

	assertAppliesSavedPlan(t, p, cmd, false)
	if got := p.planFile.Path(); got != made.PlanCalls[0].PlanFile {
		t.Errorf("the request applies %q, want the file %q that terraform wrote", got, made.PlanCalls[0].PlanFile)
	}
}
