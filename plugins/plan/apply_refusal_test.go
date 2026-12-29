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

const (
	applyRefusalReason = "a JSON plan cannot be applied"
	applyRefusalShown  = "Nothing applied: " + applyRefusalReason
	refusedHidden      = "aws_iam_role.dependency"
)

// refusingService is a Service whose plan cannot be applied, as `-plan` seeds it.
type refusingService struct{ *sdktest.MockService }

func (refusingService) ApplyRefusal() string  { return applyRefusalReason }
func (refusingService) HoldsLoadedPlan() bool { return true }

// newRefusedPlan plans summary on a refusingService, with every change but
// refusedHidden pinned.
func newRefusedPlan(t *testing.T, summary *sdk.PlanSummary) (*Plugin, *sdktest.MockService, *sdktest.PluginDepsHarness) {
	t.Helper()
	svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return summary, nil }}
	p, h := newTestPluginWithHarness(refusingService{svc})
	t.Cleanup(p.Shutdown)
	drainAssessmentPlan(t, p, p.Activate(Input{}), nil)
	for _, c := range summary.Changes {
		if c.Resource.Address != refusedHidden {
			h.Ctx.Pins = append(h.Ctx.Pins, c.Resource.Address)
		}
	}
	return p, svc, h
}

func refusedSummary() *sdk.PlanSummary {
	return &sdk.PlanSummary{ToUpdate: 2, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: refusedHidden}, Action: sdk.ActionUpdate},
	}}
}

// refusedStates are the plans a user can ask to apply.
var refusedStates = []struct {
	name    string
	arrange func(t *testing.T, p *Plugin, h *sdktest.PluginDepsHarness)
}{
	{"current plan", func(*testing.T, *Plugin, *sdktest.PluginDepsHarness) {}},
	{"invalidated plan", func(_ *testing.T, _ *Plugin, h *sdktest.PluginDepsHarness) { h.InvalidatePlan() }},
	{"after refresh", func(t *testing.T, p *Plugin, _ *sdktest.PluginDepsHarness) {
		drainAssessmentPlan(t, p, p.Refresh(), nil)
	}},
	{"filter hiding a change", func(t *testing.T, p *Plugin, _ *sdktest.PluginDepsHarness) {
		for _, key := range filterKeys("instance") {
			p.stack.Update(key)
		}
		if strings.Contains(p.View(120, 40), "dependency") {
			t.Fatalf("setup: the filter does not hide %s", refusedHidden)
		}
	}},
}

func TestApplyRequest_GivenAPlanThatCannotBeApplied_ShouldSayWhyAndStartNothing(t *testing.T) {
	for _, state := range refusedStates {
		for _, key := range []string{"a", "A"} {
			t.Run(state.name+" "+key, func(t *testing.T) {
				p, svc, h := newRefusedPlan(t, refusedSummary())
				state.arrange(t, p, h)
				planned, filter := len(svc.PlanCalls), p.list.Filter()

				cmd := pressKeys(p, key)

				if p.Busy() || len(svc.PlanCalls) != planned {
					t.Fatalf("%q started a plan, want the refusal", key)
				}
				if cmd == nil {
					t.Fatalf("%q did nothing, want ActionRefusedMsg{%q}", key, applyRefusalShown)
				}
				if got, want := cmd(), (sdk.ActionRefusedMsg{Reason: applyRefusalShown}); got != want {
					t.Fatalf("%q returned %T %+v, want %+v", key, got, got, want)
				}
				if p.list.Filter() != filter {
					t.Errorf("filter = %q, want %q kept", p.list.Filter(), filter)
				}
			})
		}
	}
}

func TestListActions_GivenAPlanThatCannotBeApplied_ShouldLeaveOutApplyAndAutoApply(t *testing.T) {
	p, _, _ := newRefusedPlan(t, refusedSummary())

	var keys []string
	for _, chip := range p.listActions() {
		keys = append(keys, chip.Key)
	}

	if got, want := strings.Join(keys, " "), "e t T !"; got != want {
		t.Errorf("action keys = %q, want %q", got, want)
	}
}

func TestActionFrame_GivenAPlanThatCannotBeApplied_ShouldShowWhyInPlaceOfApply(t *testing.T) {
	for _, state := range refusedStates[:2] {
		t.Run(state.name, func(t *testing.T) {
			p, _, h := newRefusedPlan(t, refusedSummary())
			state.arrange(t, p, h)

			pressKeys(p, "!")

			for _, hint := range p.stack.Peek().Hints() {
				if hint.Key == "a" || hint.Key == "A" {
					t.Errorf("palette offers %q %s", hint.Key, hint.Description)
				}
			}
			view := ansi.Strip(p.View(100, 20))
			if !strings.Contains(view, applyRefusalReason) {
				t.Errorf("palette lacks %q:\n%s", applyRefusalReason, view)
			}
			for _, unwanted := range []string{"apply runs the whole plan", "apply plans again first"} {
				if strings.Contains(view, unwanted) {
					t.Errorf("palette says %q:\n%s", unwanted, view)
				}
			}
		})
	}
}

func TestApplyRequest_GivenAPlanWithoutChanges_ShouldRefuseOnlyWhenItCannotBeApplied(t *testing.T) {
	clean := &sdk.PlanSummary{}
	for name, tt := range map[string]struct {
		arrange func(t *testing.T) *Plugin
		want    string
	}{
		"refusing service": {func(t *testing.T) *Plugin {
			p, _, _ := newRefusedPlan(t, clean)
			return p
		}, applyRefusalShown},
		"json": {func(t *testing.T) *Plugin {
			return drainActivate(t, newTestPlugin(jsonService(clean)), Input{JSON: true})
		}, "Nothing applied: " + jsonRefusal},
		"applicable": {func(t *testing.T) *Plugin {
			p := newTestPlugin(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: clean})
			return p
		}, ""},
	} {
		for _, key := range []string{"a", "A"} {
			t.Run(name+" "+key, func(t *testing.T) {
				p := tt.arrange(t)
				if tt.want != "" {
					assertRefuses(t, p, key, tt.want)
					return
				}
				if cmd := pressKeys(p, key); cmd != nil || p.Busy() {
					t.Errorf("%q returned a command or started a plan, want nothing", key)
				}
			})
		}
	}
}

func TestApplyRequest_GivenAContextWhosePlanCanBeApplied_ShouldApplyItsPlanFile(t *testing.T) {
	for key, autoApprove := range map[string]bool{"a": false, "A": true} {
		t.Run(key, func(t *testing.T) {
			p, _, h := newRefusedPlan(t, refusedSummary())
			made := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return refusedSummary(), nil }}
			prev := h.Ctx
			h.Ctx = &sdk.Context{Service: made, WorkingDir: "/tmp/other", Workspace: "default"}
			p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: h.Ctx})
			drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

			cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})

			assertAppliesSavedPlan(t, p, cmd, autoApprove)
		})
	}
}

func TestApplyRequest_GivenALoadedPlanThatFailed_ShouldSayWhyAndStartNothing(t *testing.T) {
	services := map[string]func(*sdktest.MockService) sdk.Service{
		"service that refuses nothing": func(svc *sdktest.MockService) sdk.Service { return svc },
		"refusing service":             func(svc *sdktest.MockService) sdk.Service { return refusingService{svc} },
	}
	summaries := map[string]*sdk.PlanSummary{
		"with changes":    erroredSummary("aws_instance.a"),
		"without changes": erroredSummary(),
	}
	for serviceName, service := range services {
		for summaryName, summary := range summaries {
			t.Run(serviceName+" "+summaryName, func(t *testing.T) {
				svc := &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return summary, nil }}
				p := newTestPlugin(service(svc))
				t.Cleanup(p.Shutdown)
				drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

				for _, key := range []string{"a", "A"} {
					assertRefuses(t, p, key, "Nothing applied: "+failedPlanReason)
				}

				if p.Busy() || len(svc.PlanCalls) != 1 {
					t.Errorf("an apply request started a plan")
				}
				for _, chip := range p.listActions() {
					if chip.Key == "a" || chip.Key == "A" {
						t.Errorf("the actions bar offers %q %s", chip.Key, chip.Label)
					}
				}
			})
		}
	}
}

func TestActionFrame_GivenALoadedPlanThatFailed_ShouldShowWhyInPlaceOfApply(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	t.Cleanup(p.Shutdown)
	p.Activate(Input{})
	p.Update(PlanResultMsg{Summary: erroredSummary("aws_instance.a")})
	h.Ctx.Pins = []string{"aws_instance.a"}

	pressKeys(p, "!")

	for _, hint := range p.stack.Peek().Hints() {
		if hint.Key == "a" || hint.Key == "A" {
			t.Errorf("palette offers %q %s", hint.Key, hint.Description)
		}
	}
	if view := ansi.Strip(p.View(100, 20)); !strings.Contains(view, failedPlanReason) {
		t.Errorf("palette lacks %q:\n%s", failedPlanReason, view)
	}
}
