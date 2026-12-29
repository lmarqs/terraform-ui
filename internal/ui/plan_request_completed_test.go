package ui

import (
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/plugins/phantom"
)

// Plan frees its directory before it publishes PlanCompletedEvent, so Phantom
// can open in between and start a host plan that the event makes needless.
func TestPlanCompleted_GivenPhantomsHostPlanRunning_ShouldStopItAndPruneWithoutAnError(t *testing.T) {
	const stale = "aws_db_instance.database"
	svc, started := blockingPlanService()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("phantom", phantom.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	begin(app)
	app.holder.current = app.holder.current.WithPins(sdk.Pins{stale})
	model, cmd := app.Update(sdk.NavigateMsg{PluginID: "phantom"})
	app = model.(App)
	opened := app.ActivePlugin().(*phantom.Plugin)
	go flatten(cmd)
	planCtx := awaitTerraform(t, started)
	if opened.Status() != sdk.StatusLoading {
		t.Fatal("setup: Phantom is not waiting for its host plan")
	}

	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}}}}
	model, _ = app.Update(sdk.PlanCompletedEvent{Context: app.holder.current, Summary: summary})
	app = model.(App)

	select {
	case <-planCtx.Done():
	case <-time.After(5 * time.Second):
		t.Error("the completed plan left Phantom's own terraform plan running")
	}
	if app.commandError != "" {
		t.Errorf("commandError = %q; the user took no action, so the prune must not report one", app.commandError)
	}
}
