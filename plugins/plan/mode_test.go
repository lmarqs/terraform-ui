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
		LoadedPlan: summary != nil && summary.Preseeded,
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

// planInMode runs input to its result, then the given keys and what they start.
func planInMode(t *testing.T, summary *sdk.PlanSummary, input Input, keys string) (*Plugin, *sdktest.PluginDepsHarness, *[]sdk.PlanOptions) {
	t.Helper()
	svc, calls := modeService(summary)
	p, h := newTestPluginWithHarness(svc)
	t.Cleanup(p.Shutdown)
	drainActivate(t, p, input)
	drainAssessmentPlan(t, p, pressKeys(p, keys), nil)
	return p, h, calls
}

func latest(calls *[]sdk.PlanOptions) sdk.PlanOptions { return (*calls)[len(*calls)-1] }

func topID(p *Plugin) string { return p.stack.Peek().ID() }

func TestModeKey_ShouldReplanInTheChosenMode(t *testing.T) {
	noRefresh := Mode{Refresh: sdk.RefreshDisabled}
	for _, tc := range []struct {
		flags Mode
		key   string
		want  Mode
	}{
		{Mode{}, "n", Mode{}},
		{Mode{}, "d", destroyMode},
		{Mode{}, "r", refreshOnlyMode},
		{destroyMode, "n", Mode{}},
		{destroyMode, "r", refreshOnlyMode},
		{refreshOnlyMode, "n", Mode{}},
		{refreshOnlyMode, "d", destroyMode},
		{noRefresh, "n", noRefresh},
		{noRefresh, "d", Mode{Destroy: true, Refresh: sdk.RefreshDisabled}},
		{noRefresh, "r", refreshOnlyMode},
		{Mode{Refresh: sdk.RefreshEnabled}, "d", Mode{Destroy: true, Refresh: sdk.RefreshEnabled}},
	} {
		t.Run(tc.flags.Label()+"/"+tc.key, func(t *testing.T) {
			replace := []string{"a.b"}
			p, _, calls := planInMode(t, deletionSummary(), Input{Mode: tc.flags, Replace: replace}, "c"+tc.key)

			if len(*calls) != 2 {
				t.Fatalf("plans = %d, want 2", len(*calls))
			}
			assertMode(t, latest(calls), tc.want, replace)
			req := findApplyRequest(p.requestApply())
			if req == nil || req.PlanFile != latest(calls).PlanFile || req.Destroy != tc.want.Destroy || req.ModeLabel != tc.want.Label() {
				t.Errorf("request = %+v, want the new plan file in mode %+v", req, tc.want)
			}
		})
	}
}

func TestModeKey_WhenTheRunStarts_ShouldShowItsLog(t *testing.T) {
	p, _, _ := planInMode(t, deletionSummary(), Input{}, "")

	pressKeys(p, "cd")

	if view := modeView(p); topID(p) != "stream" || !strings.HasPrefix(view, "terraform plan [destroy]...") {
		t.Errorf("want the log of the destroy run:\n%s", view)
	}
}

func TestModeKey_GivenPins_ShouldDestroyOnlyThem(t *testing.T) {
	p, h, calls := planInMode(t, deletionSummary(), Input{}, "")
	h.Ctx.Pins = sdk.Pins{"aws_db_instance.main"}

	drainAssessmentPlan(t, p, pressKeys(p, "cd"), nil)

	if got := latest(calls); !got.Destroy || !slices.Equal(got.Targets, []string{"aws_db_instance.main"}) {
		t.Errorf("planned with destroy %t, targets %q; want only the pin destroyed", got.Destroy, got.Targets)
	}
}

func TestAutoApply_GivenADestroyPlan_ShouldAskFirst(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		keys  string
		auto  bool
	}{
		"key":          {Input{}, "cd", false},
		"flag":         {Input{Mode: destroyMode}, "", false},
		"refresh-only": {Input{}, "cr", true},
		"normal":       {Input{Mode: destroyMode}, "cn", true},
	} {
		t.Run(name, func(t *testing.T) {
			p, _, _ := planInMode(t, deletionSummary(), tc.input, tc.keys)

			assertAppliesSavedPlan(t, p, pressKeys(p, "A"), tc.auto)
		})
	}
}

// modeEnds are the states in which something can end the mode that c chose: each starts
// from a finished plan and leaves a run in destroy mode in that state.
var modeEnds = map[string]func(t *testing.T, p *Plugin){
	"done":    func(t *testing.T, p *Plugin) { drainAssessmentPlan(t, p, pressKeys(p, "cd"), nil) },
	"loading": func(_ *testing.T, p *Plugin) { pressKeys(p, "cd") },
	"cancelled": func(_ *testing.T, p *Plugin) {
		pressKeys(p, "cd")
		p.Cancel()
	},
	"failed": func(_ *testing.T, p *Plugin) {
		pressKeys(p, "cd")
		p.Update(PlanResultMsg{Err: errors.New("no credentials")})
	},
}

func TestPlanInvalidated_GivenAModeFromTheKey_ShouldPlanNormallyNext(t *testing.T) {
	assertNextModeAfterInvalidation(t, Mode{})
}

func TestPlanInvalidated_GivenAModeFromAFlag_ShouldKeepIt(t *testing.T) {
	assertNextModeAfterInvalidation(t, refreshOnlyMode)
	assertNextModeAfterInvalidation(t, Mode{Refresh: sdk.RefreshDisabled})
}

// assertNextModeAfterInvalidation chooses destroy over flags and checks that the plan
// after an invalidation is that of the flags.
func assertNextModeAfterInvalidation(t *testing.T, flags Mode) {
	t.Helper()
	for name, arrange := range modeEnds {
		t.Run(flags.Label()+"/"+name, func(t *testing.T) {
			p, h, calls := planInMode(t, deletionSummary(), Input{Mode: flags}, "")
			arrange(t, p)
			ran := p.status == sdk.StatusDone

			h.InvalidatePlan()
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

			if view := modeView(p); strings.Contains(view, "[destroy]") != ran {
				t.Errorf("only a plan still on screen keeps its label:\n%s", view)
			}
			before := len(*calls)
			drainAssessmentPlan(t, p, p.Activate(Input{}), nil)
			if len(*calls) != before+1 {
				t.Fatalf("plans = %d, want one more than %d", len(*calls), before)
			}
			assertMode(t, latest(calls), flags, nil)
		})
	}
}

func TestContextSwitch_ShouldEndTheMode(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		keys  string
	}{"key": {Input{}, "cd"}, "flag": {Input{Mode: destroyMode}, ""}, "both": {Input{Mode: refreshOnlyMode}, "cd"}} {
		t.Run(name, func(t *testing.T) {
			p, h, calls := planInMode(t, deletionSummary(), tc.input, tc.keys)

			h.Ctx = &sdk.Context{WorkingDir: "/next"}
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextSwitched})
			drainAssessmentPlan(t, p, p.Activate(Input{}), nil)

			assertMode(t, latest(calls), Mode{}, nil)
		})
	}
}

func TestModeKey_WhenTheRunIsRetried_ShouldKeepTheMode(t *testing.T) {
	const lock = "Error acquiring the state lock\n\nLock Info:\n  ID:        abc-123\n  Who:       a@b\n"
	fail := func(message string) func(*Plugin) {
		return func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New(message)}) }
	}
	retries := map[string]func(*Plugin) tea.Cmd{
		"ctrl+r":    func(p *Plugin) tea.Cmd { return p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR}) },
		"entered":   func(p *Plugin) tea.Cmd { return p.Activate(Input{}) },
		"other key": func(p *Plugin) tea.Cmd { return pressKeys(p, "cd") },
	}
	for name, end := range map[string]func(*Plugin){"cancelled": (*Plugin).Cancel, "failed": fail("no credentials"), "locked": fail(lock)} {
		for how, retry := range retries {
			t.Run(name+"/"+how, func(t *testing.T) {
				p, _, calls := planInMode(t, deletionSummary(), Input{}, "")
				pressKeys(p, "cd")
				end(p)
				if view := modeView(p); !strings.HasPrefix(view, "[destroy]") {
					t.Errorf("the screen does not name the mode:\n%s", view)
				}

				drainAssessmentPlan(t, p, retry(p), nil)

				assertMode(t, latest(calls), destroyMode, nil)
			})
		}
	}
}

func TestModeKey_WhenThePinsChange_ShouldKeepTheMode(t *testing.T) {
	p, h, calls := planInMode(t, deletionSummary(), Input{}, "cd")

	h.InvalidatePlan()
	h.Ctx = h.Ctx.WithPins(sdk.Pins{"a.b"})
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextPinsChanged})
	drainAssessmentPlan(t, p, p.requestApply(), nil)

	assertMode(t, latest(calls), destroyMode, nil)
	if got := latest(calls).Targets; !slices.Equal(got, []string{"a.b"}) {
		t.Errorf("targets = %q, want the new pin", got)
	}
}

const modeChip = "c plan mode"

func TestModeKey_GivenALoadedPlanOrJSON_ShouldDoNothing(t *testing.T) {
	loaded := deletionSummary()
	loaded.Preseeded = true
	start := func(svc sdk.Service, input Input) func(t *testing.T) *Plugin {
		return func(t *testing.T) *Plugin { return drainActivate(t, newTestPlugin(svc), input) }
	}
	service := func(summary *sdk.PlanSummary) *sdktest.MockService {
		svc, _ := modeService(summary)
		return svc
	}
	for name, open := range map[string]func(t *testing.T) *Plugin{
		"loaded, live":     start(refusingService{service(deletionSummary())}, Input{}),
		"loaded, recorded": start(service(loaded), Input{}),
		"loaded, clean":    start(service(&sdk.PlanSummary{Preseeded: true}), Input{}),
		"loaded, unreadable": func(t *testing.T) *Plugin {
			p := newTestPlugin(refusingService{&sdktest.MockService{}})
			p.Activate(Input{})
			p.Update(PlanResultMsg{Err: errors.New("reading plan file")})
			return p
		},
		"loaded, recorded, then unreadable": func(t *testing.T) *Plugin {
			p := drainActivate(t, newTestPlugin(service(loaded)), Input{})
			p.Refresh()
			p.Update(PlanResultMsg{Err: errors.New("reading plan file")})
			return p
		},
		"json": start(service(deletionSummary()), Input{JSON: true}),
		"json, failed": func(t *testing.T) *Plugin {
			p := newTestPlugin(&sdktest.MockService{})
			p.Activate(Input{JSON: true})
			p.Update(planJSONMsg{Err: errors.New("no credentials")})
			return p
		},
		"idle": func(*testing.T) *Plugin { return newTestPlugin(&sdktest.MockService{}) },
		"loading behind the log": func(*testing.T) *Plugin {
			p := newTestPlugin(&sdktest.MockService{})
			p.Activate(Input{})
			p.stack.Clear()
			return p
		},
		"filter": func(t *testing.T) *Plugin {
			p := drainActivate(t, newTestPlugin(service(deletionSummary())), Input{})
			pressKeys(p, "/")
			return p
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t)
			t.Cleanup(p.Shutdown)
			top := topID(p)

			if view := modeView(p); strings.Contains(view, "plan mode") {
				t.Errorf("the screen offers the key:\n%s", view)
			}
			pressKeys(p, "c")

			if topID(p) != top {
				t.Errorf("c opened %q", topID(p))
			}
		})
	}
}

func TestPlanView_GivenAPlanThatTerraformMade_ShouldOfferTheModeKeyInTheActionsBar(t *testing.T) {
	const lock = "Error acquiring the state lock\n\nLock Info:\n  ID:        abc-123\n  Who:       a@b\n"
	for name, tc := range map[string]struct {
		result PlanResultMsg
		bar    string
	}{
		"changes":    {PlanResultMsg{Summary: deletionSummary()}, "e edit t taint T untaint a apply A auto-apply " + modeChip},
		"no changes": {PlanResultMsg{Summary: &sdk.PlanSummary{}}, modeChip},
		"failed":     {PlanResultMsg{Err: errors.New("no credentials")}, modeChip},
		"locked":     {PlanResultMsg{Err: errors.New(lock)}, "u force-unlock " + modeChip},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			t.Cleanup(p.Shutdown)
			p.Activate(Input{})
			p.Update(tc.result)

			rows := strings.Split(strings.TrimRight(modeView(p), "\n "), "\n")
			if last := strings.TrimSpace(rows[len(rows)-1]); last != tc.bar || strings.TrimSpace(rows[len(rows)-2]) != "" {
				t.Errorf("last rows = %q, want a blank one and %q", rows[max(len(rows)-3, 0):], tc.bar)
			}
			pressKeys(p, "c")
			if topID(p) != "actions" {
				t.Errorf("c opened %q", topID(p))
			}
		})
	}
}

// The frame and the run it starts must not disagree on what is destroyed.
func TestModeFrame_ShouldSayWhatTheNextPlanCovers(t *testing.T) {
	for name, tc := range map[string]struct {
		pins, pruned sdk.Pins
		flags        []string
		says         string
		normal, rest []string
	}{
		"nothing":               {says: "covers every resource"},
		"a pin":                 {pins: sdk.Pins{"a.b"}, says: "covers 1 target\n(destroy also takes what depends on them)", normal: []string{"a.b"}, rest: []string{"a.b"}},
		"a pin and a flag":      {pins: sdk.Pins{"a.b"}, flags: []string{"c.d", "a.b"}, says: "covers 2 targets\n(destroy also takes what depends on them)", normal: []string{"a.b", "c.d"}, rest: []string{"a.b", "c.d"}},
		"pruned":                {pruned: sdk.Pins{"a.b"}, says: "destroy and refresh-only cover 1 target,\nnormal every resource\n(destroy also takes what depends on them)", rest: []string{"a.b"}},
		"pruned, some pin left": {pins: sdk.Pins{"a.b"}, pruned: sdk.Pins{"c.d"}, says: "covers 1 target\n(destroy also takes what depends on them)", normal: []string{"a.b"}, rest: []string{"a.b"}},
		"pruned and a flag":     {pruned: sdk.Pins{"a.b"}, flags: []string{"c.d"}, says: "destroy and refresh-only cover 2 targets,\nnormal 1 target\n(destroy also takes what depends on them)", normal: []string{"c.d"}, rest: []string{"a.b", "c.d"}},
	} {
		for key, want := range map[string][]string{"n": tc.normal, "d": tc.rest, "r": tc.rest} {
			t.Run(name+"/"+key, func(t *testing.T) {
				p, h, calls := planInMode(t, deletionSummary(), Input{Targets: tc.flags}, "")
				h.Ctx.Pins, h.Ctx.PrunedPins = tc.pins, tc.pruned

				pressKeys(p, "c")
				var rows []string
				for _, row := range strings.Split(modeView(p), "\n") {
					rows = append(rows, strings.Trim(row, " │"))
				}
				if view := strings.Join(rows, "\n"); !strings.Contains(view, "Plan mode\n"+tc.says+"\n") {
					t.Errorf("frame does not say %q:\n%s", tc.says, view)
				}

				drainAssessmentPlan(t, p, pressKeys(p, key), nil)
				if got := latest(calls).Targets; !slices.Equal(got, want) {
					t.Errorf("targets = %q, want %q", got, want)
				}
				if view := modeView(p); strings.Contains(view, "[targeted]") != (len(want) > 0) {
					t.Errorf("wrong scope label for %q:\n%s", want, view)
				}
			})
		}
	}
}

// Only a mode that differs from the normal one keeps the pruned pins.
func TestRunPlan_GivenPrunedPinsAndAModeFlag_ShouldCoverThemUnlessThePlanIsNormal(t *testing.T) {
	for mode, want := range map[Mode][]string{
		destroyMode:                    {"a.b"},
		refreshOnlyMode:                {"a.b"},
		{Refresh: sdk.RefreshDisabled}: nil,
	} {
		p, h, calls := planInMode(t, deletionSummary(), Input{Mode: mode}, "")
		h.Ctx.PrunedPins = sdk.Pins{"a.b"}

		drainAssessmentPlan(t, p, p.Refresh(), nil)

		if got := latest(calls).Targets; !slices.Equal(got, want) {
			t.Errorf("%+v: targets = %q, want %q", mode, got, want)
		}
	}
}

func TestModeFrame_WhenItIsCancelledOrItsPlanGoes_ShouldCloseAndChangeNothing(t *testing.T) {
	context := func(reason sdk.ContextChangeReason) func(*Plugin, *sdktest.PluginDepsHarness) {
		return func(p *Plugin, h *sdktest.PluginDepsHarness) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: reason})
		}
	}
	for name, happen := range map[string]func(*Plugin, *sdktest.PluginDepsHarness){
		"esc":            func(p *Plugin, _ *sdktest.PluginDepsHarness) { p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc}) },
		"pins changed":   context(sdk.ContextPinsChanged),
		"pins pruned":    context(sdk.ContextPinsPruned),
		"context switch": context(sdk.ContextSwitched),
		"invalidated": func(p *Plugin, _ *sdktest.PluginDepsHarness) {
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
		},
		"new result": func(p *Plugin, _ *sdktest.PluginDepsHarness) { p.Update(PlanResultMsg{Summary: deletionSummary()}) },
	} {
		t.Run(name, func(t *testing.T) {
			p, h, calls := planInMode(t, deletionSummary(), Input{}, "c")
			if topID(p) != "actions" {
				t.Fatalf("setup: top = %q", topID(p))
			}

			happen(p, h)

			if topID(p) != "list" || p.Busy() || len(*calls) != 1 {
				t.Errorf("top = %q, busy = %t, plans = %d; want the list and no run", topID(p), p.Busy(), len(*calls))
			}
			drainAssessmentPlan(t, p, p.startReplan(true), nil)
			assertMode(t, latest(calls), Mode{}, nil)
		})
	}
}

func TestPlan_GivenALoadedPlanAndAModeFlag_WhenItIsRead_ShouldShowNoMode(t *testing.T) {
	for name, then := range map[string]func(*Plugin){
		"log":         func(*Plugin) {},
		"log closed":  func(p *Plugin) { p.stack.Clear() },
		"failed read": func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("reading plan file")}) },
	} {
		for _, mode := range []Mode{destroyMode, refreshOnlyMode} {
			t.Run(name+"/"+mode.Label(), func(t *testing.T) {
				p := newTestPlugin(refusingService{&sdktest.MockService{}})
				t.Cleanup(p.Shutdown)
				p.Activate(Input{Mode: mode})

				then(p)

				if view := modeView(p); strings.Contains(view, "["+mode.Label()+"]") {
					t.Errorf("a loaded plan shows the mode of the flags:\n%s", view)
				}
			})
		}
	}
}

func TestDestroyFromTheKey_WhenAPinChangeLeavesNoTarget_ShouldEnd(t *testing.T) {
	x := sdk.Pins{"a.b"}
	for name, tc := range map[string]struct {
		input        Input
		key          string
		pins, pruned sdk.Pins // before the change
		next, memory sdk.Pins // after it
		reason       sdk.ContextChangeReason
		want         Mode
	}{
		"unpinned":                    {key: "d", pins: x, reason: sdk.ContextPinsChanged},
		"pruned pins forgotten":       {key: "d", pruned: x, reason: sdk.ContextPinsPruned},
		"unpinned under a flag":       {input: Input{Mode: refreshOnlyMode}, key: "d", pins: x, reason: sdk.ContextPinsChanged, want: refreshOnlyMode},
		"unpinned, the flag destroys": {input: Input{Mode: destroyMode}, key: "d", pins: x, reason: sdk.ContextPinsChanged, want: destroyMode},
		"pruned, remembered":          {key: "d", pins: x, memory: x, reason: sdk.ContextPinsPruned, want: destroyMode},
		"another pin left":            {key: "d", pins: sdk.Pins{"a.b", "c.d"}, next: x, reason: sdk.ContextPinsChanged, want: destroyMode},
		"a -target left":              {input: Input{Targets: []string{"e.f"}}, key: "d", pins: x, reason: sdk.ContextPinsChanged, want: destroyMode},
		"refresh-only":                {key: "r", pins: x, reason: sdk.ContextPinsChanged, want: refreshOnlyMode},
	} {
		t.Run(name, func(t *testing.T) {
			p, h, calls := planInMode(t, deletionSummary(), tc.input, "")
			h.Ctx.Pins, h.Ctx.PrunedPins = tc.pins, tc.pruned
			drainAssessmentPlan(t, p, pressKeys(p, "c"+tc.key), nil)
			label := p.ran.Label()

			next := h.Ctx.WithPins(tc.next)
			next.PrunedPins = tc.memory
			h.Ctx = next
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: next, Reason: tc.reason})

			if view := modeView(p); !strings.Contains(view, "[targeted] ["+label+"]") {
				t.Errorf("the plan on screen lost its labels:\n%s", view)
			}
			drainAssessmentPlan(t, p, p.Refresh(), nil)
			assertMode(t, latest(calls), tc.want, nil)
		})
	}
}

func TestPlanView_GivenATargetedRunWithoutAPlan_ShouldNameItsScope(t *testing.T) {
	const lock = "Error acquiring the state lock\n\nLock Info:\n  ID:        abc-123\n  Who:       a@b\n"
	fail := func(message string) func(*Plugin) {
		return func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New(message)}) }
	}
	for name, tc := range map[string]struct {
		end  func(*Plugin)
		text string
	}{
		"cancelled": {(*Plugin).Cancel, "Error: cancelled"},
		"failed":    {fail("no credentials"), "Error: no credentials"},
		"locked":    {fail(lock), "State Lock Detected"},
	} {
		for tags, input := range map[string]Input{
			"[targeted] [destroy]\n": {Mode: destroyMode, Targets: []string{"a.b"}},
			"[targeted]\n":           {Targets: []string{"a.b"}},
		} {
			t.Run(name+"/"+input.Mode.Label(), func(t *testing.T) {
				p := newTestPlugin(&sdktest.MockService{})
				t.Cleanup(p.Shutdown)
				p.Activate(input)

				tc.end(p)

				if view := modeView(p); !strings.HasPrefix(view, tags+tc.text) {
					t.Errorf("view should start with %q:\n%s", tags+tc.text, view)
				}
			})
		}
	}
}

// A plan loaded with -plan ignores -target, so a failed read is not targeted.
func TestPlanView_GivenALoadedPlanThatCannotBeRead_ShouldNameNoScope(t *testing.T) {
	loaded := deletionSummary()
	loaded.Preseeded = true
	recorded, _ := modeService(loaded)
	for name, svc := range map[string]sdk.Service{"live": refusingService{&sdktest.MockService{}}, "recorded": recorded} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin(svc)
			t.Cleanup(p.Shutdown)
			drainActivate(t, p, Input{Targets: []string{"a.b"}})
			p.Refresh()
			p.Update(PlanResultMsg{Err: errors.New("reading plan file")})

			if view := modeView(p); !strings.HasPrefix(view, "Error: reading plan file") {
				t.Errorf("want only the error:\n%s", view)
			}
		})
	}
}

func TestAutoApply_GivenADestroyPlan_ShouldNotBeOffered(t *testing.T) {
	for key, offered := range map[string]bool{"d": false, "r": true, "n": true} {
		t.Run(key, func(t *testing.T) {
			p, h, _ := planInMode(t, deletionSummary(), Input{}, "")
			h.Ctx.Pins = sdk.Pins{"aws_db_instance.main"}
			drainAssessmentPlan(t, p, pressKeys(p, "c"+key), nil)

			for _, view := range []string{"actions bar", "palette"} {
				screen := modeView(p)
				if strings.Contains(screen, "auto-apply") != offered || !strings.Contains(strings.ReplaceAll(screen, "auto-apply", ""), "apply") {
					t.Errorf("%s: want apply, and auto-apply %t:\n%s", view, offered, screen)
				}
				pressKeys(p, "!")
			}
		})
	}
}
