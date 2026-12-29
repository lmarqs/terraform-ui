package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

func openPlanListing(t *testing.T, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	return openPlanListingWithPlanError(t, func() error { return nil }, listed, pins...)
}

func openPlanListingWithPlanError(t *testing.T, planErr func() error, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	record := func(_ context.Context, address string) error {
		s.passed = append(s.passed, address)
		return nil
	}
	svc := &sdktest.MockService{
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			if err := planErr(); err != nil {
				return nil, err
			}
			summary := &sdk.PlanSummary{ToUpdate: len(listed)}
			for _, address := range listed {
				summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionUpdate})
			}
			return summary, nil
		},
		TaintFn:   record,
		UntaintFn: record,
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.RegisterFactory("untaint", tfuitaint.NewUntaint, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.pin(pins...)
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	return s
}

// pinnedRows walks the list the way a user does and returns the addresses whose
// row it shows as pinned.
func (s *stateActionsApp) pinnedRows(addresses []string) []string {
	shown := map[string]bool{}
	s.press("g")
	for range len(addresses) + 10 {
		for _, line := range strings.Split(s.screen(), "\n") {
			for _, address := range addresses {
				label := address[strings.LastIndex(address, "terraform_data."):]
				if strings.Contains(line, "[*]") && strings.Contains(line, label) {
					shown[address] = true
				}
			}
		}
		s.press("j")
	}
	return slices.DeleteFunc(slices.Clone(addresses), func(a string) bool { return !shown[a] })
}

type batchCase struct {
	name string
	key  string
	open func(t *testing.T, listed []string, pins ...string) *stateActionsApp
}

func batchCases() []batchCase {
	openState := func(t *testing.T, listed []string, pins ...string) *stateActionsApp {
		return openStateListing(t, smallScreen, listed, pins...)
	}
	return []batchCase{
		{"state delete", "d", openState},
		{"state taint", "t", openState},
		{"state untaint", "T", openState},
		{"plan taint", "t", openPlanListing},
		{"plan untaint", "T", openPlanListing},
	}
}

func filterList(s *stateActionsApp, query string) {
	s.press("/" + query)
	s.send(tea.KeyMsg{Type: tea.KeyEsc})
}

func TestBatchConfirmation_GivenOperandsTheListHides_ShouldListThemAtOnce(t *testing.T) {
	web := instances("terraform_data.web", 25)
	module := instances("module.app.terraform_data.web", 25)
	for _, hidden := range []struct {
		name   string
		listed []string
		pin    string
		hide   func(s *stateActionsApp)
	}{
		{"a filter", web, "terraform_data.web", func(s *stateActionsApp) { filterList(s, "16") }},
		{"a filter in the pinned-only view", web, "terraform_data.web", func(s *stateActionsApp) {
			s.send(tea.KeyMsg{Type: tea.KeyCtrlP})
			filterList(s, "16")
		}},
		{"a filter in the tree", module, "module.app.terraform_data.web", func(s *stateActionsApp) {
			s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
			filterList(s, "16")
		}},
		{"a collapsed module", module, "module.app.terraform_data.web", func(s *stateActionsApp) {
			s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
		}},
	} {
		for _, tc := range batchCases() {
			t.Run(hidden.name+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, append(slices.Clone(hidden.listed), "terraform_data.other"), hidden.pin)
				hidden.hide(s)

				list := s.screen()

				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, hidden.listed)
				s.press("n")
				if tc.key == "d" && s.screen() != list {
					t.Errorf("the question changed the list:\n%s\nwant:\n%s", s.screen(), list)
				}
			})
		}
	}
}

func TestBatchConfirmation_GivenAnUnlistedPin_ShouldListItAfterTheListedOnes(t *testing.T) {
	listed := instances("terraform_data.web", 30)
	want := append(slices.Clone(listed), "terraform_data.gone[0]")
	for _, tc := range batchCases()[:3] {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, "terraform_data.gone[0]", "terraform_data.web")
			s.press("!" + tc.key)
			assertAsks(t, s, tc.key, want)
			assertPasses(t, s, want)
		})
	}
}

// A failed plan leaves its palette open, but no list on the screen.
func TestPlanPalette_GivenAFailedRefresh_ShouldListEveryPin(t *testing.T) {
	for name, refresh := range map[string]func(s *stateActionsApp){
		"ctrl+r": func(s *stateActionsApp) { s.send(tea.KeyMsg{Type: tea.KeyCtrlR}) },
		"coming back to a stale plan": func(s *stateActionsApp) {
			s.send(sdk.PlanInvalidatedEvent{})
			s.send(sdk.NavigateMsg{PluginID: "plan"})
		},
	} {
		for _, count := range []int{2, 30} {
			for _, key := range []string{"t", "T"} {
				t.Run(fmt.Sprintf("%s/%d/%s", name, count, key), func(t *testing.T) {
					listed := instances("terraform_data.web", count)
					var planErr error
					s := openPlanListingWithPlanError(t, func() error { return planErr }, listed, listed...)
					planErr = errors.New("refresh refused")
					refresh(s)
					if screen := s.screen(); !strings.Contains(screen, "refresh refused") {
						t.Fatalf("no error screen:\n%s", screen)
					}

					s.press("!" + key)
					assertAsks(t, s, key, listed)
					assertPasses(t, s, listed)
				})
			}
		}
	}
}

func TestBatchConfirmation_GivenManyUnlistedPins_ShouldListEachWhole(t *testing.T) {
	listed := instances("terraform_data.web", 3)
	long := fmt.Sprintf(`module.app["%s"].terraform_data.gone`, strings.Repeat("k-", 300))
	alike := func(key string) string {
		pad := strings.Repeat("k", 400)
		return fmt.Sprintf(`terraform_data.gone["%s%s%s"]`, pad, key, pad)
	}
	for name, gone := range map[string][]string{
		"25 short":                        instances("terraform_data.gone", 25),
		"25 of 600 cells":                 instances(long, 25),
		"two that differ in their middle": {alike("one"), alike("two")},
	} {
		for _, tc := range batchCases()[:3] {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				want := slices.Concat(listed, gone)
				s := tc.open(t, listed, want...)
				s.press("!" + tc.key)
				assertAsks(t, s, tc.key, want)
				assertPasses(t, s, want)
			})
		}
	}
}

func TestBatchConfirmation_GivenOneLongUnlistedPin_ShouldNameItWholeOrRefuse(t *testing.T) {
	for cells, fits := range map[int]bool{1300: true, 1900: false, 3000: false} {
		pin := fmt.Sprintf(`terraform_data.gone["%s"]`, strings.Repeat("k", cells))
		for _, tc := range batchCases()[:3] {
			t.Run(fmt.Sprintf("%s/%d", tc.name, cells), func(t *testing.T) {
				s := tc.open(t, []string{"terraform_data.web[0]"}, pin)
				s.press("!" + tc.key)
				if !fits {
					assertRefusedAsTooSmall(t, s)
					return
				}
				if screen := squash(s.screen()); !strings.Contains(screen, pin) || !strings.Contains(screen, "(y/n)") {
					t.Errorf("want the question with the whole address:\n%s", s.screen())
				}
				assertPasses(t, s, []string{pin})
			})
		}
	}
}

// The guards for a list off the screen and for a running rm also hold for the
// batches of a pin that selects several rows.
func TestStatePalette_GivenABatchFailedMidway_ShouldWaitForTheListAgain(t *testing.T) {
	listed := instances("terraform_data.web", 7)
	s := openStateListing(t, smallScreen, listed, "terraform_data.web")
	s.refuse = listed[1]
	s.press("!d" + "y")
	if screen := s.screen(); !strings.Contains(screen, "1 of 7 removed") {
		t.Fatalf("setup: the delete did not fail midway:\n%s", screen)
	}
	s.passed, s.refuse = nil, ""

	for _, key := range []string{"d", "t", "T"} {
		s.press("!" + key + "y")
		if screen := s.screen(); !strings.Contains(screen, "1 of 7 removed") {
			t.Errorf("%s left the error screen:\n%s", key, screen)
		}
	}
	if len(s.passed) != 0 {
		t.Errorf("passed to terraform = %q without a list on the screen", s.passed)
	}

	s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
	s.press("!t" + "y")
	if !slices.Equal(s.passed, listed) {
		t.Errorf("passed after a reload = %q, want %q", s.passed, listed)
	}
}

func TestPinnedOnly_GivenAPinOnAWholeResource_ShouldEndWithThatPin(t *testing.T) {
	listed := instances("terraform_data.web", 3)
	for name, open := range map[string]func(*testing.T, []string, ...string) *stateActionsApp{
		"state": func(t *testing.T, listed []string, pins ...string) *stateActionsApp {
			return openStateListing(t, smallScreen, listed, pins...)
		},
		"plan": openPlanListing,
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, append(slices.Clone(listed), "terraform_data.other"), "terraform_data.web")
			s.send(tea.KeyMsg{Type: tea.KeyCtrlP})
			if screen := s.screen(); strings.Contains(screen, "other") || !strings.Contains(screen, listed[2]) {
				t.Fatalf("pinned-only does not show the pin's instances alone:\n%s", screen)
			}

			s.press("g ")

			if screen := s.screen(); !strings.Contains(screen, "other") || strings.Contains(screen, "[pinned]") {
				t.Errorf("pinned-only outlives its last pin:\n%s", screen)
			}
		})
	}
}
