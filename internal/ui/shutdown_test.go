package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/phantom"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// Plan makes its own plan, and Phantom asks the App for one.
func TestShutdown_WhileAPlanRuns_ShouldRemoveItsFolder(t *testing.T) {
	for id, factory := range map[string]func(sdk.Service) sdk.Plugin{"plan": tfuiplan.New, "phantom": phantom.New} {
		t.Run(id, func(t *testing.T) {
			var app App
			var before, after error
			svc := &sdktest.MockService{}
			svc.PlanFn = func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
				_, before = os.Stat(filepath.Dir(opts.PlanFile))
				app.Shutdown()
				_, after = os.Stat(filepath.Dir(opts.PlanFile))
				return &sdk.PlanSummary{}, nil
			}
			registry := plugin.NewRegistry()
			registry.RegisterFactory(id, factory, plugin.PluginMeta{})
			registry.Build(svc, nil)
			app = NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
			begin(app)

			_, cmd := app.Update(sdk.NavigateMsg{PluginID: id})
			flatten(cmd)

			if len(svc.PlanCalls) != 1 || before != nil || !os.IsNotExist(after) {
				t.Errorf("%d plans; the folder before Shutdown: %v, after: %v; want one plan, whose folder is removed",
					len(svc.PlanCalls), before, after)
			}
		})
	}
}
