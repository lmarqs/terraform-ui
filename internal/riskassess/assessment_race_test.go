package riskassess

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/riskpolicy"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestRequestAssessment_GivenThePolicyIsEditedWhileItRuns_ShouldPublishTheResultOfThePolicyItRead(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, root, "tfui.hcl", `defaults { risk_policy = "policy.rego" }`)
	writePolicyFile(t, root, "policy.rego", "package tfui.risk.v1\nimport rego.v1\ndefault classification := {\"level\":\"high\",\"reasons\":[{\"code\":\"kept\",\"message\":\"kept\",\"paths\":[]}]}\n")
	h := newHarness(t, root, &sdktest.MockService{})

	ev := requestRisk(t, h, h.requestWith(reviewedRiskSummary(), func(ctx context.Context, policy riskpolicy.Policy, evidence sdk.PolicyEvidence) sdk.PolicyAssessment {
		writePolicyFile(t, root, "policy.rego", "package changed\n")
		return policy.Assess(ctx, evidence)
	}))

	if got := ev.Assessment; !got.Usable() || *got.OverallLevel != sdk.RiskHigh {
		t.Fatalf("assessment = %+v, want the high risk of the policy that was read", got)
	}
}

func TestRequestAssessment_GivenNoTempPlanDirectory_ShouldPublishErrorWithoutRunningPlan(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	svc := failingPlanService(t)
	h := newHarness(t, t.TempDir(), svc)

	ev := requestRisk(t, h, h.request(nil))
	if ev.Err == nil || ev.Assessment.Status != "" || len(svc.PlanCalls) != 0 {
		t.Fatalf("event = %+v with %d plan calls, want temp directory error and no plan", ev, len(svc.PlanCalls))
	}
}
