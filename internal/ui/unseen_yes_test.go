package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
)

func TestStandaloneQuestion_GivenNoTerminalSizeYet_ShouldTakeNoYes(t *testing.T) {
	for name, start := range map[string]func(*testing.T) *stateActionsApp{
		"one resource": func(t *testing.T) *stateActionsApp {
			return startStandaloneTaint(t, []string{wideAddress})
		},
		"several resources": func(t *testing.T) *stateActionsApp {
			return startStandaloneTaint(t, instances("terraform_data.web", 3))
		},
	} {
		for _, key := range []string{"y", "Y"} {
			t.Run(name+"/"+key, func(t *testing.T) {
				s := start(t)

				s.press(key)

				if len(s.passed) > 0 || !s.app.input.isOpen() {
					t.Fatalf("passed to terraform = %q and question open = %t, want it to wait", s.passed, s.app.input.isOpen())
				}
				s.resize(80, 2)
				assertRefusedAsTooSmall(t, s)
			})
		}
	}
}

func TestStandaloneQuestion_GivenNoTerminalSizeYet_ShouldTakeANo(t *testing.T) {
	s := startStandaloneTaint(t, []string{"terraform_data.web"})

	s.press("n")

	if s.app.input.isOpen() {
		t.Error("the question stays open")
	}
	assertPasses(t, s, nil)
}

func TestStandaloneApply_GivenNoTerminalSizeYet_ShouldTakeNoYes(t *testing.T) {
	s := &stateActionsApp{}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil, &StandaloneConfig{PluginID: "apply", Activate: func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiapply.Plugin).ApplyPlan("saved.tfplan", tfuiapply.Input{})
	}})
	drainPolicyAppCommand(&s.app, s.app.Init())
	status := s.app.ActivePlugin().(sdk.Statusable).Status
	if status() != tfuiapply.StatusConfirming {
		t.Fatalf("setup: status = %v, want the confirmation", status())
	}

	s.press("y")
	if status() != tfuiapply.StatusConfirming {
		t.Fatalf("status = %v after a y that nobody was asked for", status())
	}

	s.send(smallScreen)
	model, _ := s.app.Update(keyPress("y"))
	s.app = model.(App)
	if status() == tfuiapply.StatusConfirming {
		t.Error("y does not confirm once the question shows")
	}
}
