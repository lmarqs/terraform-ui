package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiuntaint "github.com/lmarqs/terraform-ui/plugins/untaint"
)

const (
	keptAddress   = "terraform_data.web"
	prunedAddress = "terraform_data.gone"
	paletteEntry  = "T  untaint"
)

// newPrunedPinApp is a session whose plan changes only keptAddress of the pins,
// so its completion prunes every other one.
func newPrunedPinApp(t *testing.T, pins ...string) *stateActionsApp {
	t.Helper()
	return newPlannedPinApp(t, []string{keptAddress}, pins...)
}

// newPlannedPinApp is a session whose plan changes exactly the changed addresses.
func newPlannedPinApp(t *testing.T, changed []string, pins ...string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	record := func(_ context.Context, address string) error {
		s.passed = append(s.passed, address)
		return nil
	}
	svc := &sdktest.MockService{
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			summary := &sdk.PlanSummary{ToUpdate: len(changed)}
			for _, address := range changed {
				summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionUpdate})
			}
			return summary, nil
		},
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: keptAddress}, {Address: prunedAddress}}, nil
		},
		StateRmFn: record,
		StateMoveFn: func(ctx context.Context, source, _ string) error {
			return record(ctx, source)
		},
		TaintFn:   record,
		UntaintFn: record,
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.RegisterFactory("untaint", tfuiuntaint.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: pins}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	return s
}

func assertPrunedPinIsNotActedOn(t *testing.T, s *stateActionsApp, key string, kept []string) {
	t.Helper()
	if view := s.screen(); strings.Contains(view, paletteEntry) {
		t.Errorf("the palette outlived its pins:\n%s", view)
	}
	if len(kept) == 0 {
		s.press("!")
		if view := s.screen(); strings.Contains(view, paletteEntry) {
			t.Errorf("a palette opened without pins:\n%s", view)
		}
		s.press(key + "y")
		if slices.Contains(s.passed, prunedAddress) {
			t.Errorf("passed to terraform = %q, want no %q", s.passed, prunedAddress)
		}
		return
	}
	s.press("!" + key + "y")
	if !slices.Equal(s.passed, kept) {
		t.Errorf("passed to terraform = %q, want %q", s.passed, kept)
	}
}

var prunedPinCases = []struct {
	name       string
	pins, kept []string
}{
	{"some pins left", []string{keptAddress, prunedAddress}, []string{keptAddress}},
	{"no pin left", []string{prunedAddress}, nil},
}

func TestPlanPalette_WhenAPlanCompletionPrunesAPin_ShouldNotActOnIt(t *testing.T) {
	for _, tc := range prunedPinCases {
		for _, key := range []string{"t", "T"} {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				run, ok := s.start(sdk.NavigateMsg{PluginID: "plan"})().(tea.BatchMsg)
				if !ok {
					t.Fatal("opening Plan did not start a batch")
				}
				completion := s.start(run[0]())
				s.press("!")
				if view := s.screen(); !strings.Contains(view, paletteEntry) {
					t.Fatalf("no palette before the completion:\n%s", view)
				}

				drainPolicyAppCommand(&s.app, completion)

				assertPrunedPinIsNotActedOn(t, s, key, tc.kept)
			})
		}
	}
}

func TestStatePalette_WhenAPlanCompletionPrunesAPin_ShouldNotActOnIt(t *testing.T) {
	open := func(s *stateActionsApp, plugin string) {
		s.press(":" + plugin)
		s.send(tea.KeyMsg{Type: tea.KeyEnter})
	}
	for _, tc := range prunedPinCases {
		for _, key := range []string{"d", "t", "T"} {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				s := newPrunedPinApp(t, tc.pins...)
				s.send(sdk.NavigateMsg{PluginID: "state"})
				s.press("!")
				if view := s.screen(); !strings.Contains(view, paletteEntry) {
					t.Fatalf("no palette before the plan:\n%s", view)
				}

				open(s, "plan")
				open(s, "state")

				assertPrunedPinIsNotActedOn(t, s, key, tc.kept)
			})
		}
	}
}
