package plan

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

var (
	destroyMode     = Mode{Destroy: true}
	refreshOnlyMode = Mode{Refresh: sdk.RefreshOnly}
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

func modeView(p *Plugin) string { return ansi.Strip(p.View(120, 30)) }

func assertMode(t *testing.T, got sdk.PlanOptions, want Mode, replace []string) {
	t.Helper()
	if got.Destroy != want.Destroy || got.Refresh != want.Refresh || !slices.Equal(got.Replace, replace) {
		t.Errorf("planned with destroy %t, refresh %v, replace %q; want %+v, %q", got.Destroy, got.Refresh, got.Replace, want, replace)
	}
}

func TestModeLabel_GivenAMode_ShouldNameOnlyWhatChangesThePlansMeaning(t *testing.T) {
	for want, modes := range map[string][]Mode{
		"":                     {{}, {Refresh: sdk.RefreshEnabled}, {Refresh: sdk.RefreshDisabled}},
		"destroy":              {destroyMode, {Destroy: true, Refresh: sdk.RefreshDisabled}},
		"refresh-only":         {refreshOnlyMode},
		"destroy refresh-only": {{Destroy: true, Refresh: sdk.RefreshOnly}},
	} {
		for _, mode := range modes {
			if got := mode.Label(); got != want {
				t.Errorf("%+v.Label() = %q, want %q", mode, got, want)
			}
		}
	}
}

func TestRunPlan_GivenAMode_ShouldPassItToTerraform(t *testing.T) {
	replace := []string{`module.a["x,y"].b.c`, "d.e"}
	for name, input := range map[string]Input{
		"destroy":       {Mode: destroyMode},
		"refresh-only":  {Mode: refreshOnlyMode},
		"refresh=false": {Mode: Mode{Refresh: sdk.RefreshDisabled}},
		"refresh=true":  {Mode: Mode{Refresh: sdk.RefreshEnabled}},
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
				assertMode(t, (*calls)[0], input.Mode, input.Replace)
			})
		}
	}
}

func TestPlanView_GivenADestroyPlan_ShouldLabelIt(t *testing.T) {
	const counts = "Plan: 1 to destroy"
	for _, tc := range []struct {
		name string
		mode Mode
		pins sdk.Pins
		want string
	}{
		{"destroy", destroyMode, nil, counts + " [destroy]"},
		{"destroy, pinned", destroyMode, sdk.Pins{"aws_db_instance.main"}, counts + " [targeted] [destroy]"},
		{"refresh-only", refreshOnlyMode, nil, counts + " [refresh-only]"},
		{"normal", Mode{Refresh: sdk.RefreshDisabled}, nil, counts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := modeService(deletionSummary())
			p, h := newTestPluginWithHarness(svc)
			h.Ctx.Pins = tc.pins
			drainActivate(t, p, Input{Mode: tc.mode})

			var rows []string
			for _, row := range strings.Split(modeView(p), "\n") {
				rows = append(rows, strings.TrimRight(row, " "))
			}
			if !slices.Contains(rows, tc.want) {
				t.Errorf("no row is %q:\n%s", tc.want, strings.Join(rows, "\n"))
			}
		})
	}
}

func TestPlanView_GivenAFilterThatMatchesNothing_ShouldKeepTheModeLabel(t *testing.T) {
	svc, _ := modeService(deletionSummary())
	p := drainActivate(t, newTestPlugin(svc), Input{Mode: destroyMode, Targets: []string{"aws_db_instance.main"}})
	pressKeys(p, "/zzz")

	if view := modeView(p); !strings.Contains(view, "No matching changes. [targeted] [destroy]") {
		t.Errorf("view lacks the labels:\n%s", view)
	}
}

func TestPlanView_GivenNoChanges_ShouldSayWhatTheModeLookedFor(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		want  string
	}{
		"destroy":           {Input{Mode: destroyMode}, "No changes. No objects need to be destroyed. [destroy]"},
		"destroy, targeted": {Input{Mode: destroyMode, Targets: []string{"a.b"}}, "No changes to the targeted resources. Other resources may have changes. [destroy]"},
		"refresh-only":      {Input{Mode: refreshOnlyMode}, "No changes outside Terraform. [refresh-only]"},
		"refresh-only, targeted": {Input{Mode: refreshOnlyMode, Targets: []string{"a.b"}},
			"No changes outside Terraform to the targeted resources. Other resources may have changed. [refresh-only]"},
		"normal": {Input{}, "No changes. Infrastructure is up-to-date."},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := modeService(&sdk.PlanSummary{})
			p := drainActivate(t, newTestPlugin(svc), tc.input)

			if verdict, _, _ := strings.Cut(modeView(p), "\n"); verdict != tc.want {
				t.Errorf("verdict = %q, want %q", verdict, tc.want)
			}
		})
	}
}

func TestPlanView_GivenARunWithoutAPlan_ShouldLabelIt(t *testing.T) {
	const lock = "Error acquiring the state lock\n\nLock Info:\n  ID:        abc-123\n  Who:       a@b\n"
	fail := func(message string) func(*Plugin) {
		return func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New(message)}) }
	}
	for name, tc := range map[string]struct {
		json    bool
		then    func(*Plugin)
		labeled string
		plain   string
	}{
		"log":            {false, func(*Plugin) {}, "terraform plan [destroy]... 0s", "terraform plan... 0s"},
		"log closed":     {false, func(p *Plugin) { p.stack.Clear() }, "Running terraform plan [destroy]... 0s", "Running terraform plan... 0s"},
		"json":           {true, func(*Plugin) {}, "Running terraform plan [destroy]... 0s", "Running terraform plan... 0s"},
		"cancelled":      {false, (*Plugin).Cancel, "[destroy]\nError: cancelled", "Error: cancelled"},
		"failed":         {false, fail("no credentials"), "[destroy]\nError: no credentials", "Error: no credentials"},
		"locked":         {false, fail(lock), "[destroy]\nState Lock Detected", "State Lock Detected"},
		"log, reopened":  {false, func(p *Plugin) { p.Cancel(); pressKeys(p, "l") }, "terraform plan [destroy]... 0s", "terraform plan... 0s"},
		"cancelled json": {true, (*Plugin).Cancel, "[destroy]\nError: cancelled", "Error: cancelled"},
	} {
		for mode, want := range map[Mode]string{destroyMode: tc.labeled, {}: tc.plain} {
			t.Run(name+"/"+mode.Label(), func(t *testing.T) {
				p := newTestPlugin(&sdktest.MockService{})
				defer p.Shutdown()
				p.Activate(Input{Mode: mode, JSON: tc.json})

				tc.then(p)

				if view := modeView(p); !strings.HasPrefix(view, want) {
					t.Errorf("view should start with %q:\n%s", want, view)
				}
			})
		}
	}
}

func TestPlan_GivenALoadedPlan_ShouldIgnoreTheMode(t *testing.T) {
	for name, changes := range map[string]*sdk.PlanSummary{"changes": deletionSummary(), "clean": {}} {
		for format, json := range map[string]bool{"human": false, "json": true} {
			t.Run(name+"/"+format, func(t *testing.T) {
				changes.Preseeded = true
				svc, _ := modeService(changes)
				p := drainActivate(t, newTestPlugin(svc), Input{Mode: destroyMode, JSON: json})

				if view := modeView(p); strings.Contains(view, "[destroy]") || strings.Contains(view, "need to be destroyed") {
					t.Errorf("a loaded plan shows the mode of the flags:\n%s", view)
				}
				if req := p.applyRequest("x", false); req.Destroy || req.ModeLabel != "" {
					t.Errorf("request has Destroy %t, ModeLabel %q; want neither", req.Destroy, req.ModeLabel)
				}
			})
		}
	}
}

// The input is what the next run plans; the plan on screen keeps the mode it was made in.
func TestPlan_GivenAnotherModeForTheNextRun_ShouldKeepThatOfThePlanOnScreen(t *testing.T) {
	for _, tc := range []struct{ ran, next Mode }{{destroyMode, Mode{}}, {Mode{}, destroyMode}} {
		t.Run("ran "+tc.ran.Label(), func(t *testing.T) {
			svc, _ := modeService(deletionSummary())
			p := drainActivate(t, newTestPlugin(svc), Input{Mode: tc.ran})
			t.Cleanup(p.Shutdown)

			p.input.Mode = tc.next

			req := findApplyRequest(p.requestApply())
			if req == nil || req.PlanFile != p.planFile.Path() || req.Destroy != tc.ran.Destroy || req.ModeLabel != tc.ran.Label() {
				t.Errorf("request = %+v, want the plan file with mode %+v", req, tc.ran)
			}
			if view := modeView(p); strings.Contains(view, "[destroy]") != tc.ran.Destroy {
				t.Errorf("the label is not that of the plan made in %+v:\n%s", tc.ran, view)
			}

			p.Refresh()

			if view := modeView(p); strings.Contains(view, "[destroy]") != tc.next.Destroy {
				t.Errorf("the label is not that of the run in %+v:\n%s", tc.next, view)
			}
		})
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
		for _, input := range []Input{{Mode: destroyMode}, {Mode: Mode{Refresh: sdk.RefreshDisabled}}, {Replace: []string{"a.b"}}} {
			t.Run(name+"/"+input.Mode.Label(), func(t *testing.T) {
				svc, calls := modeService(deletionSummary())
				p, h := newTestPluginWithHarness(svc)
				t.Cleanup(p.Shutdown)
				drainActivate(t, p, input)

				drainAssessmentPlan(t, p, replan(p, h), nil)

				if len(*calls) != 2 {
					t.Fatalf("plans = %d, want 2", len(*calls))
				}
				assertMode(t, (*calls)[1], input.Mode, input.Replace)
				if view := modeView(p); strings.Contains(view, "[destroy]") != input.Mode.Destroy {
					t.Errorf("wrong label for %+v:\n%s", input.Mode, view)
				}
			})
		}
	}
}

func TestPlan_GivenModeFlags_WhenTheContextSwitches_ShouldEndThem(t *testing.T) {
	svc, calls := modeService(deletionSummary())
	p, h := newTestPluginWithHarness(svc)
	t.Cleanup(p.Shutdown)
	drainActivate(t, p, Input{Mode: destroyMode, Replace: []string{"a.b"}})

	h.Ctx = &sdk.Context{WorkingDir: "/next"}
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextSwitched})
	if view := modeView(p); strings.Contains(view, "[destroy]") {
		t.Errorf("the label outlives the Context:\n%s", view)
	}
	drainActivate(t, p, Input{})

	assertMode(t, (*calls)[1], Mode{}, nil)
	req := findApplyRequest(p.requestApply())
	if req == nil || req.Destroy || req.ModeLabel != "" {
		t.Errorf("request = %+v, want a normal plan's", req)
	}
}
