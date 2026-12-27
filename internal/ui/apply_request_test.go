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
		if req, ok := requested(msg).(tfuiplan.ApplyRequestMsg); ok {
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

// The App's unpin of an address the replan no longer changes is the plan's own
// Context change, so the new plan stays current: a on the stale plan only shows it,
// and a on the new plan applies its file, whichever message lands first.
func TestApplyRequestMsg_GivenAReplanThatPrunesAPin_ShouldShowThePlanAndApplyItOnTheNextA(t *testing.T) {
	for _, reversed := range []bool{false, true} {
		name := map[bool]string{false: "completion first", true: "completion last"}[reversed]
		t.Run(name, func(t *testing.T) {
			summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}}}
			app, msgs := newReviewedPlanApp(t, []string{"aws_s3_bucket.logs", prunedPin}, summary)
			// Hold the completion so the plan keeps both pins until the replan.
			_, rest := splitCompletion(t, msgs)
			deliver(&app, rest...)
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

			if app.holder.current.Pins.Contains(prunedPin) {
				t.Fatalf("setup: the replan kept the pin it no longer changes: %v", app.holder.current.Pins)
			}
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

// The App's unpin of an address the completed plan no longer changes leaves that
// plan current: a and A apply the plan file the user reviewed.
func TestApplyRequestMsg_GivenPlanWhoseCompletionPrunedAPin_ShouldApplyTheReviewedPlanFile(t *testing.T) {
	for _, key := range []rune{'a', 'A'} {
		t.Run(string(key), func(t *testing.T) {
			app, completion := newPrunedPlanApp(t)
			plan := app.ActivePlugin().(*tfuiplan.Plugin)

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
			app = model.(App)

			if plan.Busy() {
				t.Fatalf("%q replanned after the plan's own prune, want the reviewed plan applied", key)
			}
			var req *tfuiplan.ApplyRequestMsg
			for _, msg := range flatten(cmd) {
				if msg, ok := requested(msg).(tfuiplan.ApplyRequestMsg); ok {
					req = &msg
				}
			}
			if req == nil {
				t.Fatalf("%q produced no apply request", key)
			}
			if req.PlanFile != completion.PlanFile {
				t.Fatalf("apply request plan file = %q, want the reviewed %q", req.PlanFile, completion.PlanFile)
			}
			deliver(&app, *req)
			if !applyStarted(&app) {
				t.Fatal("Apply did not start")
			}
		})
	}
}

// A pin the user makes after the prune changes what a plan would target, so the
// reviewed plan is stale and A replans.
func TestApplyRequestMsg_GivenUserPinAfterPrune_ShouldReplanInsteadOfApplying(t *testing.T) {
	app, _ := newPrunedPlanApp(t)
	plan := app.ActivePlugin().(*tfuiplan.Plugin)
	deliver(&app, sdk.PinToggleRequestMsg{Addresses: []string{prunedPin}})

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	app = model.(App)

	if !plan.Busy() {
		t.Fatal("A did not replan after the user's pin change")
	}
	for _, msg := range flatten(cmd) {
		if req, ok := requested(msg).(tfuiplan.ApplyRequestMsg); ok {
			t.Fatalf("A requested apply of a stale plan: %+v", req)
		}
	}
}

func TestHome_GivenAPlanWhoseEveryPinWasPruned_WhenPlanReopens_ShouldKeepThePlan(t *testing.T) {
	app := newFullyPrunedPlanApp(t)
	plan := app.ActivePlugin().(*tfuiplan.Plugin)

	reopenPlanFromHome(t, &app)

	if plan.Busy() || !app.review.Targeted() {
		t.Fatalf("Busy() = %t, Targeted() = %t; want the targeted plan kept", plan.Busy(), app.review.Targeted())
	}
}

func TestPinClear_GivenAPlanWhoseEveryPinWasPruned_WhenPlanReopens_ShouldReplanEverything(t *testing.T) {
	app := newFullyPrunedPlanApp(t)
	plan := app.ActivePlugin().(*tfuiplan.Plugin)

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	app = model.(App)
	deliver(&app, flatten(cmd)...)
	reopenPlanFromHome(t, &app)

	if !plan.Busy() || app.review.Targeted() || app.holder.current.Pins.HasAny() {
		t.Fatalf("Busy() = %t, Targeted() = %t, pins = %v; want a plan of everything", plan.Busy(), app.review.Targeted(), app.holder.current.Pins)
	}
}

func TestPinClear_GivenNewPlanAfterFullPrune_ShouldKeepThePlan(t *testing.T) {
	app := newFullyPrunedPlanApp(t)
	plan := app.ActivePlugin().(*tfuiplan.Plugin)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	app = model.(App)
	if !plan.Busy() {
		t.Fatal("setup: ctrl+r did not replan")
	}
	model, cmd := app.Update(tfuiplan.PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}},
	}})
	app = model.(App)
	deliver(&app, flatten(cmd)...)

	deliver(&app, sdk.PinClearRequestMsg{})
	reopenPlanFromHome(t, &app)

	if plan.Busy() {
		t.Fatal("Plan replanned a plan that already covers the whole Context")
	}
}

// The user has no pin to clear, so a clear that arrives while Plan runs must not
// report that it was refused.
func TestPinClear_GivenEveryPinPrunedAndPlanBusy_ShouldBeSilent(t *testing.T) {
	app := newFullyPrunedPlanApp(t)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	app = model.(App)
	if !app.ActivePlugin().(*tfuiplan.Plugin).Busy() {
		t.Fatal("setup: ctrl+r did not replan")
	}

	deliver(&app, sdk.PinClearRequestMsg{})

	if app.commandError != "" {
		t.Fatalf("clear with nothing pinned reported %q", app.commandError)
	}
}

// Keys can reach the App before the message of a Cmd that an earlier key
// returned, so the plan and its pins must survive Home in that order too.
func TestGoHome_GivenReopenBeforeItsCmdIsDelivered_ShouldKeepThePlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		app  func(*testing.T) App
	}{
		{"every pin pruned", newFullyPrunedPlanApp},
		{"one pin left", func(t *testing.T) App { app, _ := newPrunedPlanApp(t); return app }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.app(t)
			plan := app.ActivePlugin().(*tfuiplan.Plugin)
			pins := app.holder.current.Pins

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

// Targeting an unchanged resource also plans its changing dependency. A applies
// the whole plan file, so the prune of the unchanged pin must not leave that
// dependency hidden behind the pinned-only view.
func TestPrune_GivenPinnedOnlyView_ShouldShowEveryChangeAppliedByA(t *testing.T) {
	const dependency = "aws_iam_role.dependency"
	change := func(address string) sdk.PlanChange {
		return sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionUpdate}
	}
	for _, tc := range []struct {
		name string
		kept []string
	}{
		{"every pin pruned", nil},
		{"one pin left", []string{"aws_s3_bucket.logs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pins := append([]string{prunedPin}, tc.kept...)
			before := &sdk.PlanSummary{}
			for _, pin := range pins {
				before.Changes = append(before.Changes, change(pin))
			}
			app, msgs := newReviewedPlanApp(t, pins, before)
			deliver(&app, msgs...)
			for _, key := range []tea.KeyType{tea.KeyCtrlP, tea.KeyCtrlR} {
				model, _ := app.Update(tea.KeyMsg{Type: key})
				app = model.(App)
			}
			after := &sdk.PlanSummary{Changes: []sdk.PlanChange{change(dependency)}}
			for _, pin := range tc.kept {
				after.Changes = append(after.Changes, change(pin))
			}

			model, cmd := app.Update(tfuiplan.PlanResultMsg{Summary: after})
			app = model.(App)
			deliver(&app, flatten(cmd)...)

			if app.holder.current.Pins.Contains(prunedPin) {
				t.Fatalf("setup: the replan kept the pin it does not change: %v", app.holder.current.Pins)
			}
			view := app.ActivePlugin().View(120, 40)
			for _, c := range after.Changes {
				if !strings.Contains(view, c.Resource.Address) {
					t.Errorf("%s is hidden, and A would apply it:\n%s", c.Resource.Address, view)
				}
			}
			press(t, &app, 'A')
		})
	}
}

// The pinned-only view reopened after a prune hides what the plan changes beyond
// the pins left; the plan stays current, so A must show that before applying it.
func TestApplyRequestMsg_GivenPinnedOnlyViewReopenedAfterPrune_ShouldShowHiddenChangeThenApplyTheReviewedPlanFile(t *testing.T) {
	const dependency = "aws_iam_role.dependency"
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: dependency}, Action: sdk.ActionUpdate},
	}}
	app, msgs := newReviewedPlanApp(t, []string{"aws_s3_bucket.logs", prunedPin}, summary)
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

// A filter kept with Esc hides a deletion the saved plan makes. The plan stays
// current after a prune, so A must show the deletion before applying it.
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
		{"action filter after a prune", []string{"aws_s3_bucket.logs", prunedPin}, "/~"},
		{"address filter after a prune", []string{"aws_s3_bucket.logs", prunedPin}, "/bucket"},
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

func TestGoHome_GivenThePlanCompletesAfterLeaving_ShouldReopenItWithThePinsItChanges(t *testing.T) {
	const kept = "aws_s3_bucket.logs"
	for _, tc := range []struct {
		name string
		pins []string
		want sdk.Pins
	}{
		{"every pin pruned", []string{prunedPin}, nil},
		{"one pin left", []string{kept, prunedPin}, sdk.Pins{kept}},
		{"nothing to prune", []string{kept}, sdk.Pins{kept}},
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
			if got := app.holder.current.Pins; !slices.Equal(got, tc.want) {
				t.Errorf("pins = %v, want %v", got, tc.want)
			}
		})
	}
}

// newFullyPrunedPlanApp returns the App on a reviewed plan whose completion
// unpinned every pin.
func newFullyPrunedPlanApp(t *testing.T) App {
	t.Helper()
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}}}
	app, msgs := newReviewedPlanApp(t, []string{prunedPin}, summary)
	deliver(&app, msgs...)
	if app.holder.current.Pins.HasAny() {
		t.Fatalf("setup: pins survived the plan: %v", app.holder.current.Pins)
	}
	return app
}

func reopenPlanFromHome(t *testing.T, app *App) {
	t.Helper()
	deliver(app, sdk.DeactivateMsg{})
	if app.ActivePlugin() != nil {
		t.Fatalf("setup: active plugin = %q, want home", app.ActivePlugin().ID())
	}
	model, _ := app.Update(sdk.NavigateMsg{PluginID: "plan"})
	*app = model.(App)
}

// newPrunedPlanApp returns the App on a reviewed plan whose completion unpinned
// an address it does not change, with that completion.
func newPrunedPlanApp(t *testing.T) (App, sdk.PlanCompletedEvent) {
	t.Helper()
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionUpdate}}}
	app, msgs := newReviewedPlanApp(t, []string{"aws_s3_bucket.logs", prunedPin}, summary)
	completion, _ := splitCompletion(t, msgs)
	deliver(&app, msgs...)
	if app.holder.current.Pins.Contains(prunedPin) {
		t.Fatalf("setup: the plan kept the pin it does not change: %v", app.holder.current.Pins)
	}
	if completion.PlanFile == "" {
		t.Fatal("setup: the plan has no plan file")
	}
	return app, completion
}
