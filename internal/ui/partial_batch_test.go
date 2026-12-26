package ui

import (
	"context"
	"errors"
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
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiuntaint "github.com/lmarqs/terraform-ui/plugins/untaint"
)

const lockRefusal = `Error: Error acquiring the state lock

Lock Info:
  ID:        0a1b-2c3d
  Who:       someone@host
`

// A batch stops at the first operand terraform refuses. The operands before it
// changed the state all the same, so the plan the user reviewed no longer holds.
func TestStateBatch_GivenOneSuccessThenARefusal_ShouldReportItAndReplan(t *testing.T) {
	for _, action := range []struct{ key, progress string }{
		{"T", "1 of 3 untainted"},
		{"t", "1 of 3 tainted"},
		{"d", "1 of 3 removed"},
	} {
		for _, tc := range []struct {
			name     string
			refused  string
			refusal  string
			shown    string
			progress string
			passed   []string
			plans    int
		}{
			{"second refused", "aws_instance.web[1]", "Error: refused by terraform", "Error: refused by terraform", action.progress, []string{"aws_instance.web[0]", "aws_instance.web[1]"}, 2},
			{"second refused by a lock", "aws_instance.web[1]", lockRefusal, "0a1b-2c3d", action.progress, []string{"aws_instance.web[0]", "aws_instance.web[1]"}, 2},
			{"first refused", "aws_instance.web[0]", "Error: refused by terraform", "Error: refused by terraform", "", []string{"aws_instance.web[0]"}, 1},
		} {
			t.Run(action.key+"/"+tc.name, func(t *testing.T) {
				plans := 0
				s := &stateActionsApp{}
				mutate := func(_ context.Context, address string) error {
					s.passed = append(s.passed, address)
					if address == tc.refused {
						return errors.New(tc.refusal)
					}
					return nil
				}
				resources := []sdk.Resource{{Address: "aws_instance.web[0]"}, {Address: "aws_instance.web[1]"}, {Address: "aws_instance.web[2]"}}
				svc := &sdktest.MockService{
					StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return resources, nil },
					PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
						plans++
						summary := &sdk.PlanSummary{ToUpdate: len(resources)}
						for _, r := range resources {
							summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: r, Action: sdk.ActionUpdate})
						}
						return summary, nil
					},
					StateRmFn: mutate, TaintFn: mutate, UntaintFn: mutate,
				}
				registry := plugin.NewRegistry()
				registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
				registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
				registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
				registry.RegisterFactory("untaint", tfuiuntaint.New, plugin.PluginMeta{})
				registry.Build(svc, nil)
				s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: []string{"aws_instance.web"}}, svc, registry, nil)
				drainPolicyAppCommand(&s.app, s.app.Init())
				s.send(smallScreen)
				s.send(sdk.NavigateMsg{PluginID: "plan"})
				s.send(sdk.NavigateMsg{PluginID: "state"})

				s.press("!" + action.key + "y")

				if !slices.Equal(s.passed, tc.passed) {
					t.Fatalf("passed to terraform = %q, want %q", s.passed, tc.passed)
				}
				result := ansi.Strip(s.app.ActivePlugin().View(78, 18))
				if !strings.Contains(result, tc.shown) {
					t.Errorf("result lacks terraform's error %q:\n%s", tc.shown, result)
				}
				if tc.progress == "" && strings.Contains(result, " of 3 ") || !strings.Contains(result, tc.progress) {
					t.Errorf("result does not say %q:\n%s", tc.progress, result)
				}
				if plans != 1 {
					t.Fatalf("plans before reopening Plan = %d, want 1", plans)
				}
				s.send(sdk.NavigateMsg{PluginID: "plan"})
				if plans != tc.plans {
					t.Errorf("plans after reopening Plan = %d, want %d", plans, tc.plans)
				}
			})
		}
	}
}
