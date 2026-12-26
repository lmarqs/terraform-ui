package plan

import (
	"fmt"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func deletionSummary() *sdk.PlanSummary {
	return &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_db_instance.main"}, Action: sdk.ActionDelete},
	}}
}

func classifiedAt(level sdk.RiskLevel) sdk.PolicyAssessment {
	return sdk.PolicyAssessment{Status: sdk.AssessmentComplete, OverallLevel: &level, Resources: []sdk.PolicyResourceAssessment{
		{Address: "aws_db_instance.main", Status: sdk.ResourceClassified, Level: &level},
	}}
}

func assertRequest(t *testing.T, req *ApplyRequestMsg, plan *sdk.PlanSummary, risk string) {
	t.Helper()
	if req == nil {
		t.Fatal("no ApplyRequestMsg")
	}
	if req.Plan != plan {
		t.Errorf("Plan = %+v, want the reviewed %+v", req.Plan, plan)
	}
	if req.Risk != risk {
		t.Errorf("Risk = %q, want %q", req.Risk, risk)
	}
}

func TestRequestApply_GivenAReviewedPlan_ShouldCarryThePlanAndItsRisk(t *testing.T) {
	tests := []struct {
		name       string
		assessment sdk.PolicyAssessment
		opts       []func(*sdktest.PluginDepsHarness)
		risk       string
	}{
		{"critical", classifiedAt(sdk.RiskCritical), nil, sdk.StyleRiskCritical.Render("Overall risk: CRITICAL")},
		{
			"unavailable", sdk.PolicyAssessment{Status: sdk.AssessmentUnavailable, ErrorCode: "compilation_failed"}, nil,
			sdk.StyleError.Render("risk unavailable: compilation_failed"),
		},
		{
			"loading", classifiedAt(sdk.RiskCritical),
			[]func(*sdktest.PluginDepsHarness){withholdAssessment(new(sdk.AssessmentID))},
			sdk.StyleFaintItalic.Render("Risk not assessed yet"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := deletionSummary()
			p, _, _ := newAssessedPlugin(t, summary, tt.assessment, tt.opts...)
			drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

			assertRequest(t, findApplyRequest(p.requestApply()), summary, tt.risk)
		})
	}
}

// A request on the new plan can leave before its assessment, so it must not carry
// the risk of the plan it replaces.
func TestRequestApply_GivenAStalePlan_ShouldCarryTheReplanAsNotAssessed(t *testing.T) {
	p, _, _ := newAssessedPlugin(t, deletionSummary(), classifiedAt(sdk.RiskLow))
	drainAssessmentPlan(t, p, p.Activate(Input{}), nil)
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	p.requestApply()
	if !p.Busy() {
		t.Fatal("setup: the stale plan was not replanned")
	}

	replanned := deletionSummary()
	p.Update(PlanResultMsg{Summary: replanned})

	assertRequest(t, findApplyRequest(p.requestApply()), replanned, sdk.StyleFaintItalic.Render("Risk not assessed yet"))
}

func TestRequestApply_GivenTargets_ShouldSayWhetherThePlanCoversOnlyThem(t *testing.T) {
	for targeted, targets := range map[bool][]string{true: {"aws_db_instance.main"}, false: nil} {
		t.Run(fmt.Sprint(targeted), func(t *testing.T) {
			p, _, _ := newAssessedPlugin(t, deletionSummary(), classifiedAt(sdk.RiskLow))
			drainAssessmentPlan(t, p, p.Activate(Input{Targets: targets}), nil)

			req := findApplyRequest(p.requestApply())

			if req == nil || req.Targeted != targeted {
				t.Errorf("request = %+v, want Targeted %t", req, targeted)
			}
		})
	}
}
