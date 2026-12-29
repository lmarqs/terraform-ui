package plan

import (
	"context"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

// modeService answers Plan and PlanJSON with summary and records the options of both.
func modeService(summary *sdk.PlanSummary) (*sdktest.MockService, *[]sdk.PlanOptions) {
	var calls []sdk.PlanOptions
	return &sdktest.MockService{
		PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
			calls = append(calls, opts)
			return summary, nil
		},
		PlanJSONFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			calls = append(calls, opts)
			return summary, []byte("{}"), nil
		},
	}, &calls
}

func assertMode(t *testing.T, got sdk.PlanOptions, refresh sdk.RefreshMode, replace []string) {
	t.Helper()
	if got.Refresh != refresh || !slices.Equal(got.Replace, replace) {
		t.Errorf("planned with refresh %v, replace %q; want %v, %q", got.Refresh, got.Replace, refresh, replace)
	}
}

func TestRunPlan_GivenAMode_ShouldPassItToTerraform(t *testing.T) {
	replace := []string{`module.a["x,y"].b.c`, "d.e"}
	for name, input := range map[string]Input{
		"refresh=false": {Refresh: sdk.RefreshDisabled},
		"refresh=true":  {Refresh: sdk.RefreshEnabled},
		"replace":       {Replace: replace},
	} {
		for format, json := range map[string]bool{"human": false, "json": true} {
			t.Run(name+"/"+format, func(t *testing.T) {
				svc, calls := modeService(deletionSummary())
				input.JSON = json

				drainActivate(t, newTestPlugin(svc), input)

				if len(*calls) != 1 || len(svc.PlanJSONCalls) == 1 != json {
					t.Fatalf("plans = %d, of them JSON %d", len(*calls), len(svc.PlanJSONCalls))
				}
				assertMode(t, (*calls)[0], input.Refresh, input.Replace)
			})
		}
	}
}

func TestPlan_GivenModeFlags_WhenPlannedAgain_ShouldKeepThem(t *testing.T) {
	again := map[string]func(*Plugin, *sdktest.PluginDepsHarness) tea.Cmd{
		"refresh": func(p *Plugin, _ *sdktest.PluginDepsHarness) tea.Cmd { return p.Refresh() },
		"invalidated, then entered": func(p *Plugin, h *sdktest.PluginDepsHarness) tea.Cmd {
			h.InvalidatePlan()
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			return p.Activate(Input{})
		},
		"cancelled, then entered": func(p *Plugin, _ *sdktest.PluginDepsHarness) tea.Cmd {
			p.Refresh()
			p.Cancel()
			return p.Activate(Input{})
		},
		"lock cleared, then entered": func(p *Plugin, _ *sdktest.PluginDepsHarness) tea.Cmd {
			p.HandleLockCleared(sdk.LockClearedEvent{})
			return p.Activate(Input{})
		},
	}
	for name, replan := range again {
		t.Run(name, func(t *testing.T) {
			svc, calls := modeService(deletionSummary())
			p, h := newTestPluginWithHarness(svc)
			t.Cleanup(p.Shutdown)
			drainActivate(t, p, Input{Refresh: sdk.RefreshDisabled, Replace: []string{"a.b"}})

			drainAssessmentPlan(t, p, replan(p, h), nil)

			if len(*calls) != 2 {
				t.Fatalf("plans = %d, want 2", len(*calls))
			}
			assertMode(t, (*calls)[1], sdk.RefreshDisabled, []string{"a.b"})
		})
	}
}

func TestPlan_GivenModeFlags_WhenTheContextSwitches_ShouldEndThem(t *testing.T) {
	svc, calls := modeService(deletionSummary())
	p, h := newTestPluginWithHarness(svc)
	t.Cleanup(p.Shutdown)
	drainActivate(t, p, Input{Refresh: sdk.RefreshDisabled, Replace: []string{"a.b"}})

	h.Ctx = &sdk.Context{WorkingDir: "/next"}
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextSwitched})
	drainActivate(t, p, Input{})

	assertMode(t, (*calls)[1], sdk.RefreshDefault, nil)
}
