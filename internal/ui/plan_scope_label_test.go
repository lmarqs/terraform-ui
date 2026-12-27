package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

const cleanPlanJSON = `{"format_version": "1.0", "terraform_version": "1.5.0", "planned_values": {}, "resource_changes": []}`

// planScreen opens Plan with the root -target pin on svc, then refreshes it, and
// returns both screens.
func planScreen(t *testing.T, dir string, svc sdk.Service) (opened, refreshed string) {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := NewApp(config.Config{Dir: dir, PreloadedData: true, Pins: []string{"null_resource.a"}}, svc, registry, nil)
	drainPolicyAppCommand(&app, app.Init())
	model, cmd := app.Update(sdk.NavigateMsg{PluginID: "plan"})
	app = model.(App)
	drainPolicyAppCommand(&app, cmd)
	opened = app.ActivePlugin().View(120, 40)
	model, cmd = app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	app = model.(App)
	drainPolicyAppCommand(&app, cmd)
	return opened, app.ActivePlugin().View(120, 40)
}

// A plan loaded with -plan ignores the targets of the run that asked for it, so
// only a plan terraform made for the targets may say it covers just them.
func TestPlanScope_GivenRootTarget_ShouldNameTheTargetsOnlyWhenTheyMadeThePlan(t *testing.T) {
	const upToDate, targetedClean = "Infrastructure is up-to-date", "No changes to the targeted resources"
	seedFile := func(t *testing.T, cache *terraform.ServiceCache, doc string) error {
		path := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			return err
		}
		return cache.SeedPlan(path, nil)
	}
	seedStdin := func(_ *testing.T, cache *terraform.ServiceCache, doc string) error {
		return cache.SeedPlan("", []byte(doc))
	}
	live := func(t *testing.T, dir, doc string, cache *terraform.ServiceCache) sdk.Service {
		return tfexec.NewExecService(dir, fakeTerraform(t, doc), cache)
	}
	recording := func(_ *testing.T, dir, _ string, cache *terraform.ServiceCache) sdk.Service {
		return terraform.NewMacroService("terraform", cache, dir)
	}
	for _, tc := range []struct {
		name   string
		svc    func(t *testing.T, dir, doc string, cache *terraform.ServiceCache) sdk.Service
		seed   func(t *testing.T, cache *terraform.ServiceCache, doc string) error
		doc    string
		want   string
		absent string
	}{
		{"live, plan file", live, seedFile, rereadPlanJSON, "1 to add", "[targeted]"},
		{"live, plan from stdin", live, seedStdin, rereadPlanJSON, "1 to add", "[targeted]"},
		{"live, clean plan file", live, seedFile, cleanPlanJSON, upToDate, targetedClean},
		{"recording, plan file", recording, seedFile, rereadPlanJSON, "1 to add", "[targeted]"},
		{"recording, clean plan file", recording, seedFile, cleanPlanJSON, upToDate, targetedClean},
		{"live, terraform run", live, nil, rereadPlanJSON, "[targeted]", upToDate},
		{"live, clean terraform run", live, nil, cleanPlanJSON, targetedClean, upToDate},
		{"recording, no plan loaded", recording, nil, "", targetedClean, upToDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := terraform.NewServiceCache()
			if tc.seed != nil {
				if err := tc.seed(t, cache, tc.doc); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()

			opened, refreshed := planScreen(t, dir, tc.svc(t, dir, tc.doc, cache))

			if !strings.Contains(opened, tc.want) || strings.Contains(opened, tc.absent) {
				t.Errorf("opened Plan: want %q and not %q:\n%s", tc.want, tc.absent, opened)
			}
			// A clean targeted run unpins its target, so its refresh covers everything.
			if tc.seed != nil && (!strings.Contains(refreshed, tc.want) || strings.Contains(refreshed, tc.absent)) {
				t.Errorf("refreshed Plan: want %q and not %q:\n%s", tc.want, tc.absent, refreshed)
			}
		})
	}
}

// fakeTerraform writes a terraform stand-in whose plan always yields doc.
func fakeTerraform(t *testing.T, doc string) string {
	t.Helper()
	dir := t.TempDir()
	planPath := filepath.Join(dir, "show.json")
	if err := os.WriteFile(planPath, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`#!/bin/sh
case "$1" in
version) echo '{"terraform_version": "1.5.0"}' ;;
workspace) echo default ;;
show) cat '%s' ;;
esac
`, planPath)
	binary := filepath.Join(dir, "terraform")
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}
