package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

const tooSmallScreen = "The terminal is too small for this question: make it larger"

func newAskingView(t *testing.T, standalone bool, id string, factory func(sdk.Service) sdk.Plugin, svc sdk.Service) *stateActionsApp {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory(id, factory, plugin.PluginMeta{})
	registry.Build(svc, nil)
	var run *StandaloneConfig
	if standalone {
		run = &StandaloneConfig{PluginID: id, Activate: func(sdk.Plugin) tea.Cmd { return nil }}
	}
	s := &stateActionsApp{app: NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil, run)}
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: id})
	p, _ := registry.ByID(id)
	s.app.nav.Start(p)
	return s
}

func openApplyConfirmation(t *testing.T, standalone bool, input tfuiapply.Input) *stateActionsApp {
	t.Helper()
	s := newAskingView(t, standalone, "apply", tfuiapply.New, &sdktest.MockService{})
	s.app.ActivePlugin().(*tfuiapply.Plugin).ApplyPlan("saved.tfplan", input)
	return s
}

func applyRuns(s *stateActionsApp) bool {
	return s.app.ActivePlugin().(*tfuiapply.Plugin).Status() == sdk.StatusLoading
}

var riskyPlan = tfuiapply.Input{
	Risk: "Overall risk: HIGH",
	Plan: &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "terraform_data.web"}, Action: sdk.ActionDelete}}},
}

// viewQuestions are the y/n questions that a view draws itself. Each takes rows rows of
// 80 cells at least.
var viewQuestions = []struct {
	name string
	open func(t *testing.T, standalone bool) *stateActionsApp
	want []string
	rows int
	done func(s *stateActionsApp) bool
}{
	{"apply of a reviewed plan", func(t *testing.T, standalone bool) *stateActionsApp {
		return openApplyConfirmation(t, standalone, riskyPlan)
	}, []string{"Are you sure you want to apply these changes?", "Plan: 1 to destroy", "[y]es / [n]o"}, 3, applyRuns},
	{"apply without a reviewed plan", func(t *testing.T, standalone bool) *stateActionsApp {
		return openApplyConfirmation(t, standalone, tfuiapply.Input{})
	}, []string{"Are you sure you want to apply these changes?", "This will modify your infrastructure.", "[y]es / [n]o"}, 3, applyRuns},
	{"delete a workspace", func(t *testing.T, standalone bool) *stateActionsApp {
		s := newAskingView(t, standalone, "workspace", tfuiworkspace.New, &sdktest.MockService{})
		stack := s.app.ActivePlugin().(sdk.Stackable).Stack()
		stack.Push(frames.NewConfirmFrame(`Delete workspace "`+strings.Repeat("w", 90)+`"?`, func() tea.Cmd { s.passed = append(s.passed, "deleted"); return nil }, nil))
		return s
	}, []string{`Delete workspace "` + strings.Repeat("w", 90) + `"? (y/n)`}, 2, func(s *stateActionsApp) bool { return len(s.passed) == 1 }},
	{"quit while terraform stops", func(t *testing.T, standalone bool) *stateActionsApp {
		s := newAskingView(t, standalone, "workspace", tfuiworkspace.New, &sdktest.MockService{})
		log := frames.NewStreamFrame("Planning", nil, func() {})
		s.app.ActivePlugin().(sdk.Stackable).Stack().Push(log)
		s.send(tea.KeyMsg{Type: tea.KeyCtrlC})
		s.send(tea.KeyMsg{Type: tea.KeyCtrlC})
		return s
	}, []string{"Terraform is still stopping. Quit tfui?", "and may leave infrastructure in a partial state. (y/n)"}, 3, func(s *stateActionsApp) bool { return s.app.quitting }},
}

func TestViewQuestion_GivenAnyHeight_ShouldShowWholeOrTakeNoYes(t *testing.T) {
	for _, q := range viewQuestions {
		forEachLayout(t, func(t *testing.T, standalone bool) {
			for height := 1; height <= 14; height++ {
				t.Run(fmt.Sprintf("%s/%d", q.name, height), func(t *testing.T) {
					s := q.open(t, standalone)
					s.resize(80, height)
					screen := strings.NewReplacer("│", "", "↵", "").Replace(s.screen())
					whole := true
					for _, part := range q.want {
						whole = whole && strings.Contains(squash(screen), squash(part))
					}
					if fits := height >= q.rows; whole != fits || strings.Contains(squash(screen), squash(tooSmallScreen)) == fits {
						t.Errorf("shown whole = %t, want %t, or else %q:\n%s", whole, fits, tooSmallScreen, s.screen())
					}
					s.start(keyPress("y"))
					if done := q.done(s); done != whole {
						t.Errorf("y acts = %t over\n%s", done, s.screen())
					}
				})
			}
		})
	}
}

func TestViewQuestion_GivenATerminalTooNarrow_ShouldTakeNoYesUntilItGrows(t *testing.T) {
	for _, q := range viewQuestions {
		forEachLayout(t, func(t *testing.T, standalone bool) {
			t.Run(q.name, func(t *testing.T) {
				s := q.open(t, standalone)
				s.resize(1, 3)
				s.start(keyPress("y"))
				if q.done(s) {
					t.Fatalf("y acts over\n%s", s.screen())
				}
				s.resize(80, 24)
				s.start(keyPress("y"))
				if !q.done(s) {
					t.Errorf("y does nothing over\n%s", s.screen())
				}
			})
		})
	}
}

func TestViewQuestion_GivenATerminalTooSmall_ShouldStillTakeANo(t *testing.T) {
	s := openApplyConfirmation(t, false, riskyPlan)
	s.resize(80, 2)

	s.start(keyPress("n"))

	if s.app.nav.Active() != nil && s.app.ActivePlugin().(*tfuiapply.Plugin).IsConfirming() {
		t.Errorf("the confirmation stays:\n%s", s.screen())
	}
}

func TestViewQuestion_GivenTheCommandBarOverIt_ShouldTypeAY(t *testing.T) {
	s := openApplyConfirmation(t, false, riskyPlan)
	s.resize(80, 2)

	s.press(":y")

	if s.app.commandInput != "y" {
		t.Errorf("command = %q, want the typed y", s.app.commandInput)
	}
}
