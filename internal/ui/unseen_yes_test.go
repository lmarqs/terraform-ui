package ui

import (
	"strings"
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

func TestTextPrompt_GivenNoTerminalSizeYet_ShouldTakeAYAsText(t *testing.T) {
	s := newAskingApp(t, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(sdk.RequestInputMsg{Request: sdk.InputText("Name:", "", func(string) tea.Cmd { return nil })})
	s.press("yY")
	if s.app.input.answer != "yY" {
		t.Errorf("answer = %q, want the typed yY", s.app.input.answer)
	}
	s.send(keyPress("esc"))

	s.press(":y")
	if s.app.commandInput != "y" {
		t.Errorf("command = %q, want the typed y", s.app.commandInput)
	}
	s.send(keyPress("esc"))

	s.send(sdk.NavigateMsg{PluginID: "state"})
	s.press("/y")
	s.send(smallScreen)
	if screen := s.screen(); !strings.Contains(screen, "/ y█") {
		t.Errorf("the filter lacks the typed y:\n%s", screen)
	}
}
