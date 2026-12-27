package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

var seededPlanSources = map[string]func(t *testing.T) *terraform.ServiceCache{
	"file": func(t *testing.T) *terraform.ServiceCache {
		t.Helper()
		path := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(path, []byte(rereadPlanJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		cache := terraform.NewServiceCache()
		if err := cache.SeedPlan(path, nil); err != nil {
			t.Fatal(err)
		}
		return cache
	},
	"stdin": func(t *testing.T) *terraform.ServiceCache {
		t.Helper()
		cache := terraform.NewServiceCache()
		if err := cache.SeedPlan("", []byte(rereadPlanJSON)); err != nil {
			t.Fatal(err)
		}
		return cache
	},
}

// newSeededPlanApp opens Plan on svc and runs it to the seeded plan.
func newSeededPlanApp(t *testing.T, svc sdk.Service) App {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&app, app.Init())
	deliver(&app, tea.WindowSizeMsg{Width: 120, Height: 40}, sdk.NavigateMsg{PluginID: "plan"})
	if view := ansi.Strip(app.View()); !strings.Contains(view, "null_resource.a") {
		t.Fatalf("setup: Plan does not show the seeded plan:\n%s", view)
	}
	return app
}

func TestApplyKey_GivenASeededPlanOnALiveRun_ShouldStayOnPlanAndSayWhy(t *testing.T) {
	const refusal = "Nothing applied: a JSON plan cannot be applied"
	befores := map[string][]tea.Msg{
		"as loaded":         nil,
		"after pin toggle":  {sdk.PinToggleRequestMsg{Addresses: []string{"null_resource.a"}}},
		"after invalidated": {sdk.PlanInvalidatedEvent{}},
		"after ctrl+r":      {tea.KeyMsg{Type: tea.KeyCtrlR}},
	}
	for source, seed := range seededPlanSources {
		for name, before := range befores {
			for _, key := range []rune{'a', 'A'} {
				t.Run(source+" "+name+" "+string(key), func(t *testing.T) {
					// The binary does not exist: any terraform run would fail.
					app := newSeededPlanApp(t, tfexec.NewExecService(t.TempDir(), "/nonexistent/terraform", seed(t)))
					deliver(&app, before...)

					deliver(&app, runeKey(key))

					view := ansi.Strip(app.View())
					if got := app.ActivePlugin().ID(); got != "plan" {
						t.Fatalf("active plugin = %q, want plan:\n%s", got, view)
					}
					if !strings.Contains(view, refusal) {
						t.Errorf("view lacks %q:\n%s", refusal, view)
					}
				})
			}
		}
	}
}

func TestApplyKey_GivenASeededPlanOnARecordingRun_ShouldRecordTheApply(t *testing.T) {
	for source, seed := range seededPlanSources {
		t.Run(source, func(t *testing.T) {
			svc := terraform.NewMacroService("", seed(t), "")
			app := newSeededPlanApp(t, svc)

			deliver(&app, runeKey('a'), runeKey('y'))

			applies := 0
			for _, c := range svc.Commands() {
				if c.Verb == "apply" {
					applies++
				}
			}
			if applies != 1 {
				t.Errorf("recorded %d applies, want 1: %+v\n%s", applies, svc.Commands(), ansi.Strip(app.View()))
			}
		})
	}
}
