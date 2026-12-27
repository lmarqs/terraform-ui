package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/phantom"
)

// Esc while a plugin loads its assessment goes home and cancels that plugin's
// own request: its Cmd, run afterwards, finds its context done and reports a
// cancellation, whether the host would plan or only evaluate policy. A
// request that would plan reports context.Canceled and never calls Plan.
func TestEsc_GivenPendingAssessment_ShouldGoHomeAndCancelTheRequest(t *testing.T) {
	for _, tc := range []struct {
		pluginID string
		retained bool
		hostPlan bool
	}{
		{"risk", false, true},
		{"risk", true, false},
		{"blastradius", false, true},
		{"blastradius", true, false},
	} {
		name := tc.pluginID + " retained=" + map[bool]string{true: "yes", false: "no"}[tc.retained]
		t.Run(name, func(t *testing.T) {
			app, request := newPendingAssessmentAppWithRequest(t, tc.pluginID, tc.retained)

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
			app = model.(App)
			drainPolicyAppCommand(&app, cmd)

			if app.ActivePlugin() != nil {
				t.Fatalf("Esc while loading left %s active, want home", app.ActivePlugin().ID())
			}
			event := riskResult(t, request).Event
			if tc.hostPlan {
				if !errors.Is(event.Err, context.Canceled) {
					t.Fatalf("request ran after Esc with Err %v, want context.Canceled", event.Err)
				}
				if calls := app.svc.(*sdktest.MockService).PlanCalls; len(calls) != 0 {
					t.Fatalf("Esc left %d Plan calls, want none", len(calls))
				}
				return
			}
			if event.Assessment.Status != sdk.AssessmentCancelled || event.Assessment.ErrorCode != sdk.ErrorCancelled {
				t.Fatalf("request ran after Esc and produced %+v, want a cancelled assessment", event)
			}
		})
	}
}

// Phantom is already idle when the App handles the deactivation its Esc queued,
// and the host's terraform plan must be cancelled all the same.
func TestEsc_GivenPhantomsHostPlanRunning_ShouldGoHomeAndCancelThePlan(t *testing.T) {
	svc, started := blockingPlanService()
	blockingPlan := svc.PlanFn
	svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		ctx, cancel := context.WithCancel(ctx)
		// Unblocks the plan when the test ends without Esc having cancelled it.
		context.AfterFunc(t.Context(), cancel)
		return blockingPlan(ctx, opts)
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("phantom", phantom.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	begin(app)
	model, cmd := app.Update(sdk.NavigateMsg{PluginID: "phantom"})
	app = model.(App)
	opened := app.ActivePlugin().(*phantom.Plugin)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		flatten(cmd)
	}()
	t.Cleanup(func() {
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("Phantom's command did not return")
		}
	})
	var planCtx context.Context
	select {
	case planCtx = <-started:
	case <-finished:
		t.Fatal("Phantom finished without starting its host plan")
	case <-time.After(5 * time.Second):
		t.Fatal("Phantom did not start its host plan")
	}
	if !opened.Busy() {
		t.Fatal("setup: Phantom is not waiting for its host plan")
	}

	model, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = model.(App)
	drainPolicyAppCommand(&app, cmd)

	if app.ActivePlugin() != nil {
		t.Fatalf("Esc while loading left %s active, want home", app.ActivePlugin().ID())
	}
	select {
	case <-planCtx.Done():
	case <-time.After(5 * time.Second):
		t.Error("Esc left Phantom's terraform plan running")
	}
}
