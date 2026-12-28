package ui

import (
	"context"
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
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
)

const detailLines = 30

// openShortPane opens State or Plan on the listed resources, in the full App or
// as a standalone run, with a detail view of every resource longer than a pane.
func openShortPane(t *testing.T, id string, standalone *StandaloneConfig, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			resources := make([]sdk.Resource, len(listed))
			for i, address := range listed {
				resources[i].Address = address
			}
			return resources, nil
		},
		ShowFn: func(context.Context, string) (string, error) {
			lines := make([]string, detailLines)
			for i := range lines {
				lines[i] = fmt.Sprintf("attr_%d", 10+i)
			}
			return strings.Join(lines, "\n"), nil
		},
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			diffs := make([]sdk.AttributeDiff, detailLines)
			for i := range diffs {
				diffs[i] = sdk.AttributeDiff{Key: fmt.Sprintf("attr_%d", 10+i), OldValue: "a", NewValue: fmt.Sprintf("value_%d", 10+i)}
			}
			summary := &sdk.PlanSummary{ToUpdate: len(listed)}
			for _, address := range listed {
				summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionUpdate, AttributeDiffs: diffs})
			}
			return summary, nil
		},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s := &stateActionsApp{}
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: pins}, svc, registry, nil, standalone)
	if standalone != nil {
		s.send(smallScreen)
		drainPolicyAppCommand(&s.app, s.app.Init())
		return s
	}
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: id})
	return s
}

func standaloneRun(id string) *StandaloneConfig {
	return &StandaloneConfig{PluginID: id, Activate: func(p sdk.Plugin) tea.Cmd {
		if state, ok := p.(*tfuistate.Plugin); ok {
			return state.Activate(tfuistate.Input{})
		}
		return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{})
	}}
}

var listViews = []struct {
	name   string
	module string
	show   func(s *stateActionsApp)
}{
	{"plain", "", func(*stateActionsApp) {}},
	{"pinned only", "", func(s *stateActionsApp) { s.send(tea.KeyMsg{Type: tea.KeyCtrlP}) }},
	{"filtered", "", func(s *stateActionsApp) { filterList(s, "web") }},
	{"filtered tree", "module.app.", func(s *stateActionsApp) {
		s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
		s.press("]")
		filterList(s, "web")
	}},
	{"filtered and wrapped", "", func(s *stateActionsApp) {
		filterList(s, "web")
		s.send(tea.KeyMsg{Type: tea.KeyCtrlW})
	}},
}

func TestShortPane_ShouldDrawEveryRowTheCursorReaches(t *testing.T) {
	for _, id := range []string{"state", "plan"} {
		for _, run := range []struct {
			name       string
			standalone *StandaloneConfig
			from       int
		}{
			{"app", nil, 9},
			{"standalone", standaloneRun(id), 7},
		} {
			for _, view := range listViews {
				from := run.from
				if view.name == "plain" {
					from = 7
				}
				for height := from; height <= 12; height++ {
					t.Run(fmt.Sprintf("%s/%s/%s/%d", id, run.name, view.name, height), func(t *testing.T) {
						listed := instances(view.module+"terraform_data.web", 11)
						s := openShortPane(t, id, run.standalone, listed, listed...)
						view.show(s)
						s.resize(80, height)
						// The terminal drops the top of a view too tall for it, and the
						// first row with it.
						first := listed[0]
						if view.module != "" {
							first = "▼ module.app"
						}
						s.press("g")
						screen := s.screen()
						if !strings.Contains(screen, first) {
							t.Errorf("the cursor's row %q is not drawn:\n%s", first, screen)
						}
						if run.standalone != nil && !strings.Contains(screen, "› default") {
							t.Errorf("the header is pushed off the top:\n%s", screen)
						}
						if shown := s.pinnedRows(listed); !slices.Equal(shown, listed) {
							t.Errorf("drew %d of %d rows: %q\n%s", len(shown), len(listed), shown, s.screen())
						}
					})
				}
			}
		}
	}
}

func TestShortPane_GivenALongDetailView_ShouldScrollToItsLastLine(t *testing.T) {
	listed := instances("terraform_data.web", 1)
	last := 10 + detailLines - 1
	for id, want := range map[string]string{"state": fmt.Sprintf("attr_%d", last), "plan": fmt.Sprintf("+ value_%d", last)} {
		t.Run(id, func(t *testing.T) {
			s := openShortPane(t, id, nil, listed)
			s.send(tea.KeyMsg{Type: tea.KeyEnter})
			s.resize(80, 10)
			for range 5 * detailLines {
				s.send(tea.KeyMsg{Type: tea.KeyDown})
			}
			if screen := s.screen(); !strings.Contains(screen, want) {
				t.Errorf("the last line of the detail is never drawn:\n%s", screen)
			}
		})
	}
}

func TestShortPane_GivenAStandaloneDetailView_ShouldKeepItsTopOnScreen(t *testing.T) {
	listed := instances("terraform_data.web", 1)
	for _, id := range []string{"state", "plan"} {
		t.Run(id, func(t *testing.T) {
			s := openShortPane(t, id, standaloneRun(id), listed)
			s.send(tea.KeyMsg{Type: tea.KeyEnter})
			s.resize(80, 7)
			if screen := s.screen(); !strings.Contains(screen, "› default") || !strings.Contains(screen, listed[0]+" [1/") {
				t.Errorf("the top of the detail is pushed off the screen:\n%s", screen)
			}
		})
	}
}

func TestShortPane_GivenAStandaloneViewTallerThanItsPane_ShouldKeepItsTop(t *testing.T) {
	listed := instances("terraform_data.web", 3)
	for name, tc := range map[string]struct {
		open  func(t *testing.T) *stateActionsApp
		first string
	}{
		"action palette": {func(t *testing.T) *stateActionsApp {
			s := openShortPane(t, "state", standaloneRun("state"), listed, listed...)
			s.press("!")
			return s
		}, "╭"},
		"version": {openTallVersion, "tfui v"},
	} {
		for height := 7; height <= 12; height++ {
			t.Run(fmt.Sprintf("%s/%d", name, height), func(t *testing.T) {
				s := tc.open(t)

				s.resize(80, height)

				rows := strings.Split(s.screen(), "\n")
				if len(rows) > height || !strings.Contains(rows[0], " tfui") || !strings.Contains(rows[2], tc.first) {
					t.Errorf("want the header, then %q on the third row:\n%s", tc.first, s.screen())
				}
			})
		}
	}
}

func openTallVersion(t *testing.T) *stateActionsApp {
	t.Helper()
	providers := map[string]string{}
	for i := range 20 {
		providers[fmt.Sprintf("provider%02d", i)] = "1.0.0"
	}
	svc := &sdktest.MockService{VersionFn: func(context.Context) (*sdk.VersionInfo, error) {
		return &sdk.VersionInfo{TerraformVersion: "1.14.0", Providers: providers}, nil
	}}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("version", tfuiversion.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s := &stateActionsApp{}
	s.app = NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil, &StandaloneConfig{PluginID: "version", Activate: func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiversion.Plugin).Activate(tfuiversion.Input{})
	}})
	s.send(smallScreen)
	drainPolicyAppCommand(&s.app, s.app.Init())
	return s
}

func TestShortPane_GivenNoRoomForContent_ShouldKeepTheFirstRowOnScreen(t *testing.T) {
	listed := instances("terraform_data.web", 3)
	for _, standalone := range []*StandaloneConfig{nil, standaloneRun("state")} {
		s := openShortPane(t, "state", standalone, listed, listed...)
		s.press("!")
		for height := 4; height <= 6; height++ {
			s.resize(80, height)
			if screen := s.screen(); !strings.Contains(screen, "╭") {
				t.Errorf("standalone=%t, height %d: the first row of the palette is not drawn:\n%s", standalone != nil, height, screen)
			}
		}
	}
}

func TestShortPane_GivenNoRoomForTheList_ShouldRefuseAQuestionThatPointsToIt(t *testing.T) {
	listed := instances("terraform_data.web", 11)
	for _, tc := range batchCases() {
		for _, view := range listViews[:3] {
			for height := 6; height <= 9; height++ {
				t.Run(fmt.Sprintf("%s/%s/%d", tc.name, view.name, height), func(t *testing.T) {
					s := tc.open(t, listed, listed...)
					view.show(s)
					s.resize(80, height)
					s.press("!" + tc.key)
					screen := s.screen()
					if height > 8 {
						if !strings.Contains(screen, "(y/n)") {
							t.Fatalf("want the question:\n%s", screen)
						}
						assertPasses(t, s, listed)
						return
					}
					if strings.Contains(screen, "(y/n)") || !strings.Contains(screen, "the terminal is too small for the confirmation") {
						t.Errorf("want a refusal:\n%s", screen)
					}
					assertPasses(t, s, nil)
				})
			}
		}
		t.Run(tc.name+"/a batch named in full", func(t *testing.T) {
			s := tc.open(t, listed[:2], listed[:2]...)
			s.resize(80, 8)
			s.press("!" + tc.key)
			if screen := s.screen(); !strings.Contains(screen, "(y/n)") {
				t.Fatalf("want the question:\n%s", screen)
			}
			assertPasses(t, s, listed[:2])
		})
		t.Run(tc.name+"/resized with the question open", func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			s.press("!" + tc.key)
			s.resize(80, 8)
			if screen := s.screen(); strings.Contains(screen, "(y/n)") || !strings.Contains(screen, "nothing changed") {
				t.Errorf("want the question closed:\n%s", screen)
			}
			assertPasses(t, s, nil)
		})
	}
}
