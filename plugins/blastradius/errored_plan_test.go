package blastradius

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFailed = "Plan failed: terraform hit an error, so changes may be missing."

func TestView_GivenAPlanThatFailed_ShouldSaySoInsteadOfAnOverallImpact(t *testing.T) {
	low := func(summary *sdk.PlanSummary) sdk.PolicyAssessment {
		return classifiedEvent(summary, sdk.RiskLow, "Host classification.").Assessment
	}
	unusable := func(*sdk.PlanSummary) sdk.PolicyAssessment {
		return sdk.PolicyAssessment{Status: sdk.AssessmentUnavailable, ErrorCode: sdk.ErrorSourceChanged}
	}
	for _, tc := range []struct {
		name       string
		changes    []sdk.PlanChange
		assessment func(*sdk.PlanSummary) sdk.PolicyAssessment
		height     int
		want       []string
	}{
		{"modules", eventSummary().Changes, low, 20, []string{"1 module(s) affected, 1 total change(s)", "module.db (1 changes)  [unavailable]"}},
		{"modules, 2 rows", eventSummary().Changes, low, 2, []string{"module.db"}},
		{"no changes", nil, low, 20, nil},
		{"unusable assessment", eventSummary().Changes, unusable, 20, []string{"Blast radius unavailable", "module.db"}},
		{"no changes, unusable assessment", nil, unusable, 20, []string{"Blast radius unavailable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := &sdk.PlanSummary{Changes: tc.changes, Errored: true}
			p, _, _ := newBlastHarness(t, summary, tc.assessment(summary))
			runBlastCmd(p, p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: summary}))
			runBlastCmd(p, p.Activate())

			view := ansi.Strip(p.View(100, tc.height))

			if !strings.HasPrefix(view, planFailed) {
				t.Errorf("view should start with %q:\n%s", planFailed, view)
			}
			for _, want := range tc.want {
				if !strings.Contains(view, want) {
					t.Errorf("view should contain %q:\n%s", want, view)
				}
			}
			for _, claim := range []string{"Minimal blast radius", "Blast radius is zero", "[minimal]"} {
				if strings.Contains(view, claim) {
					t.Errorf("view claims a complete result with %q:\n%s", claim, view)
				}
			}
		})
	}
}

func TestView_GivenAPlanThatFailed_ShouldListItsModulesByAddress(t *testing.T) {
	summary := &sdk.PlanSummary{Errored: true, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "module.a.aws_instance.x", Module: "module.a"}, Action: sdk.ActionCreate},
		{Resource: sdk.Resource{Address: "module.b.aws_instance.x", Module: "module.b"}, Action: sdk.ActionDelete},
		{Resource: sdk.Resource{Address: "module.b.aws_instance.y", Module: "module.b"}, Action: sdk.ActionDelete},
		{Resource: sdk.Resource{Address: "module.b.aws_instance.z", Module: "module.b"}, Action: sdk.ActionDelete},
	}}
	p, _, _ := newBlastHarness(t, summary, classifiedEvent(summary, sdk.RiskLow, "Host classification.").Assessment)
	runBlastCmd(p, p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: summary}))
	runBlastCmd(p, p.Activate())

	view := ansi.Strip(p.View(100, 20))

	if a, b := strings.Index(view, "module.a"), strings.Index(view, "module.b"); a < 0 || b < a {
		t.Fatalf("want module.a before module.b:\n%s", view)
	}
}

func TestView_GivenAPlanThatFailedAndAPartialAssessment_ShouldListItsModulesByAddress(t *testing.T) {
	low := sdk.RiskLow
	summary := &sdk.PlanSummary{Errored: true, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "module.a.aws_instance.x", Module: "module.a"}, Action: sdk.ActionCreate},
		{Resource: sdk.Resource{Address: "module.b.aws_instance.x", Module: "module.b"}, Action: sdk.ActionCreate},
	}}
	p, _, _ := newBlastHarness(t, summary, sdk.PolicyAssessment{Status: sdk.AssessmentPartial, Resources: []sdk.PolicyResourceAssessment{
		{Address: "module.a.aws_instance.x", Status: sdk.ResourceClassified, Level: &low},
		{Address: "module.b.aws_instance.x", Status: sdk.ResourceUnavailable, ErrorCode: sdk.ErrorResultInvalid},
	}})
	runBlastCmd(p, p.HandlePlanCompleted(sdk.PlanCompletedEvent{Summary: summary}))
	runBlastCmd(p, p.Activate())

	view := ansi.Strip(p.View(100, 20))

	if a, b := strings.Index(view, "module.a"), strings.Index(view, "module.b"); a < 0 || b < a {
		t.Fatalf("want module.a before module.b:\n%s", view)
	}
}

func TestView_GivenAPlanThatFailedAndATallExpandedModule_ShouldKeepTheNoticeAndTheLastChange(t *testing.T) {
	modules := numberedModules(1)
	modules[0].Group.Changes = nil
	for i := range 10 {
		modules[0].Group.Changes = append(modules[0].Group.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: fmt.Sprintf("module.number00.aws_subnet.s%02d", i), Module: "module.number00"}, Action: sdk.ActionCreate})
	}
	p := doneWith(t, modules)
	p.summary = &sdk.PlanSummary{Errored: true}
	p.Update(keyEnter)

	view := ansi.Strip(p.View(80, 12))

	if !strings.HasPrefix(view, planFailed) || !strings.Contains(view, "aws_subnet.s09") {
		t.Fatalf("view should keep the notice and the last change:\n%s", view)
	}
}
