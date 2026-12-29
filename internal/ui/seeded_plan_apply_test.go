package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// newLoadedPlanApp opens Plan on a plan loaded from the file at path, as a live
// service serves it.
func newLoadedPlanApp(t *testing.T) (app App, svc *sdktest.MockService, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, []byte(rereadPlanJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc = &sdktest.MockService{PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		plan, _, err := cache.SeededPlan(opts.Reread)
		return plan, err
	}}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&app, app.Init())
	deliver(&app, tea.WindowSizeMsg{Width: 120, Height: 40}, sdk.NavigateMsg{PluginID: "plan"})
	if view := ansi.Strip(app.View()); !strings.Contains(view, "null_resource.a") {
		t.Fatalf("setup: Plan does not show the loaded plan:\n%s", view)
	}
	return app, svc, path
}

func TestApplyKey_GivenALoadedPlan_ShouldApplyItsFileAfterAnyReplan(t *testing.T) {
	for name, tc := range map[string]struct {
		before []tea.Msg
		keys   string
	}{
		"as loaded":         {nil, "ay"},
		"without asking":    {nil, "A"},
		"after ctrl+r":      {[]tea.Msg{tea.KeyMsg{Type: tea.KeyCtrlR}}, "ay"},
		"after pin toggle":  {[]tea.Msg{sdk.PinToggleRequestMsg{Addresses: []string{"null_resource.a"}}}, "aay"},
		"after invalidated": {[]tea.Msg{sdk.PlanInvalidatedEvent{}}, "aay"},
	} {
		t.Run(name, func(t *testing.T) {
			app, svc, path := newLoadedPlanApp(t)
			deliver(&app, tc.before...)

			for _, key := range tc.keys {
				deliver(&app, runeKey(key))
			}

			if len(svc.ApplyCalls) != 1 || svc.ApplyCalls[0].PlanFile != path {
				t.Errorf("applies = %+v, want %q once\n%s", svc.ApplyCalls, path, ansi.Strip(app.View()))
			}
		})
	}
}
