package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// newReviewedPlanApp pins pins, runs Plan to a plan of summary and returns the
// App and the messages Plan produced when the plan finished.
func newReviewedPlanApp(t *testing.T, pins []string, summary *sdk.PlanSummary) (App, []tea.Msg) {
	t.Helper()
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	begin(app)
	if len(pins) > 0 {
		deliver(&app, sdk.PinToggleRequestMsg{Addresses: pins})
	}
	model, _ := app.Update(sdk.NavigateMsg{PluginID: "plan"})
	app = model.(App)
	model, cmd := app.Update(tfuiplan.PlanResultMsg{Summary: summary})
	return model.(App), flatten(cmd)
}

// press sends key to the App and returns the ApplyRequestMsg it produced.
func press(t *testing.T, app *App, key rune) tfuiplan.ApplyRequestMsg {
	t.Helper()
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	*app = model.(App)
	for _, msg := range flatten(cmd) {
		if req, ok := requested(*app, msg).(tfuiplan.ApplyRequestMsg); ok {
			return req
		}
	}
	t.Fatalf("setup: %q produced no apply request", key)
	return tfuiplan.ApplyRequestMsg{}
}

func applyStarted(app *App) bool {
	return app.ActivePlugin() != nil && app.ActivePlugin().ID() == "apply"
}

// A plan reviewed with A stops being current when a pin toggle or an
// invalidation lands before the App handles the apply request: Apply must not
// run it, and the user stays on the stale plan, where A replans.
func TestApplyRequestMsg_GivenPlanMadeStaleAfterA_ShouldNotStartApply(t *testing.T) {
	cases := []struct {
		name      string
		between   []tea.Msg
		wantApply bool
	}{
		{"nothing in between", nil, true},
		{"pin toggle", []tea.Msg{sdk.PinToggleRequestMsg{Addresses: []string{"aws_s3_bucket.logs"}}}, false},
		{"plan invalidation", []tea.Msg{sdk.PlanInvalidatedEvent{}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}}}
			app, msgs := newReviewedPlanApp(t, nil, summary)
			deliver(&app, msgs...)
			req := press(t, &app, 'A')
			deliver(&app, tc.between...)

			deliver(&app, req)

			if got := applyStarted(&app); got != tc.wantApply {
				t.Fatalf("Apply started = %v, want %v", got, tc.wantApply)
			}
			if !tc.wantApply && app.ActivePlugin().ID() != "plan" {
				t.Fatalf("active plugin = %q, want plan", app.ActivePlugin().ID())
			}
		})
	}
}

// a on the stale plan only shows the new plan, and a on the new plan applies its file,
// whichever message lands first.
func TestApplyRequestMsg_GivenAReplan_ShouldShowThePlanAndApplyItOnTheNextA(t *testing.T) {
	for _, reversed := range []bool{false, true} {
		name := map[bool]string{false: "completion first", true: "completion last"}[reversed]
		t.Run(name, func(t *testing.T) {
			summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}}}
			app, msgs := newReviewedPlanApp(t, []string{"aws_s3_bucket.logs", unchangedPin}, summary)
			deliver(&app, msgs...)
			deliver(&app, sdk.PlanInvalidatedEvent{})
			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
			app = model.(App)
			if !app.ActivePlugin().(*tfuiplan.Plugin).Busy() {
				t.Fatalf("setup: a did not replan the stale plan (%d messages)", len(flatten(cmd)))
			}
			model, cmd = app.Update(tfuiplan.PlanResultMsg{Summary: summary})
			app = model.(App)
			replanned := flatten(cmd)
			completion, _ := splitCompletion(t, replanned)
			if reversed {
				for i, j := 0, len(replanned)-1; i < j; i, j = i+1, j-1 {
					replanned[i], replanned[j] = replanned[j], replanned[i]
				}
			}

			deliver(&app, replanned...)

			if applyStarted(&app) {
				t.Fatal("the first a started Apply on a plan the user has not seen")
			}

			req := press(t, &app, 'a')
			if req.PlanFile != completion.PlanFile {
				t.Fatalf("second a requested plan file %q, want the new plan's %q", req.PlanFile, completion.PlanFile)
			}
			deliver(&app, req)
			if !applyStarted(&app) {
				t.Fatal("the second a did not start Apply")
			}
		})
	}
}

func TestGoHome_GivenReopenBeforeItsCmdIsDelivered_ShouldKeepThePlan(t *testing.T) {
	for name, pins := range map[string][]string{"no pin": nil, "a pin that the plan leaves unchanged": {unchangedPin}} {
		t.Run(name, func(t *testing.T) {
			app, msgs := newReviewedPlanApp(t, pins, changes("aws_s3_bucket.logs"))
			deliver(&app, msgs...)
			plan := app.ActivePlugin().(*tfuiplan.Plugin)

			model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
			model, _ = model.(App).Update(sdk.NavigateMsg{PluginID: "plan"})
			app = model.(App)

			if app.ActivePlugin() != sdk.Plugin(plan) || plan.Busy() {
				t.Fatal("want Plan reopened on the plan as it was")
			}
			if got := app.holder.current.Pins; !slices.Equal(got, pins) {
				t.Errorf("pins = %v, want %v", got, pins)
			}
		})
	}
}

// The pinned-only view hides what the plan changes beyond the pins, so A must show that
// before applying it.
func TestApplyRequestMsg_GivenPinnedOnlyView_ShouldShowHiddenChangeThenApplyTheReviewedPlanFile(t *testing.T) {
	const dependency = "aws_iam_role.dependency"
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: dependency}, Action: sdk.ActionUpdate},
	}}
	app, msgs := newReviewedPlanApp(t, []string{"aws_s3_bucket.logs", unchangedPin}, summary)
	completion, _ := splitCompletion(t, msgs)
	deliver(&app, msgs...)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	app = model.(App)
	if view := app.ActivePlugin().View(120, 40); strings.Contains(view, dependency) {
		t.Fatalf("setup: the pinned-only view shows the dependency:\n%s", view)
	}

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	app = model.(App)
	deliver(&app, flatten(cmd)...)
	if applyStarted(&app) {
		t.Fatal("the first A applied a change the view hid")
	}
	if view := app.ActivePlugin().View(120, 40); !strings.Contains(view, dependency) {
		t.Fatalf("the first A did not show the dependency:\n%s", view)
	}

	req := press(t, &app, 'A')
	if req.PlanFile != completion.PlanFile || !req.AutoApprove {
		t.Fatalf("second A requested %+v, want an auto-approved apply of %s", req, completion.PlanFile)
	}
	deliver(&app, req)
	if !applyStarted(&app) {
		t.Fatal("the second A did not start Apply")
	}
}

// A filter kept with Esc hides a deletion the saved plan makes, so A must show it before
// applying it.
func TestApplyRequestMsg_GivenAFilterHidesADeletion_ShouldShowItThenApplyTheReviewedPlanFile(t *testing.T) {
	const deletion = "aws_iam_role.dependency"
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: deletion}, Action: sdk.ActionDelete},
	}}
	for _, tc := range []struct {
		name string
		pins []string
		keys string
	}{
		{"action filter with pins", []string{"aws_s3_bucket.logs", unchangedPin}, "/~"},
		{"address filter with pins", []string{"aws_s3_bucket.logs", unchangedPin}, "/bucket"},
		{"action filter without pins", nil, "/~"},
		{"address filter without pins", nil, "/bucket"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, msgs := newReviewedPlanApp(t, tc.pins, summary)
			completion, _ := splitCompletion(t, msgs)
			deliver(&app, msgs...)
			for _, key := range tc.keys {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
				app = model.(App)
			}
			model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
			app = model.(App)
			if view := app.ActivePlugin().View(120, 40); strings.Contains(view, deletion) || !strings.Contains(view, "aws_s3_bucket.logs") {
				t.Fatalf("setup: want only the update listed:\n%s", view)
			}

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
			app = model.(App)
			deliver(&app, flatten(cmd)...)
			if applyStarted(&app) {
				t.Fatal("the first A applied a deletion the filter hid")
			}
			if view := app.ActivePlugin().View(120, 40); !strings.Contains(view, deletion) {
				t.Fatalf("the first A did not show the deletion:\n%s", view)
			}

			req := press(t, &app, 'A')
			if req.PlanFile != completion.PlanFile || !req.AutoApprove {
				t.Fatalf("second A requested %+v, want an auto-approved apply of %s", req, completion.PlanFile)
			}
			deliver(&app, req)
			if !applyStarted(&app) {
				t.Fatal("the second A did not start Apply")
			}
		})
	}
}

func TestGoHome_GivenThePlanCompletesAfterLeaving_ShouldReopenItWithThePins(t *testing.T) {
	const kept = "aws_s3_bucket.logs"
	for _, tc := range []struct {
		name string
		pins []string
	}{
		{"a pin the plan leaves unchanged", []string{unchangedPin}},
		{"both", []string{kept, unchangedPin}},
		{"a pin the plan changes", []string{kept}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newMockService("default", nil)
			registry := plugin.NewRegistry()
			registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p"})
			registry.Build(svc, nil)
			app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
			begin(app)
			deliver(&app, sdk.PinToggleRequestMsg{Addresses: tc.pins})
			pressKey := func(key rune) {
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
				app = model.(App)
			}
			pressKey('p')
			plan := app.ActivePlugin().(*tfuiplan.Plugin)
			pressKey('q')
			pressKey('q')
			if app.ActivePlugin() != nil || !plan.Busy() {
				t.Fatal("setup: want home with the plan still running")
			}

			deliver(&app, tfuiplan.PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: kept}, Action: sdk.ActionUpdate},
			}}})
			if plan.Busy() {
				t.Fatal("setup: the plan is still running")
			}
			pressKey('p')

			if app.ActivePlugin() != sdk.Plugin(plan) || plan.Busy() {
				t.Fatal("want Plan reopened on the plan that completed")
			}
			if got := app.holder.current.Pins; !slices.Equal(got, tc.pins) {
				t.Errorf("pins = %v, want %v", got, tc.pins)
			}
		})
	}
}
