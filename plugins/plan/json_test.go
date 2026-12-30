package plan

import (
	"context"
	"errors"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func assertStdout(t *testing.T, p *Plugin, want string) {
	t.Helper()
	got, err := p.Stdout()
	if err != nil || string(got) != want {
		t.Errorf("Stdout() = %q, %v; want %q", got, err, want)
	}
}

func TestStdout_GivenAPrintedJSONPlan_WhenRefreshRunsAndFails_ShouldBeEmpty(t *testing.T) {
	const first = `{"format_version":"1.2","resource_changes":[]}`
	var fail bool
	svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		if fail {
			return nil, errors.New("reading plan file: gone")
		}
		return &sdk.PlanSummary{JSON: []byte(first)}, nil
	}}
	p := drainActivate(t, newTestPlugin(svc), Input{JSON: true})
	assertStdout(t, p, first)

	fail = true
	replan := p.Refresh()
	assertStdout(t, p, "")

	drainAssessmentPlan(t, p, replan, nil)
	assertStdout(t, p, "")
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() after the failed run = %d, want 1", got)
	}
}

const (
	jsonDocument = " {\"format_version\":\"1.2\"}\n"
	jsonAddress  = "aws_instance.web"
)

func jsonSummary() *sdk.PlanSummary {
	return &sdk.PlanSummary{JSON: []byte(jsonDocument), ToCreate: 1, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: jsonAddress}, Action: sdk.ActionCreate},
	}}
}

func jsonService(summary *sdk.PlanSummary) *sdktest.MockService {
	return &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return summary, nil
	}}
}

func TestActivate_GivenJSON_ShouldChangeOnlyWhatStdoutGets(t *testing.T) {
	clean := &sdk.PlanSummary{JSON: []byte(jsonDocument)}
	for name, summary := range map[string]*sdk.PlanSummary{"with changes": jsonSummary(), "clean": clean, "failed": erroredSummary(jsonAddress)} {
		t.Run(name, func(t *testing.T) {
			summary.JSON = []byte(jsonDocument)
			run := func(input Input) *Plugin {
				p, h := newTestPluginWithHarness(jsonService(summary))
				h.AssessmentEvent = sdk.RiskAssessedEvent{Assessment: classifiedAt(sdk.RiskHigh)}
				drainAssessmentPlan(t, p, p.Activate(input), nil)
				if len(h.AssessmentRequests) != 1 || !p.Ready() {
					t.Fatalf("assessments = %d, Ready() = %t; want 1 and true", len(h.AssessmentRequests), p.Ready())
				}
				return p
			}

			text, json := run(Input{}), run(Input{JSON: true})

			assertStdout(t, json, jsonDocument)
			if got, want := json.View(100, 30), text.View(100, 30); got != want {
				t.Errorf("View() =\n%s\nwant that of the plan without -json:\n%s", got, want)
			}
			if string(json.Stderr()) != string(text.Stderr()) || json.ExitCode() != text.ExitCode() {
				t.Errorf("Stderr() = %q and exit %d, want %q and %d", json.Stderr(), json.ExitCode(), text.Stderr(), text.ExitCode())
			}
		})
	}
}

func TestApplyRequest_GivenAJSONPlan_ShouldApplyIt(t *testing.T) {
	for key, autoApprove := range map[string]bool{"a": false, "A": true} {
		p := drainActivate(t, newTestPlugin(jsonService(jsonSummary())), Input{JSON: true})

		assertAppliesSavedPlan(t, p, pressKeys(p, key), autoApprove)
	}
}

func TestOutputPort_GivenALoadedPlanThatFailed_ShouldExitOneAndSaySoOnStderr(t *testing.T) {
	const tree = "+ " + jsonAddress + "\n\nPlan: 1 to add, 0 to change, 0 to destroy.\n"
	const notice = failedPlanNotice + "\n"
	targeted := erroredSummary(jsonAddress)
	targeted.Errored = false
	high := classifiedAt(sdk.RiskHigh)
	unassessed := &sdk.PolicyAssessment{Status: sdk.AssessmentUnavailable, ErrorCode: sdk.ErrorEvaluationFailed}
	for _, tt := range []struct {
		name       string
		summary    *sdk.PlanSummary
		json       bool
		assessment *sdk.PolicyAssessment
		stdout     string
		stderr     string
		code       int
	}{
		{"with changes", erroredSummary(jsonAddress), false, nil, tree, notice, 1},
		{"classified", erroredSummary("aws_db_instance.main"), false, &high, "+ aws_db_instance.main\n\nPlan: 1 to add, 0 to change, 0 to destroy.\nRisk: high\n", notice, 1},
		{"without changes", erroredSummary(), false, nil, "", notice, 1},
		{"-json with changes", erroredSummary(jsonAddress), true, nil, jsonDocument, notice, 1},
		{"-json without changes", erroredSummary(), true, nil, jsonDocument, notice, 1},
		{"risk unavailable", erroredSummary(jsonAddress), false, unassessed, tree, notice + "risk unavailable: " + string(sdk.ErrorEvaluationFailed) + "\n", 1},
		{"targeted", targeted, false, nil, tree, "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.summary.JSON = []byte(jsonDocument)
			p := newTestPlugin(jsonService(tt.summary))
			t.Cleanup(p.Shutdown)
			drainActivate(t, p, Input{JSON: tt.json})
			p.setAssessment(tt.assessment)

			assertStdout(t, p, tt.stdout)
			if got := string(p.Stderr()); got != tt.stderr {
				t.Errorf("Stderr() = %q, want %q", got, tt.stderr)
			}
			if got := p.ExitCode(); got != tt.code {
				t.Errorf("ExitCode() = %d, want %d", got, tt.code)
			}
			if p.input.DetailedExitCode = true; tt.code == 1 && p.ExitCode() != 1 {
				t.Errorf("ExitCode() with -detailed-exitcode = %d, want 1", p.ExitCode())
			}
		})
	}
}
