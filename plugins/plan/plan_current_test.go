package plan

import (
	"errors"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const reviewNoticeText = "Nothing applied yet: review this plan, then press a or A again."

func deletionPlan(t *testing.T) (*Plugin, *sdktest.MockService, *sdktest.PluginDepsHarness) {
	t.Helper()
	p, svc, h := newAssessedPlugin(t, deletionSummary(), classifiedAt(sdk.RiskLow))
	drainAssessmentPlan(t, p, p.Activate(Input{}), nil)
	return p, svc, h
}

// No event reaches Plan here, so only the host's answer can tell it to plan again.
func TestPlugin_GivenTheHostEndedThePlan_WhenPlanGetsNoEvent_ShouldPlanAgain(t *testing.T) {
	for _, key := range []string{"a", "A", "!a", "!A"} {
		t.Run(key, func(t *testing.T) {
			p, _, h := deletionPlan(t)
			h.InvalidatePlan()

			cmd := pressKeys(p, key)

			if !p.Busy() {
				t.Errorf("Busy = false after %q, want a replan", key)
			}
			drainAndAssertNoApply(t, cmd)
		})
	}
	t.Run("activate", func(t *testing.T) {
		p, svc, h := deletionPlan(t)
		h.InvalidatePlan()

		drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

		if len(svc.PlanCalls) != 2 {
			t.Errorf("planned %d times, want 2", len(svc.PlanCalls))
		}
	})
	t.Run("actions scope", func(t *testing.T) {
		p, _, h := deletionPlan(t)
		h.InvalidatePlan()

		if view := p.buildActionFrame(false).View(100, 20); !strings.Contains(view, "apply plans again first") {
			t.Errorf("palette does not say that apply plans again:\n%s", view)
		}
	})
}

func TestReviewNotice_GivenAReplannedPlan_ShouldShowOnlyWhileTheHostCallsItCurrent(t *testing.T) {
	p, _, h := deletionPlan(t)
	h.InvalidatePlan()
	drainAssessmentPlan(t, p, p.requestApply(), nil)
	if view := p.View(100, 24); !strings.Contains(view, reviewNoticeText) {
		t.Fatalf("setup: the replanned plan lacks the review notice:\n%s", view)
	}

	h.InvalidatePlan()

	if view := p.View(100, 24); strings.Contains(view, reviewNoticeText) {
		t.Errorf("the stale plan shows the review notice:\n%s", view)
	}
}

func TestRequestApply_GivenAResultWithoutItsCompletionEvent_ShouldApplyThatPlan(t *testing.T) {
	p, _, _ := newAssessedPlugin(t, deletionSummary(), classifiedAt(sdk.RiskLow))
	p.Activate(Input{})
	_, completion := p.Update(PlanResultMsg{Summary: deletionSummary()})

	req := findApplyRequest(pressKeys(p, "a"))

	if req == nil || req.PlanFile != p.planFile.Path() {
		t.Fatalf("request = %+v, want an apply of %s", req, p.planFile.Path())
	}
	var completed []sdk.PlanCompletedEvent
	drainAssessmentPlan(t, p, completion, &completed)
	if len(completed) != 1 || req.Request != completed[0].Request {
		t.Errorf("request names run %d, want the run of the completions %+v", req.Request, completed)
	}
}

// Without a summary the user saw no plan, so nothing may hand its file to Apply.
func TestRequestApply_GivenAReplanWithoutASummary_ShouldPlanAgain(t *testing.T) {
	p, _, _ := deletionPlan(t)
	p.Refresh()
	p.Update(PlanResultMsg{})

	cmd := p.requestApply()

	if !p.Busy() {
		t.Error("Busy = false after the apply request, want a replan")
	}
	drainAndAssertNoApply(t, cmd)
}

func TestActivate_GivenAReplanThatGaveNoPlan_ShouldPlanAgain(t *testing.T) {
	for name, end := range map[string]func(p *Plugin){
		"failed":    func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) },
		"cancelled": (*Plugin).Cancel,
	} {
		t.Run(name, func(t *testing.T) {
			p, _, _ := deletionPlan(t)
			p.Refresh()
			end(p)

			p.Activate(Input{})

			if !p.Busy() {
				t.Error("Busy = false after Activate, want a replan")
			}
		})
	}
}

func TestActivate_GivenAPlanRunning_ShouldNotStartAnother(t *testing.T) {
	p, _, h := deletionPlan(t)
	h.InvalidatePlan()
	p.Activate(Input{})
	running := p.run

	p.Activate(Input{})

	if p.run != running {
		t.Error("Activate started another run, want the first one kept")
	}
}
