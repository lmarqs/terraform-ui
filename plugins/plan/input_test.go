package plan

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

var commandLine = Input{Targets: []string{"aws_instance.web"}}

func TestActivate_GivenAPinAddedAfterTheCommandLine_WhenReentered_ShouldPlanThePinThenItsTargets(t *testing.T) {
	const pin = "aws_s3_bucket.data"
	svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return jsonSummary(), nil
	}}
	p, h := newTestPluginWithHarness(svc)
	drainActivate(t, p, commandLine)

	h.Ctx = &sdk.Context{Pins: sdk.Pins{pin}}
	h.InvalidatePlan()
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	drainActivate(t, p, Input{})

	got := svc.PlanCalls[1]
	assertTargets(t, got.Targets, []string{pin, "aws_instance.web"})
}

func TestActivate_GivenAContextSwitch_WhenReentered_ShouldPlanWithoutTheCommandLine(t *testing.T) {
	switches := map[string]*sdk.Context{
		"chdir":     {WorkingDir: "/project/next"},
		"workspace": {WorkingDir: "/project", Workspace: "staging"},
	}
	for name, next := range switches {
		for _, json := range []bool{false, true} {
			format := "human"
			if json {
				format = "json"
			}
			t.Run(name+"/"+format, func(t *testing.T) {
				var calls []sdk.PlanOptions
				svc := &sdktest.MockService{
					PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
						return jsonSummary(), nil
					},
					PlanJSONFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
						calls = append(calls, opts)
						return jsonSummary(), []byte("{}"), nil
					},
				}
				p, h := newTestPluginWithHarness(svc)
				h.Ctx = &sdk.Context{WorkingDir: "/project"}
				input := commandLine
				input.JSON = json
				drainActivate(t, p, input)

				h.Ctx = next
				p.HandleContextChanged(sdk.ContextChangedEvent{Next: next, Reason: sdk.ContextSwitched})
				drainActivate(t, p, Input{})

				if !json {
					calls = svc.PlanCalls
				}
				if len(calls) != 2 {
					t.Fatalf("plans in this format = %d, want 2", len(calls))
				}
				got := calls[1]
				if got.Targets != nil {
					t.Errorf("targets %v, want none", got.Targets)
				}
				if view := ansi.Strip(p.View(100, 30)); strings.Contains(view, "[targeted]") {
					t.Errorf("the screen says the plan is targeted:\n%s", view)
				}
			})
		}
	}
}

func TestRefresh_GivenACancelledCommandLinePlan_ShouldPlanWithItAgain(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.Activate(commandLine)
	p.Cancel()

	p.Refresh()().(tea.BatchMsg)[0]()

	if len(svc.PlanCalls) != 1 {
		t.Fatalf("plans run = %d, want the refresh's only", len(svc.PlanCalls))
	}
	got := svc.PlanCalls[0]
	assertTargets(t, got.Targets, commandLine.Targets)
}
