package ui

import (
	"context"
	"errors"
	"fmt"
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
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiuntaint "github.com/lmarqs/terraform-ui/plugins/untaint"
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
	registry.RegisterFactory("untaint", tfuiuntaint.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: pins}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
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

// A confirmation that cannot name every operand sends the user to the list, so
// the list has to show them first.
func TestBatchConfirmation_GivenOperandsTheListHides_ShouldShowThemBeforeItAsks(t *testing.T) {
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

				s.press("!" + tc.key)
				if screen := s.screen(); strings.Contains(screen, "(y/n)") {
					t.Fatalf("asked while the list hides operands:\n%s", screen)
				}
				if shown := s.pinnedRows(hidden.listed); !slices.Equal(shown, hidden.listed) {
					t.Fatalf("list shows %q as pinned, want every operand %q", shown, hidden.listed)
				}

				s.press("!" + tc.key)
				if screen := s.screen(); !strings.Contains(screen, "(y/n)") || !strings.Contains(screen, "  and 7 more, marked as pinned in the list") {
					t.Fatalf("second request does not ask and point to the list:\n%s", screen)
				}
				s.press("y")
				if !slices.Equal(s.passed, hidden.listed) {
					t.Errorf("passed to terraform = %q, want the operands shown %q", s.passed, hidden.listed)
				}
			})
		}
	}
}

func TestBatchConfirmation_GivenAPromptThatNamesEveryHiddenOperand_ShouldAskAtOnce(t *testing.T) {
	listed := instances("terraform_data.web", 19)
	for _, tc := range batchCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, "terraform_data.web")
			filterList(s, "14")
			s.press("!" + tc.key)

			screen := s.screen()
			for _, address := range listed {
				if !strings.Contains(screen, "  "+address) {
					t.Errorf("prompt lacks %s:\n%s", address, screen)
				}
			}
			s.press("y")
			if !slices.Equal(s.passed, listed) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, listed)
			}
		})
	}
}

func TestBatchConfirmation_GivenHiddenOperandsTooLongToNameTogether_ShouldShowThemBeforeItAsks(t *testing.T) {
	pad := strings.Repeat("k", 400)
	listed := []string{
		fmt.Sprintf(`terraform_data.web["%sone%s"]`, pad, pad),
		fmt.Sprintf(`terraform_data.web["%stwo%s"]`, pad, pad),
	}
	for _, tc := range batchCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, append(slices.Clone(listed), "terraform_data.other"), "terraform_data.web")
			filterList(s, "other")
			s.press("!" + tc.key)
			if screen := s.screen(); strings.Contains(screen, "(y/n)") || strings.Count(screen, "[*]") != 2 {
				t.Fatalf("want both rows and no question:\n%s", screen)
			}
			s.press("!" + tc.key + "y")
			if !slices.Equal(s.passed, listed) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, listed)
			}
		})
	}
}

// No row of the list can show an unlisted operand.
func TestBatchConfirmation_GivenAnUnlistedPin_ShouldNameItAheadOfTheListedOnes(t *testing.T) {
	listed := instances("terraform_data.web", 30)
	for _, tc := range batchCases()[:3] {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, "terraform_data.web", "terraform_data.gone[0]")
			s.press("!" + tc.key)
			screen := s.screen()
			gone, first := strings.Index(screen, "  terraform_data.gone[0]"), strings.Index(screen, "  "+listed[0])
			if gone < 0 || first < gone || !strings.Contains(screen, "  and 13 more, marked as pinned in the list") {
				t.Errorf("unlisted pin is not named first, with the rest in the list:\n%s", screen)
			}
			s.press("y")
			if want := append(slices.Clone(listed), "terraform_data.gone[0]"); !slices.Equal(s.passed, want) {
				t.Errorf("passed to terraform = %q, want %q", s.passed, want)
			}
		})
	}
}

// A failed plan leaves its palette open, but no list on the screen to point to.
func TestPlanPalette_GivenAFailedRefresh_ShouldAskOnlyWhenItNamesEveryResource(t *testing.T) {
	refused := map[string]string{"t": "Nothing tainted: the list is not shown", "T": "Nothing untainted: the list is not shown"}
	for name, refresh := range map[string]func(s *stateActionsApp){
		"ctrl+r": func(s *stateActionsApp) { s.send(tea.KeyMsg{Type: tea.KeyCtrlR}) },
		"coming back to a stale plan": func(s *stateActionsApp) {
			s.send(sdk.PlanInvalidatedEvent{})
			s.send(sdk.NavigateMsg{PluginID: "plan"})
		},
	} {
		for _, count := range []int{2, 19, 20} {
			for key, refusal := range refused {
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
					screen := s.screen()
					want := append(slices.Clone(listed), "(y/n)")
					if count > 19 {
						want = []string{refusal, "refresh refused"}
					}
					for _, part := range want {
						if !strings.Contains(screen, part) {
							t.Errorf("screen lacks %q:\n%s", part, screen)
						}
					}
					s.press("y")
					if count > 19 && len(s.passed) != 0 || count <= 19 && !slices.Equal(s.passed, listed) {
						t.Errorf("passed to terraform = %q", s.passed)
					}
				})
			}
		}
	}
}

// More unlisted pins than the prompt can name have no place to be shown.
func TestBatchConfirmation_GivenMoreUnlistedPinsThanItNames_ShouldRefuseTheBatch(t *testing.T) {
	listed := instances("terraform_data.web", 3)
	long := fmt.Sprintf(`module.app["%s"].terraform_data.gone`, strings.Repeat("k-", 300))
	changed := map[string]string{"d": "removed", "t": "tainted", "T": "untainted"}
	for _, tc := range batchCases()[:3] {
		for _, gone := range [][]string{instances("terraform_data.gone", 25), instances(long, 25)} {
			t.Run(fmt.Sprintf("%s/%d cells", tc.name, len(gone[0])), func(t *testing.T) {
				s := tc.open(t, listed, append(slices.Clone(listed), gone...)...)
				s.press("!" + tc.key)

				screen := s.screen()
				if strings.Contains(screen, "(y/n)") {
					t.Fatalf("asked although it cannot name every unlisted pin:\n%s", screen)
				}
				if rows := strings.Count(s.app.renderStatusBar(nil), "\n") + 1; rows > 20 {
					t.Errorf("message takes %d rows:\n%s", rows, screen)
				}
				message := strings.Join(strings.Fields(ansi.Strip(s.app.renderStatusBar(nil))), " ")
				for _, part := range []string{"Nothing " + changed[tc.key] + ": 25 pins match nothing in the list", "gone[10]", "gone[14]", " more"} {
					if !strings.Contains(message, part) || !strings.Contains(strings.Join(strings.Fields(screen), " "), part) {
						t.Errorf("screen lacks %q:\n%s", part, screen)
					}
				}
				s.press("y")
				if len(s.passed) != 0 {
					t.Errorf("passed to terraform = %q, want nothing", s.passed)
				}
				if view := ansi.Strip(s.app.View()); !strings.Contains(view, listed[0]) || strings.Contains(view, "Nothing") {
					t.Errorf("the next key does not bring back the plain list:\n%s", view)
				}
			})
		}
	}
}

func TestBatchConfirmation_GivenAsManyUnlistedPinsAsItNames_ShouldNameThemAll(t *testing.T) {
	gone := instances("terraform_data.gone", 18)
	for _, tc := range batchCases()[:3] {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, instances("terraform_data.web", 9), append([]string{"terraform_data.web"}, gone...)...)
			s.press("!" + tc.key)
			screen := s.screen()
			for _, part := range append(slices.Clone(gone), "(y/n)", "  and 9 more, marked as pinned in the list") {
				if !strings.Contains(screen, part) {
					t.Errorf("prompt lacks %q:\n%s", part, screen)
				}
			}

			s = tc.open(t, instances("terraform_data.web", 9), append([]string{"terraform_data.web"}, instances("terraform_data.gone", 19)...)...)
			s.press("!" + tc.key)
			if screen := s.screen(); strings.Contains(screen, "(y/n)") || !strings.Contains(screen, "19 pins match nothing in the list") {
				t.Errorf("one more pin leaves no row for the line that counts the listed ones, want a refusal:\n%s", screen)
			}
		})
	}
}

// A cut name can stand for two pins, and no row tells them apart.
func TestBatchConfirmation_GivenAnUnlistedPinItWouldCut_ShouldRefuseTheBatch(t *testing.T) {
	gone := func(key string, cells int) string {
		pad := strings.Repeat("k", (cells-len(`terraform_data.gone[""]`)-len(key))/2)
		return fmt.Sprintf(`terraform_data.gone["%s%s%s"]`, pad, key, pad)
	}
	const listed = "terraform_data.web[0]"
	for _, batch := range []struct {
		name    string
		pins    []string
		refusal string
	}{
		{"two that look the same once cut", []string{gone("one", 800), gone("two", 800)}, "2 pins match nothing in the list"},
		{"one beside a listed pin", []string{listed, gone("one", 1450)}, "1 pin matches nothing in the list"},
		{"a single one that does not fit", []string{gone("one", 1600)}, "1 pin matches nothing in the list"},
		{"a single one that fits", []string{gone("one", 1400)}, ""},
	} {
		for _, tc := range batchCases()[:3] {
			t.Run(batch.name+"/"+tc.name, func(t *testing.T) {
				s := tc.open(t, []string{listed}, batch.pins...)
				s.press("!" + tc.key)
				screen := s.screen()
				if asked := strings.Contains(screen, "(y/n)"); asked != (batch.refusal == "") || !strings.Contains(screen, batch.refusal) {
					t.Errorf("asked = %v, want the refusal %q:\n%s", asked, batch.refusal, screen)
				}
				s.press("y")
				if want := batch.pins; batch.refusal == "" && !slices.Equal(s.passed, want) || batch.refusal != "" && len(s.passed) != 0 {
					t.Errorf("passed to terraform = %q", s.passed)
				}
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
