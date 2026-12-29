package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// openStateAfterPlan reviews a plan, then opens State on the same resources.
func openStateAfterPlan(t *testing.T, svc *sdktest.MockService, pins ...string) *stateActionsApp {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s := &stateActionsApp{app: NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)}
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.pin(pins...)
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	s.send(sdk.NavigateMsg{PluginID: "state"})
	return s
}

func (s *stateActionsApp) move(keys, suffix string) {
	s.press(keys)
	s.press(suffix)
	s.send(tea.KeyMsg{Type: tea.KeyEnter})
	s.press("y")
}

// A moved resource is no longer at the address the plan was made against.
func TestStateMove_GivenAReviewedPlan_ShouldRefreshTheListAndReplan(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pins   []string
		keys   string
		source string
	}{
		{"m on a row", nil, "m", "aws_instance.web[0]"},
		{"m in the detail view", nil, "im", "aws_instance.web[0]"},
		{"palette with one resource", []string{"aws_instance.web[1]"}, "!m", "aws_instance.web[1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := []string{"aws_instance.web[0]", "aws_instance.web[1]", "aws_instance.db"}
			dest := tc.source + "2"
			var moved []string
			plans, reads := 0, 0
			s := openStateAfterPlan(t, &sdktest.MockService{
				StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
					reads++
					resources := make([]sdk.Resource, len(state))
					for i, address := range state {
						resources[i].Address = address
					}
					return resources, nil
				},
				StateMoveFn: func(_ context.Context, source, destination string) error {
					moved = append(moved, source, destination)
					state[slices.Index(state, source)] = destination
					return nil
				},
				PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					plans++
					summary := &sdk.PlanSummary{ToUpdate: len(state)}
					for _, address := range state {
						summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionUpdate})
					}
					return summary, nil
				},
			}, tc.pins...)

			s.move(tc.keys, "2")

			if want := []string{tc.source, dest}; !slices.Equal(moved, want) {
				t.Fatalf("moved = %q, want %q", moved, want)
			}
			list := ansi.Strip(s.app.ActivePlugin().View(78, 18))
			rows := strings.Fields(list)
			if s.app.ActivePlugin().ID() != "state" || reads != 2 || !slices.Contains(rows, dest) {
				t.Errorf("State read its list %d times, want 2, and shows:\n%s", reads, list)
			}
			if slices.Contains(rows, tc.source) {
				t.Errorf("State still lists %s:\n%s", tc.source, list)
			}
			if s.app.staleState {
				t.Error("the header marks the state stale after State reloaded it")
			}
			if plans != 1 {
				t.Fatalf("plans before reopening Plan = %d, want 1", plans)
			}
			s.send(sdk.NavigateMsg{PluginID: "plan"})
			if plans != 2 {
				t.Errorf("plans after reopening Plan = %d, want 2", plans)
			}
		})
	}
}

// A command that fails removed nothing, so the plan is still current.
func TestStateDelete_WhenTerraformRefusesABatch_ShouldShowItsErrorAndKeepThePlan(t *testing.T) {
	pins := []string{"aws_instance.web[0]", "aws_instance.web[1]"}
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return resources(pins...), nil },
		StateRmFn:   func(context.Context, ...string) error { return errors.New("refused by terraform") },
		PlanFn:      func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return changes(pins...), nil },
	}
	s := openStateAfterPlan(t, svc, pins...)

	s.press("!dy")

	if len(svc.StateRmCalls) != 1 || !slices.Equal(svc.StateRmCalls[0], pins) {
		t.Errorf("state rm calls = %q, want one with %q", svc.StateRmCalls, pins)
	}
	if screen := s.screen(); !strings.Contains(screen, "refused by terraform") {
		t.Errorf("the refusal is not on screen:\n%s", screen)
	}
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	if len(svc.PlanCalls) != 1 {
		t.Errorf("plans after reopening Plan = %d, want 1", len(svc.PlanCalls))
	}
}

func TestStateMove_WhenTerraformRefuses_ShouldKeepThePlan(t *testing.T) {
	plans := 0
	s := openStateAfterPlan(t, &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: "aws_instance.web"}}, nil
		},
		StateMoveFn: func(context.Context, string, string) error { return errors.New("refused by terraform") },
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			plans++
			return &sdk.PlanSummary{}, nil
		},
	})

	s.move("m", "2")

	if screen := s.screen(); !strings.Contains(screen, "refused by terraform") {
		t.Errorf("the refusal is not on screen:\n%s", screen)
	}
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	if plans != 1 {
		t.Errorf("plans after reopening Plan = %d, want 1", plans)
	}
}
