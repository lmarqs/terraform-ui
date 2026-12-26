package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/riskassess"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// flatten runs cmd and the Cmds it batches, in order, and returns every message.
func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var msgs []tea.Msg
	for _, sub := range batch {
		msgs = append(msgs, flatten(sub)...)
	}
	return msgs
}

// A plan that no longer contains a pinned address makes the App unpin it when
// the plan's completion arrives, while the host may still assess that plan. The
// unpin must apply (#130: a pending assessment holds no lock), and the Context
// change it causes is the plan's own: Plan stays current and keeps the
// assessment, whether that arrives before or after the completion.
func TestPinToggle_GivenPlanCompletedWithoutPinnedAddressWhileAssessmentPending_ShouldUnpinAndKeepTheAssessment(t *testing.T) {
	for _, tc := range []struct {
		name          string
		assessedFirst bool
	}{
		{"assessment after completion", false},
		{"assessment before completion", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const stale = "aws_db_instance.database"
			svc := newMockService("default", nil)
			registry := plugin.NewRegistry()
			registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
			registry.Build(svc, nil)
			app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
			app.Init()
			drainPolicyAppCommand(&app, func() tea.Msg { return sdk.PinToggleRequestMsg{Addresses: []string{stale}} })
			if !app.holder.current.Pins.HasAny() {
				t.Fatal("setup: pin was not applied")
			}
			model, _ := app.Update(sdk.NavigateMsg{PluginID: "plan"})
			app = model.(App)
			plan := app.ActivePlugin().(*tfuiplan.Plugin)
			if !plan.Busy() {
				t.Fatal("setup: Plan is not running its plan")
			}

			// The plan completes without the pinned address. Plan requests its
			// assessment during this Update; running the returned Cmds computes the
			// result, which the test holds undelivered so the assessment stays pending.
			reviewed := reviewedRiskSummary()
			reviewed.Changes = []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}}}
			model, cmd := app.Update(tfuiplan.PlanResultMsg{Summary: reviewed})
			app = model.(App)
			var late *riskassess.Result
			var completion *sdk.PlanCompletedEvent
			for _, msg := range flatten(cmd) {
				switch msg := msg.(type) {
				case riskassess.Result:
					late = &msg
				case sdk.PlanCompletedEvent:
					completion = &msg
				}
			}
			if late == nil || completion == nil {
				t.Fatalf("plan completion produced result=%v completion=%v, want both", late, completion)
			}
			if plan.Ready() {
				t.Fatal("setup: Plan is ready, want its assessment pending")
			}
			if !app.risk.Current(*late) {
				t.Fatal("setup: the assessment is already dropped")
			}

			if tc.assessedFirst {
				model, next := app.Update(*late)
				app = model.(App)
				drainPolicyAppCommand(&app, next)
				if !plan.Ready() || plan.Assessment() == nil {
					t.Fatalf("setup: Plan Ready=%v Assessment=%v, want the assessment held", plan.Ready(), plan.Assessment())
				}
			}
			held := plan.Assessment()

			model, next := app.Update(*completion)
			app = model.(App)
			drainPolicyAppCommand(&app, next)

			if app.commandError != "" {
				t.Fatalf("unpin was refused while the assessment was pending: %q", app.commandError)
			}
			if app.holder.current.Pins.HasAny() {
				t.Fatalf("stale pin survived the plan: %v", app.holder.current.Pins)
			}
			if plan.Busy() || plan.Ready() != tc.assessedFirst {
				t.Fatalf("Plan Busy=%v Ready=%v after the unpin, want idle and ready=%v", plan.Busy(), plan.Ready(), tc.assessedFirst)
			}
			if !app.risk.Current(*late) {
				t.Fatal("the plan's own unpin dropped its assessment")
			}
			if plan.Assessment() != held {
				t.Fatalf("the unpin changed the held assessment: %+v, want %+v", plan.Assessment(), held)
			}

			if !tc.assessedFirst {
				model, next = app.Update(*late)
				app = model.(App)
				drainPolicyAppCommand(&app, next)
			}
			if plan.Assessment() == nil || !plan.Ready() {
				t.Fatalf("Plan Assessment=%v Ready=%v, want the plan's assessment", plan.Assessment(), plan.Ready())
			}
			// A stale Plan replans on its next activation.
			plan.Activate(tfuiplan.Input{})
			if plan.Busy() {
				t.Fatal("Plan is stale after its own unpin: activation replanned")
			}
		})
	}
}
