package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// A removed resource is no longer in the state the plan was made against.
func TestStateDelete_GivenAReviewedPlan_ShouldRefreshTheListAndReplan(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pins    []string
		keys    string
		removed []string
	}{
		{"d on a row", nil, "dy", []string{"aws_instance.web[0]"}},
		{"d in the detail view", nil, "idy", []string{"aws_instance.web[0]"}},
		{"palette with one resource", []string{"aws_instance.web[1]"}, "!dy", []string{"aws_instance.web[1]"}},
		{"palette with several", []string{"aws_instance.web[0]", "aws_instance.web[1]"}, "!dy", []string{"aws_instance.web[0]", "aws_instance.web[1]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := []string{"aws_instance.web[0]", "aws_instance.web[1]", "aws_instance.db"}
			var removed []string
			plans, reads := 0, 0
			svc := &sdktest.MockService{
				StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
					reads++
					resources := make([]sdk.Resource, len(state))
					for i, address := range state {
						resources[i].Address = address
					}
					return resources, nil
				},
				StateRmFn: func(_ context.Context, addresses ...string) error {
					removed = append(removed, addresses...)
					state = slices.DeleteFunc(state, func(a string) bool { return slices.Contains(addresses, a) })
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
			}
			registry := plugin.NewRegistry()
			registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
			registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
			registry.Build(svc, nil)
			s := &stateActionsApp{app: NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)}
			drainPolicyAppCommand(&s.app, s.app.Init())
			s.pin(tc.pins...)
			s.send(smallScreen)
			s.send(sdk.NavigateMsg{PluginID: "plan"})
			s.send(sdk.NavigateMsg{PluginID: "state"})

			s.press(tc.keys)

			if !slices.Equal(removed, tc.removed) {
				t.Fatalf("removed = %q, want %q", removed, tc.removed)
			}
			list := ansi.Strip(s.app.ActivePlugin().View(78, 18))
			if s.app.ActivePlugin().ID() != "state" || reads != 2 || !strings.Contains(list, "aws_instance.db") {
				t.Errorf("State read its list %d times, want 2, and shows:\n%s", reads, list)
			}
			for _, address := range tc.removed {
				if strings.Contains(list, address) {
					t.Errorf("State still lists %s:\n%s", address, list)
				}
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
