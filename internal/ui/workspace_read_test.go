package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// newStartingApp returns a full TUI whose terraform has not answered yet.
func newStartingApp(t *testing.T, run memberRun) (m *memberApp, answer func(workspace string, err error)) {
	t.Helper()
	m = newMemberApp(t, run)
	m.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.app.Init()
	return m, func(workspace string, err error) {
		m.send(workspaceLoadedMsg{read: m.app.holder.reading, workspace: sdk.NewWorkspace(workspace), err: err})
	}
}

func TestKeys_GivenTheWorkspaceIsNotKnownYet_ShouldActInItsContextOnceItIs(t *testing.T) {
	m, answer := newStartingApp(t, memberRun{cfg: config.Config{Chdir: "good"}, loads: true, files: map[string]string{
		"tfui.hcl": "member \"good\" {}\n", "good/tfui.hcl": goodWithStaging,
	}})

	m.press("p")

	if len(m.svc.PlanCalls) != 0 || m.app.nav.Active() != nil {
		t.Fatalf("%d plans started before the workspace was known", len(m.svc.PlanCalls))
	}
	assertFitsShowing(t, m, "Reading the selected workspace")
	answer("staging", nil)
	if len(m.svc.PlanCalls) != 1 || activeID(m.app) != "plan" {
		t.Fatalf("%d plans on %s, want the held key to open one", len(m.svc.PlanCalls), activeID(m.app))
	}
	if got := strings.Join(m.svc.PlanCalls[0].VarFiles, " "); got != "good.tfvars staging.tfvars" {
		t.Errorf("planned with %q, want the settings of staging", got)
	}
}

func TestKeys_GivenTheWorkspaceIsNotKnownYet_ShouldStillQuitOnCtrlC(t *testing.T) {
	m, _ := newStartingApp(t, memberRun{noRoot: true})

	if _, cmd := m.app.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
		t.Error("ctrl+c did not quit")
	}
}

// The verb's first view can be a question, which a key pressed before it must not answer.
func TestStandalone_GivenAKeyPressedBeforeTheWorkspaceIsKnown_ShouldDropIt(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "plan")
	d.app.standalone.Activate = activatePlan
	loaded := workspaceLoaded(d.app, "staging")

	for _, key := range "spy" {
		d.drain(d.key(key))
	}
	if d.app.nav.Active() != nil || len(svc.PlanCalls) != 0 {
		t.Errorf("a key opened %s with %d plans", activeID(d.app), len(svc.PlanCalls))
	}
	d.drain(d.send(loaded))

	d.expect(t, "plan")
	if len(svc.PlanCalls) != 1 || d.app.input.isOpen() {
		t.Errorf("%d plans, prompt open: %t; want only the verb's plan", len(svc.PlanCalls), d.app.input.isOpen())
	}
}

func pickApp(t *testing.T, member string) *memberApp {
	t.Helper()
	m := newMemberApp(t, memberRun{files: map[string]string{
		"tfui.hcl": "member \"good\" {}\nmember \"other\" {}\n", "good/tfui.hcl": member,
	}})
	m.begin()
	return m
}

func TestMemberPick_GivenAnUnknownWorkspace_ShouldRefuseOnlyAMemberWhoseSettingsDependOnIt(t *testing.T) {
	for name, tc := range map[string]struct {
		member  string
		refused bool
	}{
		"workspace blocks":    {goodWithStaging, true},
		"no workspace blocks": {"var_file \"good.tfvars\" {}\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			m := pickApp(t, tc.member)
			before := m.app.holder.current
			m.svc.WorkspaceFn = func(context.Context) (string, error) { return "", errors.New("no backend") }

			m.enter()

			if !tc.refused {
				if got := m.app.holder.current; got.Chdir != "good" || got.Workspace != sdk.WorkspaceDefault || m.varFiles() != "good.tfvars" {
					t.Errorf("Context = %+v, want good on default", got)
				}
				return
			}
			if m.app.holder.current != before || activeID(m.app) != "chdir" || m.app.holder.reading != nil {
				t.Errorf("Context = %+v on %s, want the list and the Context before", m.app.holder.current, activeID(m.app))
			}
			if !strings.Contains(m.app.commandError, "depend on the workspace: no backend") {
				t.Errorf("error = %q", m.app.commandError)
			}
		})
	}
}

func TestMemberPick_GivenAnotherPickBeforeTheWorkspaceIsKnown_ShouldSwitchOnlyToTheLast(t *testing.T) {
	m := pickApp(t, goodWithStaging)
	changes := m.counter.changes
	pick := func(member sdk.Chdir) tea.Cmd {
		model, cmd := m.app.Update(sdk.ContextSwitchRequestMsg{Chdir: member, Closes: "chdir"})
		m.app = model.(App)
		return cmd
	}
	first, second := pick("good"), pick("other")
	if again := pick("other"); again != nil {
		t.Error("the same pick asks terraform twice")
	}

	drainPolicyAppCommand(&m.app, second)
	drainPolicyAppCommand(&m.app, first)

	if got := m.app.holder.current.Chdir; got != "other" || m.counter.changes != changes+1 {
		t.Errorf("Context in %s after %d changes, want one change to other", got, m.counter.changes-changes)
	}
}

func TestStartup_GivenAnUnknownWorkspace_ShouldEndWhenTheSettingsDependOnIt(t *testing.T) {
	files := map[string]string{"tfui.hcl": "member \"good\" {}\n", "good/tfui.hcl": goodWithStaging}
	for name, tc := range map[string]struct {
		cfg  config.Config
		ends bool
	}{
		"-chdir":      {config.Config{Chdir: "good"}, true},
		"lone member": {config.Config{}, true},
		"seeded data": {config.Config{Chdir: "good", PreloadedData: true}, false},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{cfg: tc.cfg, files: files})
			m.svc.WorkspaceFn = func(context.Context) (string, error) { return "", errors.New("no backend") }

			m.begin()

			err := m.app.ConfigError()
			if ended := err != nil && strings.Contains(err.Error(), "depend on the workspace: no backend"); ended != tc.ends {
				t.Errorf("ConfigError() = %v, want one: %t", err, tc.ends)
			}
		})
	}
}

// The two startup messages arrive in either order.
func TestStartup_GivenTargets_ShouldKeepThemForThePickInAnyOrder(t *testing.T) {
	for _, openFirst := range []bool{true, false} {
		m, answer := newStartingApp(t, memberRun{cfg: config.Config{Pins: []string{"aws_instance.web"}}, files: map[string]string{
			"tfui.hcl": "member \"good\" {}\nmember \"other\" {}\n",
		}})
		if openFirst {
			m.send(openContextOnStartupMsg{})
			answer("staging", nil)
		} else {
			answer("staging", nil)
			m.send(openContextOnStartupMsg{})
		}

		m.enter()

		if got := m.app.holder.current; got.Chdir != "good" || !slices.Equal(got.Pins, sdk.Pins{"aws_instance.web"}) {
			t.Errorf("open first %t: Context = %+v, want good with its pin", openFirst, got)
		}
	}
}
