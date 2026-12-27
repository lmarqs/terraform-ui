package ui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/riskassess"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	tfuicontext "github.com/lmarqs/terraform-ui/plugins/context"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

const (
	unterminated = `var_file "lost.tfvars" {`
	rootOnly     = "defaults {\n  parallelism = 3\n}\n"
)

// switchCounter counts the Context changes that reach plugins.
type switchCounter struct {
	mockPlugin
	changes int
	busy    bool
}

func (c *switchCounter) Busy() bool { return c.busy }

func (c *switchCounter) HandleContextChanged(sdk.ContextChangedEvent) tea.Cmd {
	c.changes++
	return nil
}

type memberApp struct {
	stateActionsApp
	svc     *sdktest.MockService
	counter *switchCounter
	dir     string
}

type memberRun struct {
	files      map[string]string
	cfg        config.Config
	standalone *StandaloneConfig
	noChdir    bool
	noRoot     bool
	loads      bool // Plan and State are the real plugins, each with aws_instance.web
}

func newMemberApp(t *testing.T, run memberRun) *memberApp {
	t.Helper()
	m := &memberApp{dir: t.TempDir(), counter: &switchCounter{mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"}}}
	for name, source := range run.files {
		writePolicyFile(t, m.dir, name, source)
	}
	var members []string
	if !run.noRoot {
		settings, err := config.Load(m.dir, m.dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, member := range settings.Root.Members {
			members = append(members, member.Path)
		}
	}
	if len(members) == 0 {
		members = []string{config.DefaultMemberPath} // as buildRegistry does
	}
	m.svc = newMockService("default", nil)
	m.svc.WorkspaceListFn = func(context.Context) ([]string, error) { return []string{"default", "staging"}, nil }

	registry := plugin.NewRegistry()
	registry.RegisterFactory("context", tfuicontext.New, plugin.PluginMeta{Keybinding: "C", MenuVisible: true})
	if !run.noChdir {
		registry.RegisterFactory("chdir", func(svc sdk.Service) sdk.Plugin {
			p := tfuichdir.New(svc)
			p.(*tfuichdir.Plugin).SetMembers(members)
			return p
		}, plugin.PluginMeta{Nav: plugin.NavPush})
	}
	registry.RegisterFactory("workspace", tfuiworkspace.New, plugin.PluginMeta{Keybinding: "w", MenuVisible: true, Nav: plugin.NavPush})
	state := func(sdk.Service) sdk.Plugin { return m.counter }
	if run.loads {
		web := sdk.Resource{Address: "aws_instance.web"}
		m.svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return []sdk.Resource{web}, nil }
		m.svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{ToCreate: 1, Changes: []sdk.PlanChange{{Resource: web, Action: sdk.ActionCreate}}}, nil
		}
		state = tfuistate.New
		registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
		registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{Keybinding: "a"})
	}
	registry.RegisterFactory("state", state, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	if err := registry.Build(m.svc, nil); err != nil {
		t.Fatal(err)
	}
	if p, ok := registry.ByID("context"); ok {
		p.(*tfuicontext.Plugin).SetMembers(members)
		p.(*tfuicontext.Plugin).SetProjectDir(m.dir)
	}
	run.cfg.Dir = m.dir
	m.app = NewApp(run.cfg, m.svc, registry, func(dir string) (*config.Settings, error) {
		return config.Load(m.dir, dir, registry.Check)
	}, run.standalone)
	return m
}

func (m *memberApp) begin() {
	m.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	drainPolicyAppCommand(&m.app, m.app.Init())
}

func (m *memberApp) enter() { m.send(tea.KeyMsg{Type: tea.KeyEnter}) }

func (m *memberApp) varFiles() string {
	files := m.app.holder.current.VarFiles
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = filepath.Base(file)
	}
	return strings.Join(names, " ")
}

// terraformCalls counts what the App and its plugins ask of terraform in these tests.
func (m *memberApp) terraformCalls() int {
	return m.svc.WorkspaceCalls + m.svc.WorkspaceListCalls + m.svc.StateListCalls + len(m.svc.PlanCalls) + len(m.svc.WithDirCalls)
}

func (m *memberApp) memberError(t *testing.T, member string) string {
	t.Helper()
	_, err := config.Load(m.dir, filepath.Join(m.dir, member), nil)
	if err == nil {
		t.Fatalf("%s loads, want an error", member)
	}
	return err.Error()
}

func assertFitsShowing(t *testing.T, m *memberApp, text string) {
	t.Helper()
	view := m.app.View()
	if got := lipgloss.Height(view); got > m.app.height {
		t.Errorf("the view has %d rows, want at most %d:\n%s", got, m.app.height, ansi.Strip(view))
	}
	squash := func(s string) string { return strings.Join(strings.Fields(ansi.Strip(s)), "") }
	if !strings.Contains(squash(view), squash(text)) {
		t.Errorf("the view lacks %q:\n%s", text, ansi.Strip(view))
	}
}

func activeID(a App) string {
	if a.nav.Active() == nil {
		return "home"
	}
	return a.nav.Active().ID()
}

func threeMembers(broken string) map[string]string {
	return map[string]string{
		"tfui.hcl":        "member \"good\" {}\nmember \"broken\" {}\nmember \"other\" {}\n",
		"good/tfui.hcl":   `var_file "good.tfvars" {}`,
		"broken/tfui.hcl": broken,
		"other/tfui.hcl":  `var_file "other.tfvars" {}`,
	}
}

func TestContextSwitch_GivenAMemberFileThatDoesNotLoad_ShouldStayOnTheCurrentContext(t *testing.T) {
	for name, broken := range map[string]string{"syntax error": unterminated, "root-only block": rootOnly} {
		t.Run(name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{files: threeMembers(broken), cfg: config.Config{Chdir: "good"}})
			m.begin()
			m.send(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
			m.send(sdk.PlanInvalidatedEvent{})
			m.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{Who: "ana"}})
			m.send(sdk.NavigateMsg{PluginID: "chdir"})
			before, calls, changes := m.app, m.terraformCalls(), m.counter.changes
			current, settings := m.app.holder.current, m.app.holder.settings

			m.press("j")
			m.enter()

			if m.app.holder.current != current || m.app.holder.settings != settings || m.app.activeChdir != "good" {
				t.Errorf("Context = %+v in %q, want the one before", m.app.holder.current, m.app.activeChdir)
			}
			if !slices.Equal(current.Pins, sdk.Pins{"aws_instance.web"}) || m.varFiles() != "good.tfvars" {
				t.Errorf("pins %q and var files %q, want both kept", current.Pins, m.varFiles())
			}
			if m.app.header != before.header || m.app.lockInfo == nil || !m.app.staleState {
				t.Errorf("header %+v lock %v stale %t, want all kept", m.app.header, m.app.lockInfo, m.app.staleState)
			}
			if got := m.terraformCalls(); got != calls {
				t.Errorf("the refused switch made %d terraform calls", got-calls)
			}
			if got := m.counter.changes; got != changes {
				t.Errorf("the refused switch told plugins of %d changes", got-changes)
			}
			if want := m.memberError(t, "broken"); m.app.commandError != want {
				t.Errorf("error = %q, want %q", m.app.commandError, want)
			}
			if got := activeID(m.app); got != "chdir" {
				t.Fatalf("on %s, want the picker still open", got)
			}
			assertFitsShowing(t, m, m.app.commandError)
			for _, member := range []string{"good", "broken", "other"} {
				assertFitsShowing(t, m, member)
			}

			m.press("j")
			m.enter()

			if got := m.app.holder.current; got.Chdir != "other" || m.varFiles() != "other.tfvars" || got.Pins.HasAny() {
				t.Errorf("Context = %+v, want the member picked next", got)
			}
			if m.app.commandError != "" || activeID(m.app) != "home" {
				t.Errorf("on %s with error %q, want Home without one", activeID(m.app), m.app.commandError)
			}
		})
	}
}

func TestContextSwitch_GivenARefusedStartupPick_ShouldCarryTheTargetsIntoTheNextPick(t *testing.T) {
	m := newMemberApp(t, memberRun{files: threeMembers(unterminated), cfg: config.Config{Pins: []string{"aws_instance.web"}}})
	m.begin()
	m.press("j")
	m.enter()
	if m.app.commandError == "" || activeID(m.app) != "chdir" {
		t.Fatalf("on %s with error %q, want the picker and the error", activeID(m.app), m.app.commandError)
	}

	m.press("j")
	m.enter()

	if got := m.app.holder.current; got.Chdir != "other" || !slices.Equal(got.Pins, sdk.Pins{"aws_instance.web"}) {
		t.Errorf("Context = %+v, want the member with the -target pins", got)
	}
}

func TestContextSwitch_GivenALoneMemberThatNoLongerLoads_ShouldCloseItsEmptyPicker(t *testing.T) {
	for from, open := range map[string]func(*memberApp){
		"home": func(m *memberApp) { m.send(sdk.NavigateMsg{PluginID: "chdir"}) },
		"context": func(m *memberApp) {
			m.press("C")
			m.enter()
		},
	} {
		t.Run(from, func(t *testing.T) {
			m, breakFile := newLoneMemberApp(t, false)
			current := m.app.holder.current
			if m.varFiles() != "lone.tfvars" || activeID(m.app) != "home" {
				t.Fatalf("started on %s with var files %q", activeID(m.app), m.varFiles())
			}
			breakFile()

			open(m)

			if got := activeID(m.app); got != from {
				t.Errorf("on %s, want %s", got, from)
			}
			if m.app.holder.current != current || m.varFiles() != "lone.tfvars" {
				t.Errorf("Context = %+v, want the one before", m.app.holder.current)
			}
			assertFitsShowing(t, m, m.memberError(t, "lone"))
		})
	}
}

// newLoneMemberApp starts on Home in the project's only member, then breaks its file.
func newLoneMemberApp(t *testing.T, loads bool) (m *memberApp, breakFile func()) {
	t.Helper()
	m = newMemberApp(t, memberRun{loads: loads, files: map[string]string{
		"tfui.hcl":      `member "lone" {}`,
		"lone/tfui.hcl": `var_file "lone.tfvars" {}`,
	}})
	m.begin()
	return m, func() { writePolicyFile(t, m.dir, "lone/tfui.hcl", unterminated) }
}

func TestContextSwitch_GivenARefusedLoneMemberOverALoadedView_ShouldShowItAsItWasWithoutTerraform(t *testing.T) {
	for _, tc := range []struct {
		name, view string
		then       func(*memberApp)
		shows      string
	}{
		{"plan", "plan", func(*memberApp) {}, "aws_instance.web"},
		{"state", "state", func(*memberApp) {}, "aws_instance.web"},
		{"plan details", "plan", (*memberApp).enter, "aws_instance.web"},
		{"state details", "state", (*memberApp).enter, "aws_instance.web"},
		{"stale plan", "plan", func(m *memberApp) { m.press(" ") }, "aws_instance.web"},
		{"failed plan", "plan", func(m *memberApp) {
			m.svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return nil, errors.New("no backend") }
			m.send(tea.KeyMsg{Type: tea.KeyCtrlR})
		}, "no backend"},
		{"failed state", "state", func(m *memberApp) {
			m.svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
				return nil, errors.New("no backend")
			}
			m.send(tea.KeyMsg{Type: tea.KeyCtrlR})
		}, "no backend"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, breakFile := newLoneMemberApp(t, true)
			m.send(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
			m.send(sdk.NavigateMsg{PluginID: tc.view})
			tc.then(m)
			shown := m.app.nav.Active().View(78, 18)
			if !strings.Contains(shown, tc.shows) {
				t.Fatalf("%s does not show %q:\n%s", tc.view, tc.shows, shown)
			}
			calls, current := m.terraformCalls(), m.app.holder.current
			breakFile()

			m.send(sdk.NavigateMsg{PluginID: "chdir"})

			if got := m.terraformCalls(); got != calls {
				t.Errorf("the refused switch made %d terraform calls", got-calls)
			}
			if got := activeID(m.app); got != tc.view {
				t.Fatalf("on %s, want %s", got, tc.view)
			}
			if got := m.app.nav.Active().View(78, 18); got != shown {
				t.Errorf("the view shows:\n%s\nwant it as it was:\n%s", got, shown)
			}
			if m.app.holder.current != current {
				t.Errorf("Context = %+v, want the one before", m.app.holder.current)
			}
			assertFitsShowing(t, m, m.memberError(t, "lone"))
		})
	}
}

func TestContextSwitch_GivenARefusedLoneMemberOverAViewThatStillLoaded_ShouldGoHomeWithoutTerraform(t *testing.T) {
	m, breakFile := newLoneMemberApp(t, true)
	m.send(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
	load := m.start(sdk.NavigateMsg{PluginID: "state"})
	calls := m.terraformCalls()
	breakFile()

	m.send(sdk.NavigateMsg{PluginID: "chdir"})

	if got := m.terraformCalls(); got != calls {
		t.Errorf("the refused switch made %d terraform calls", got-calls)
	}
	if got := activeID(m.app); got != "home" {
		t.Errorf("on %s, want Home: the picker cancelled the load", got)
	}
	if got := m.app.holder.current; got.Chdir != "lone" || got.Pins.HasAny() {
		t.Errorf("Context = %+v, want the member without pins, as after any return Home", got)
	}
	assertFitsShowing(t, m, m.memberError(t, "lone"))
	drainPolicyAppCommand(&m.app, load)
	if got := activeID(m.app); got != "home" {
		t.Errorf("the late load opened %s", got)
	}
}

// openPlanHoldingAssessment opens Plan and delivers all but its risk assessment, which
// it returns.
func (m *memberApp) openPlanHoldingAssessment(t *testing.T) (assessed tea.Msg) {
	t.Helper()
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case nil, sdkui.TimerTickMsg:
		case tea.BatchMsg:
			for _, sub := range msg {
				run(sub)
			}
		case riskassess.Result:
			assessed = msg
		default:
			run(m.start(msg))
		}
	}
	run(m.start(sdk.NavigateMsg{PluginID: "plan"}))
	if assessed == nil || !strings.Contains(m.screen(), "Loading risk assessment...") {
		t.Fatalf("no assessment is pending:\n%s", m.screen())
	}
	return assessed
}

func TestContextSwitch_GivenARefusedLoneMemberWhileRiskIsPending_ShouldSayThatItWasNotAssessed(t *testing.T) {
	m, breakFile := newLoneMemberApp(t, true)
	assessed := m.openPlanHoldingAssessment(t)
	calls := m.terraformCalls()
	breakFile()

	m.send(sdk.NavigateMsg{PluginID: "chdir"})
	m.send(assessed)

	if got := activeID(m.app); got != "plan" {
		t.Fatalf("on %s, want plan", got)
	}
	assertFitsShowing(t, m, "Risk not assessed yet")
	m.press("a")
	if got := activeID(m.app); got != "apply" {
		t.Fatalf("on %s, want the apply confirmation", got)
	}
	assertFitsShowing(t, m, "Risk not assessed yet")
	if got := m.terraformCalls() + len(m.svc.ApplyCalls); got != calls {
		t.Errorf("the refused switch and the confirmation made %d terraform calls", got-calls)
	}
}

func TestPlan_GivenItIsLeftWhileRiskIsPending_WhenOpenedAgain_ShouldAssessThePlanItHolds(t *testing.T) {
	for name, leave := range map[string]func(*memberApp){
		"home":         func(m *memberApp) { m.press("q") },
		"another view": func(m *memberApp) { m.press("q"); m.press("C") },
		"a picker, by esc": func(m *memberApp) {
			m.press(":workspace")
			m.enter()
			m.send(tea.KeyMsg{Type: tea.KeyEsc})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newLoneMemberApp(t, true)
			m.openPlanHoldingAssessment(t)

			leave(m)
			m.send(sdk.NavigateMsg{PluginID: "plan"})

			assertFitsShowing(t, m, "risk unavailable: input_incomplete")
			if got := len(m.svc.PlanCalls); got != 1 {
				t.Errorf("terraform planned %d times, want once", got)
			}
		})
	}
}

// A plan holds the directory, so the picker does not open over it.
func TestContextSwitch_GivenAPlanThatStillRuns_ShouldNotOpenThePicker(t *testing.T) {
	m, breakFile := newLoneMemberApp(t, true)
	plan := m.start(sdk.NavigateMsg{PluginID: "plan"})
	breakFile()

	m.send(sdk.NavigateMsg{PluginID: "chdir"})
	drainPolicyAppCommand(&m.app, plan)

	if got := len(m.svc.PlanCalls); got != 1 {
		t.Errorf("terraform planned %d times, want the plan that ran", got)
	}
	if got := activeID(m.app); got != "plan" || !strings.Contains(m.app.View(), "aws_instance.web") {
		t.Errorf("on %s, want the finished plan:\n%s", got, ansi.Strip(m.app.View()))
	}
	if !strings.Contains(m.app.commandError, "plan is running") {
		t.Errorf("error = %q, want the busy refusal", m.app.commandError)
	}
}

const goodWithStaging = "var_file \"good.tfvars\" {}\nworkspace \"staging\" {\n  var_file \"staging.tfvars\" {}\n}\n"

func newStagingApp(t *testing.T) *memberApp {
	t.Helper()
	m := newMemberApp(t, memberRun{cfg: config.Config{Chdir: "good"}, files: map[string]string{
		"tfui.hcl":      "member \"good\" {}\nmember \"other\" {}\n",
		"good/tfui.hcl": goodWithStaging,
	}})
	m.begin()
	return m
}

func TestWorkspaceChange_GivenAMemberFileThatNoLongerLoads_ShouldRefuseItBeforeTerraform(t *testing.T) {
	for name, change := range map[string]func(*memberApp){
		"enter": (*memberApp).enter,
		"s":     func(m *memberApp) { m.press("s") },
		"n":     func(m *memberApp) { m.press("nstaging"); m.enter() },
	} {
		t.Run(name, func(t *testing.T) {
			m := newStagingApp(t)
			m.press("wj")
			current, header := m.app.holder.current, m.app.header
			writePolicyFile(t, m.dir, "good/tfui.hcl", unterminated)

			change(m)

			if got := len(m.svc.WorkspaceSelectCalls) + len(m.svc.WorkspaceNewCalls); got != 0 {
				t.Errorf("the refused change called terraform %d times", got)
			}
			if m.app.holder.current != current || m.app.header != header {
				t.Errorf("Context = %+v, want the one before", m.app.holder.current)
			}
			if got := activeID(m.app); got != "workspace" {
				t.Errorf("on %s, want the list still open", got)
			}
			assertFitsShowing(t, m, m.memberError(t, "good"))
			assertFitsShowing(t, m, "staging")

			writePolicyFile(t, m.dir, "good/tfui.hcl", goodWithStaging)
			change(m)

			if got := m.app.holder.current; got.Workspace != "staging" || m.varFiles() != "good.tfvars staging.tfvars" {
				t.Errorf("Context = %+v, want staging once the file loads", got)
			}
		})
	}
}

// The file is read before terraform starts, so what happens to it meanwhile does not matter.
func TestWorkspaceChange_GivenAFileThatBreaksWhileTerraformRuns_ShouldUseTheSettingsReadBefore(t *testing.T) {
	m := newStagingApp(t)
	writePolicyFile(t, m.dir, "good/tfui.hcl", strings.Replace(goodWithStaging, "good.tfvars", "edited.tfvars", 1))
	m.svc.WorkspaceSelectFn = func(context.Context, string) error {
		writePolicyFile(t, m.dir, "good/tfui.hcl", unterminated)
		return nil
	}

	m.press("wj")
	m.enter()

	if got := m.app.holder.current; got.Workspace != "staging" || m.varFiles() != "edited.tfvars staging.tfvars" || m.app.commandError != "" {
		t.Errorf("Context = %+v with error %q, want staging with the settings read before", got, m.app.commandError)
	}
}

func TestContextSwitch_GivenAMemberFileThatLoadsOrIsAbsent_ShouldUseItsSettings(t *testing.T) {
	for _, tc := range []struct {
		name, root, chdir, want string
	}{
		{"member without a file", "defaults {\n  var_file \"root.tfvars\" {}\n}\nmember \"good\" {}\nmember \"bare\" {}\n", "bare", "root.tfvars"},
		{"root file that is its own member", `var_file "own.tfvars" {}`, ".", "own.tfvars"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{files: map[string]string{"tfui.hcl": tc.root, "good/tfui.hcl": `var_file "good.tfvars" {}`}})
			m.begin()

			m.send(sdk.ContextSwitchRequestMsg{Chdir: sdk.Chdir(tc.chdir), Workspace: sdk.WorkspaceDefault, Closes: "chdir"})

			if got := m.app.holder.current; got.Chdir.String() != tc.chdir || m.varFiles() != tc.want || m.app.commandError != "" {
				t.Errorf("Context = %+v with error %q, want var files %q", got, m.app.commandError, tc.want)
			}
		})
	}
}

func TestConfigError_GivenABrokenMember_ShouldReportTheOneTheSessionStartsIn(t *testing.T) {
	lone := map[string]string{"tfui.hcl": `member "broken" {}`, "broken/tfui.hcl": unterminated}
	verb := &StandaloneConfig{PluginID: "state"}
	for _, tc := range []struct {
		name string
		run  memberRun
		want bool
	}{
		{"-chdir", memberRun{files: threeMembers(unterminated), cfg: config.Config{Chdir: "broken"}}, true},
		{"-chdir, root-only block", memberRun{files: threeMembers(rootOnly), cfg: config.Config{Chdir: "broken"}}, true},
		{"-chdir, one command", memberRun{files: lone, cfg: config.Config{Chdir: "broken"}, standalone: verb}, true},
		{"-chdir, preloaded data", memberRun{files: lone, cfg: config.Config{Chdir: "broken", PreloadedData: true}}, true},
		{"lone member", memberRun{files: lone}, true},
		{"one of several", memberRun{files: threeMembers(unterminated)}, false},
		{"-chdir to another", memberRun{files: threeMembers(unterminated), cfg: config.Config{Chdir: "good"}}, false},
		{"lone member, one command in the project", memberRun{files: lone, standalone: verb}, false},
		{"lone member, preloaded data", memberRun{files: lone, cfg: config.Config{PreloadedData: true}}, false},
		{"lone member, chdir disabled", memberRun{files: lone, noChdir: true}, false},
		{"no root file", memberRun{files: map[string]string{"broken/tfui.hcl": unterminated}, cfg: config.Config{Chdir: "broken"}, noRoot: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemberApp(t, tc.run)

			got := ""
			if err := m.app.ConfigError(); err != nil {
				got = err.Error()
			}

			want := ""
			if tc.want {
				want = m.memberError(t, "broken")
			}
			if got != want {
				t.Errorf("ConfigError() = %q, want %q", got, want)
			}
		})
	}
}

func TestView_GivenAnErrorOfManyRows_ShouldKeepTheScreenWithinTheTerminal(t *testing.T) {
	message := "/" + strings.Repeat("a-long-directory/", 20) + "tfui.hcl:1: Unclosed block\n\nhint: check HCL syntax in tfui.hcl"
	open := map[string]func(*memberApp){
		"home":      func(*memberApp) {},
		"context":   func(m *memberApp) { m.press("C") },
		"chdir":     func(m *memberApp) { m.send(sdk.NavigateMsg{PluginID: "chdir"}) },
		"workspace": func(m *memberApp) { m.press("w") },
		"command":   func(m *memberApp) { m.press(":") },
		"overlay":   func(m *memberApp) { m.app.activeOverlay = &mockOverlay{id: "overlay"} },
	}
	for _, standalone := range []*StandaloneConfig{nil, {PluginID: "chdir"}} {
		for view, show := range open {
			if standalone != nil && view != "chdir" && view != "overlay" {
				continue
			}
			name := view
			if standalone != nil {
				name = "standalone " + view
			}
			t.Run(name, func(t *testing.T) {
				m := newMemberApp(t, memberRun{files: threeMembers(rootOnly), cfg: config.Config{Chdir: "good"}, standalone: standalone})
				m.begin()
				if standalone == nil || view == "overlay" {
					show(m)
				}

				m.app.commandError = message

				assertFitsShowing(t, m, message)
			})
		}
	}
}
