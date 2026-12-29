package ui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func update(t *testing.T, app App, msg any) App {
	t.Helper()
	model, _ := app.Update(msg)
	return model.(App)
}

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

// startupCases are the ways a session starts in "good" or, with several members, at the root.
var startupCases = map[string]struct {
	run  memberRun
	dir  string // where terraform names the workspace
	view string
}{
	"-chdir":          {memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood}, "good", "home"},
	"lone member":     {memberRun{files: map[string]string{"tfui.hcl": "member \"good\" {}\n", "good/tfui.hcl": goodWithStaging}}, "good", "home"},
	"several members": {memberRun{files: threeMembersGood}, "", "chdir"},
	"no tfui.hcl":     {memberRun{noRoot: true}, "", "home"},
	"seeded data":     {memberRun{cfg: config.Config{PreloadedData: true}, files: threeMembersGood}, "", "home"},
	"verb": {memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true,
		standalone: &StandaloneConfig{PluginID: "plan", Activate: activatePlan}}, "good", "plan"},
}

var threeMembersGood = map[string]string{
	"tfui.hcl": "member \"good\" {}\nmember \"other\" {}\n", "good/tfui.hcl": goodWithStaging,
}

const everyKey = "spwCiq:jk\ry"

// assertReading checks that no key acts and that the bottom bar says why.
func assertReading(t *testing.T, m *memberApp) {
	t.Helper()
	before, view, calls := m.app.holder.current, activeID(m.app), m.terraformCalls()
	m.press(everyKey)
	m.enter()
	m.send(tea.KeyMsg{Type: tea.KeyEsc})
	if m.app.holder.current != before || activeID(m.app) != view || m.terraformCalls() != calls || m.app.commandMode {
		t.Errorf("a key acted: on %s, want %s", activeID(m.app), view)
	}
	assertFitsShowing(t, m, "Reading the selected workspace")
	if strings.Contains(m.app.View(), "Press a key") {
		t.Error("Home asks for a key that does nothing")
	}
	if _, cmd := m.app.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); !quits(cmd) {
		t.Error("ctrl+c did not quit")
	}
}

func TestStartup_GivenKeysBeforeTheWorkspaceIsKnown_ShouldIgnoreThemAndLookItUpOnce(t *testing.T) {
	for name, tc := range startupCases {
		t.Run(name, func(t *testing.T) {
			m, answer := newStartingApp(t, tc.run)
			if want := filepath.Join(m.dir, tc.dir); m.app.holder.reading.place.Dir != want {
				t.Fatalf("terraform is asked in %s, want %s", m.app.holder.reading.place.Dir, want)
			}

			assertReading(t, m)
			answer("staging", nil)

			if m.app.holder.reading != nil {
				t.Errorf("terraform is asked again, in %s", m.app.holder.reading.place.Dir)
			}
			if got := m.app.holder.current; got.WorkingDir != filepath.Join(m.dir, tc.dir) || got.Workspace != "staging" {
				t.Errorf("Context = %+v, want %q on staging", got, tc.dir)
			}
			if got := activeID(m.app); got != tc.view {
				t.Errorf("on %q, want %q", got, tc.view)
			}
			if tc.dir == "good" && m.varFiles() != "good.tfvars staging.tfvars" {
				t.Errorf("var-files = %q, want those of staging", m.varFiles())
			}
			if want := len(m.svc.PlanCalls); tc.view == "plan" && want != 1 || tc.view != "plan" && want != 0 {
				t.Errorf("%d plans, want only the verb's", want)
			}
		})
	}
}

func TestStartup_GivenAKeyAfterTheWorkspaceIsKnown_ShouldPlanInTheMember(t *testing.T) {
	m, answer := newStartingApp(t, memberRun{loads: true, files: startupCases["lone member"].run.files})
	log := logSettings(m.svc)
	answer("staging", nil)

	m.press("p")

	if len(log.settings) != 1 || strings.Join(log.settings[0].VarFiles, " ") != "good.tfvars staging.tfvars" {
		t.Errorf("plans = %+v, want one with the settings of staging", log.settings)
	}
}

// refusingService is a service that can refuse to start terraform, as ExecService can.
type refusingService struct {
	sdk.Service
	refusal error
}

func (s *refusingService) RefuseTerraform(err error) { s.refusal = err }

func TestStartup_GivenAnUnknownWorkspace_ShouldEndUnlessThereIsDataToRead(t *testing.T) {
	for name, tc := range startupCases {
		for _, canRefuse := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				m := newMemberApp(t, tc.run)
				service := &refusingService{Service: m.app.start.svc}
				if canRefuse {
					m.app.start.svc = service
				}
				m.app.Init()

				model, cmd := m.app.Update(workspaceLoadedMsg{read: m.app.holder.reading, workspace: sdk.WorkspaceDefault, err: errors.New("no backend")})

				goesOn := name == "seeded data" && canRefuse
				if err := m.app.ConfigError(); (err == nil) != goesOn || quits(cmd) == goesOn {
					t.Fatalf("ConfigError() = %v, want the session to go on: %t", err, goesOn)
				}
				if goesOn && (service.refusal == nil || !strings.Contains(service.refusal.Error(), "no backend") || activeID(model.(App)) != "home") {
					t.Errorf("terraform is refused with %v on %q", service.refusal, activeID(model.(App)))
				}
			})
		}
	}
}

func pickApp(t *testing.T) *memberApp {
	t.Helper()
	m := newMemberApp(t, memberRun{files: threeMembersGood})
	m.begin()
	return m
}

func (m *memberApp) update(msg tea.Msg) tea.Cmd {
	model, cmd := m.app.Update(msg)
	m.app = model.(App)
	return cmd
}

// A pick is three messages: the key, the request it makes and terraform's answer.
func TestMemberPick_GivenAKeyBetweenItsMessages_ShouldActOnWhatTheUserSees(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	t.Run("before the request, a key that leaves the picker takes the pick back", func(t *testing.T) {
		m := pickApp(t)
		before := m.app.holder.current
		request := m.update(enter)
		m.send(tea.KeyMsg{Type: tea.KeyEsc})
		drainPolicyAppCommand(&m.app, request)
		if m.app.holder.current != before || m.app.holder.reading != nil {
			t.Errorf("Context = %+v, want the one before", m.app.holder.current)
		}
	})
	t.Run("before the request, a key that moves the cursor keeps the pick", func(t *testing.T) {
		m := pickApp(t)
		request := m.update(enter)
		m.press("j")
		drainPolicyAppCommand(&m.app, request)
		if got := m.app.holder.current.Chdir; got != "good" {
			t.Errorf("in %s, want good", got)
		}
	})
	t.Run("before the answer, no key acts", func(t *testing.T) {
		m := pickApp(t)
		answer := m.update(m.update(enter)())
		assertReading(t, m)
		drainPolicyAppCommand(&m.app, answer)
		if got := m.app.holder.current.Chdir; got != "good" || activeID(m.app) != "home" {
			t.Errorf("in %s on %s, want good on home", got, activeID(m.app))
		}
	})
	t.Run("after the answer, a key acts in the member", func(t *testing.T) {
		m := pickApp(t)
		m.enter()
		m.press("s")
		if got := m.app.holder.current.Chdir; got != "good" || activeID(m.app) != "state" {
			t.Errorf("in %s on %s, want State in good", got, activeID(m.app))
		}
	})
}

func TestMemberPick_GivenTwoPicksBeforeTheWorkspaceIsKnown_ShouldSwitchOnlyToTheLast(t *testing.T) {
	for _, lastFirst := range []bool{true, false} {
		m := pickApp(t)
		changes := m.counter.changes
		answers := []tea.Cmd{
			m.update(sdk.ContextSwitchRequestMsg{Chdir: "good", Closes: "chdir"}),
			m.update(sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"}),
		}
		if lastFirst {
			slices.Reverse(answers)
		}

		for _, answer := range answers {
			drainPolicyAppCommand(&m.app, answer)
		}

		if got := m.app.holder.current.Chdir; got != "other" || m.counter.changes != changes+1 {
			t.Errorf("last first %t: in %s after %d changes, want one change to other", lastFirst, got, m.counter.changes-changes)
		}
	}
}

func TestMemberPick_GivenAnUnknownWorkspace_ShouldStayInThePicker(t *testing.T) {
	m := pickApp(t)
	before := m.app.holder.current
	m.svc.WorkspaceFn = func(context.Context) (string, error) { return "", errors.New("no backend") }

	m.enter()

	if m.app.holder.current != before || activeID(m.app) != "chdir" || m.app.holder.reading != nil {
		t.Errorf("Context = %+v on %s, want the list and the Context before", m.app.holder.current, activeID(m.app))
	}
	if !strings.Contains(m.app.commandError, "no backend") {
		t.Errorf("error = %q", m.app.commandError)
	}
}

// A request that comes while an earlier pick waits for terraform takes its place, also
// when the App refuses the request.
func TestMemberPick_GivenALaterRequestBeforeTheWorkspaceIsKnown_ShouldDropTheEarlierPick(t *testing.T) {
	broken := map[string]string{"tfui.hcl": threeMembersGood["tfui.hcl"], "good/tfui.hcl": goodWithStaging, "other/tfui.hcl": unterminated}
	for name, tc := range map[string]struct {
		files  map[string]string
		later  sdk.ContextSwitchRequestMsg
		before func(m *memberApp)
		want   sdk.Workspace // of the project directory, where the session stays
	}{
		"a member that does not load": {files: broken, later: sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"}, want: "default"},
		"refused while a view is busy": {files: threeMembersGood, later: sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"},
			before: func(m *memberApp) { m.counter.busy = true }, want: "default"},
		"a workspace that terraform selected": {files: threeMembersGood, want: "staging",
			later: sdk.ContextSwitchRequestMsg{Workspace: "staging", Selected: true}},
	} {
		for _, answerFirst := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				m := pickApp(t)
				for file, source := range tc.files {
					writePolicyFile(t, m.dir, file, source)
				}
				answer := m.update(sdk.ContextSwitchRequestMsg{Chdir: "good", Closes: "chdir"})
				if tc.before != nil {
					tc.before(m)
				}
				var result tea.Msg
				if answerFirst { // terraform answered, and its message is queued behind the request
					result = answer()
				}
				refusal := m.update(tc.later)
				if result == nil {
					result = answer()
				}
				drainPolicyAppCommand(&m.app, refusal)
				shown := m.app.commandError
				m.send(result)

				if got := m.app.holder.current; got.WorkingDir != m.dir || got.Workspace != tc.want || m.app.holder.reading != nil {
					t.Errorf("in %q on %s, want the project on %s; reading %v", got.WorkingDir, got.Workspace, tc.want, m.app.holder.reading)
				}
				if (shown == "") != tc.later.Selected || m.app.commandError != shown {
					t.Errorf("error = %q, then %q", shown, m.app.commandError)
				}
			})
		}
	}
}
