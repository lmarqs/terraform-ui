package plan

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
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
	svc := &sdktest.MockService{PlanJSONFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
		if fail {
			return nil, nil, errors.New("reading plan file: gone")
		}
		return &sdk.PlanSummary{}, []byte(first), nil
	}}
	p := drainActivate(t, newTestPlugin(svc), Input{JSON: true})
	assertStdout(t, p, first)

	fail = true
	failed := jsonMsgFrom(t, p.Refresh())
	assertStdout(t, p, "")

	p.Update(failed)
	assertStdout(t, p, "")
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() after the failed run = %d, want 1", got)
	}
}

const (
	jsonDocument = " {\"format_version\":\"1.2\"}\n"
	jsonAddress  = "aws_instance.web"
	jsonRefusal  = "plan -json only prints the plan"
)

func jsonSummary() *sdk.PlanSummary {
	return &sdk.PlanSummary{ToCreate: 1, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: jsonAddress}, Action: sdk.ActionCreate},
	}}
}

func jsonService(summary *sdk.PlanSummary) *sdktest.MockService {
	return &sdktest.MockService{PlanJSONFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
		return summary, []byte(jsonDocument), nil
	}}
}

func TestActivate_GivenJSON_ShouldShowThePlanAndPrintItsBytes(t *testing.T) {
	tests := []struct {
		name           string
		summary        *sdk.PlanSummary
		shown, missing string
		code           int
	}{
		{"with changes", jsonSummary(), jsonAddress, "No changes.", 2},
		{"clean", &sdk.PlanSummary{}, "No changes.", jsonAddress, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := jsonService(tt.summary)
			p := drainActivate(t, newTestPlugin(svc), Input{JSON: true})

			view := ansi.Strip(p.View(100, 30))
			if !strings.Contains(view, tt.shown) || strings.Contains(view, tt.missing) {
				t.Errorf("View() lacks %q or has %q:\n%s", tt.shown, tt.missing, view)
			}
			assertStdout(t, p, jsonDocument)
			if got := p.ExitCode(); got != tt.code {
				t.Errorf("ExitCode() = %d, want %d", got, tt.code)
			}
			if len(svc.PlanJSONCalls) != 1 || len(svc.PlanCalls) != 0 {
				t.Errorf("PlanJSON ran %d times and Plan %d, want 1 and 0", len(svc.PlanJSONCalls), len(svc.PlanCalls))
			}
		})
	}
}

func TestActivate_GivenJSONAndTargets_ShouldLabelOnlyAPlanMadeForThem(t *testing.T) {
	loaded := jsonSummary()
	loaded.Preseeded = true
	for name, tt := range map[string]struct {
		summary *sdk.PlanSummary
		want    bool
	}{
		"made by the run":   {jsonSummary(), true},
		"loaded with -plan": {loaded, false},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(jsonService(tt.summary))
			h.Ctx.Typed = sdk.TypedFlags{"-target=" + jsonAddress}
			drainActivate(t, p, Input{JSON: true})

			view := ansi.Strip(p.View(100, 30))
			if !strings.Contains(view, jsonAddress) || strings.Contains(view, "[targeted]") != tt.want {
				t.Errorf("View() shows [targeted] = %t, want the change and %t:\n%s", !tt.want, tt.want, view)
			}
		})
	}
}

func TestUpdate_GivenAJSONPlan_ShouldRequestNoAssessmentAndSendNoEvent(t *testing.T) {
	p, h := newTestPluginWithHarness(jsonService(jsonSummary()))

	if _, cmd := p.Update(jsonMsgFrom(t, p.Activate(Input{JSON: true}))); cmd != nil {
		t.Errorf("the result returned %T, want nothing", cmd())
	}
	if cmd := p.Reopen(); cmd != nil {
		t.Errorf("Reopen() returned %T, want nothing", cmd())
	}
	if len(h.AssessmentRequests) != 0 || !p.Ready() {
		t.Errorf("assessment requests = %d, Ready() = %t; want 0 and true", len(h.AssessmentRequests), p.Ready())
	}
}

func TestApplyRequest_GivenAJSONPlan_ShouldSayWhyAndStartNothing(t *testing.T) {
	loaded := jsonService(jsonSummary())
	made := jsonService(jsonSummary())
	for name, tt := range map[string]struct {
		svc    sdk.Service
		calls  *sdktest.MockService
		reason string
	}{
		"made by the run":   {made, made, jsonRefusal},
		"loaded with -plan": {refusingService{loaded}, loaded, applyRefusalReason},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(tt.svc)
			drainActivate(t, p, Input{JSON: true})
			h.Ctx.Pins = append(h.Ctx.Pins, jsonAddress)

			for _, key := range []string{"a", "A"} {
				assertRefuses(t, p, key, "Nothing applied: "+tt.reason)
			}
			if p.Busy() || len(tt.calls.PlanJSONCalls) != 1 || len(tt.calls.PlanCalls) != 0 {
				t.Errorf("an apply request started a plan")
			}
			for _, chip := range p.listActions() {
				if chip.Key == "a" || chip.Key == "A" {
					t.Errorf("the actions bar offers %q %s", chip.Key, chip.Label)
				}
			}

			pressKeys(p, "!")

			view := ansi.Strip(p.View(100, 20))
			if !strings.Contains(view, tt.reason) || strings.Contains(view, "auto-apply") {
				t.Errorf("the palette lacks %q or offers an apply:\n%s", tt.reason, view)
			}
		})
	}
}

func assertRefuses(t *testing.T, p *Plugin, key, want string) {
	t.Helper()
	cmd := pressKeys(p, key)
	if cmd == nil {
		t.Fatalf("%q did nothing, want %q", key, want)
	}
	if got := cmd(); got != (sdk.ActionRefusedMsg{Reason: want}) {
		t.Errorf("%q returned %T %+v, want the refusal %q", key, got, got, want)
	}
}

func TestPlugin_GivenAJSONPlan_WhenEnteredAgainWithTheDefaultInput_ShouldPlanAgainOnlyAfterAnInvalidation(t *testing.T) {
	const first, second = `{"run":1}`, `{"run":2}`
	enter := map[string]func(p *Plugin) tea.Cmd{
		"Activate": func(p *Plugin) tea.Cmd { return p.Activate(Input{}) },
		"Reopen":   (*Plugin).Reopen,
	}
	for name, enter := range enter {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			svc.PlanJSONFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
				if len(svc.PlanJSONCalls) == 1 {
					return jsonSummary(), []byte(first), nil
				}
				return jsonSummary(), []byte(second), nil
			}
			p := drainActivate(t, newTestPlugin(svc), Input{JSON: true})

			if cmd := enter(p); cmd != nil || len(svc.PlanJSONCalls) != 1 {
				t.Fatalf("without an invalidation: cmd = %t, PlanJSON calls = %d; want none and 1", cmd != nil, len(svc.PlanJSONCalls))
			}
			assertStdout(t, p, first)

			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			p.Update(jsonMsgFrom(t, enter(p)))

			assertStdout(t, p, second)
			if len(svc.PlanJSONCalls) != 2 || len(svc.PlanCalls) != 0 {
				t.Fatalf("PlanJSON ran %d times and Plan %d, want 2 and 0", len(svc.PlanJSONCalls), len(svc.PlanCalls))
			}
		})
	}
}

func TestOutputPort_GivenALoadedPlanThatFailed_ShouldExitOneAndSaySoOnStderr(t *testing.T) {
	const tree = "+ " + jsonAddress + "\n\nPlan: 1 to add, 0 to change, 0 to destroy.\n"
	const empty = "\nPlan: 0 to add, 0 to change, 0 to destroy.\n"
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
		{"classified", erroredSummary("aws_db_instance.main"), false, &high, "+ aws_db_instance.main\n\nPlan: 1 to add, 0 to change, 0 to destroy.\n", notice, 1},
		{"without changes", erroredSummary(), false, nil, empty, notice, 1},
		{"-json with changes", erroredSummary(jsonAddress), true, nil, jsonDocument, notice, 1},
		{"-json without changes", erroredSummary(), true, nil, jsonDocument, notice, 1},
		{"risk unavailable", erroredSummary(jsonAddress), false, unassessed, tree, notice + "risk unavailable: " + string(sdk.ErrorEvaluationFailed) + "\n", 1},
		{"targeted", targeted, false, nil, tree, "", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := jsonService(tt.summary)
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return tt.summary, nil }
			p := newTestPlugin(svc)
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
		})
	}
}

func TestPlanJSONMsg_Ended_ShouldNameThePluginAndTheError(t *testing.T) {
	failure := errors.New("failed")

	if id, err := (planJSONMsg{Err: failure}).Ended(); id != "plan" || !errors.Is(err, failure) {
		t.Errorf("Ended() = %q, %v; want plan and the error", id, err)
	}
}
