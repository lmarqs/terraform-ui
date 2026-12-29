package ui

import (
	"context"
	"reflect"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

// boundService is a copy of a mock bound to settings. It logs the plans, applies, taints
// and untaints that ran on it.
type boundService struct {
	*sdktest.MockService
	settings sdk.TerraformSettings
	log      *settingsLog
}

type settingsLog struct {
	verbs    []string
	settings []sdk.TerraformSettings
}

func (l *settingsLog) add(verb string, settings sdk.TerraformSettings) {
	l.verbs = append(l.verbs, verb)
	l.settings = append(l.settings, settings)
}

// of returns the settings of each run of verb.
func (l *settingsLog) of(verb string) []sdk.TerraformSettings {
	var settings []sdk.TerraformSettings
	for i, ran := range l.verbs {
		if ran == verb {
			settings = append(settings, l.settings[i])
		}
	}
	return settings
}

func (s *boundService) Plan(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
	s.log.add("plan", s.settings)
	return s.MockService.Plan(ctx, opts)
}

func (s *boundService) PlanJSON(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
	s.log.add("plan -json", s.settings)
	return s.MockService.PlanJSON(ctx, opts)
}

func (s *boundService) Apply(ctx context.Context, opts sdk.ApplyOptions) error {
	s.log.add("apply", s.settings)
	return s.MockService.Apply(ctx, opts)
}

func (s *boundService) Taint(ctx context.Context, address string) error {
	s.log.add("taint", s.settings)
	return s.MockService.Taint(ctx, address)
}

func (s *boundService) Untaint(ctx context.Context, address string) error {
	s.log.add("untaint", s.settings)
	return s.MockService.Untaint(ctx, address)
}

// logSettings makes svc give each Context its own bound copy, and returns their log.
func logSettings(svc *sdktest.MockService) *settingsLog {
	log := &settingsLog{}
	svc.WithSettingsFn = func(settings sdk.TerraformSettings) sdk.Service {
		return &boundService{MockService: svc, settings: settings, log: log}
	}
	return log
}

// boundSettings are the settings of the current Context, which its Service must have too.
func (m *memberApp) boundSettings(t *testing.T) sdk.TerraformSettings {
	t.Helper()
	current := m.app.holder.current
	bound := current.Service.(*boundService).settings
	if !reflect.DeepEqual(bound, current.TerraformSettings) {
		t.Errorf("the Context has %+v and its Service %+v", current.TerraformSettings, bound)
	}
	return bound
}

var sessionLock = sdk.TypedFlags{"-lock=false", "-lock-timeout=9s"}

func TestContextSettings_GivenTypedFlags_ShouldHoldThemUntilTheContextSwitches(t *testing.T) {
	files := map[string]string{
		"tfui.hcl":       goodRoot + "defaults {\n  lock = true\n  lock_timeout = \"1s\"\n  parallelism = 3\n}\n",
		"m/tfui.hcl":     "var \"old\" {\n  value = \"1\"\n}\nworkspace \"staging\" {\n  lock_timeout = \"7s\"\n}\n",
		"other/tfui.hcl": "var \"new\" {\n  value = \"2\"\n}\n",
	}
	old, fresh := map[string]string{"old": "1"}, map[string]string{"new": "2"}
	for name, tc := range map[string]struct {
		change sdk.ContextSwitchRequestMsg
		want   sdk.TerraformSettings
	}{
		"member": {
			sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"},
			sdk.TerraformSettings{Vars: fresh, Parallelism: "3", Lock: sdk.LockEnabled, LockTimeout: "1s"},
		},
		"workspace": {
			sdk.ContextSwitchRequestMsg{Chdir: "m", Workspace: "staging"},
			sdk.TerraformSettings{Vars: old, Parallelism: "3", Lock: sdk.LockEnabled, LockTimeout: "7s"},
		},
		"the same member again": {
			sdk.ContextSwitchRequestMsg{Chdir: "m", Closes: "chdir"},
			sdk.TerraformSettings{Vars: old, Parallelism: "3", Lock: sdk.LockEnabled, LockTimeout: "1s"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{files: files, cfg: config.Config{Chdir: "m", CommandFlags: sessionLock}})
			logSettings(m.svc)
			m.begin()
			started := sdk.TerraformSettings{Vars: old, Parallelism: "3", Lock: sdk.LockEnabled, LockTimeout: "1s", Typed: sessionLock}
			if got := m.boundSettings(t); !reflect.DeepEqual(got, started) {
				t.Fatalf("at startup: %+v, want %+v", got, started)
			}

			m.send(sdk.PinToggleRequestMsg{Addresses: []string{web}})
			if got := m.boundSettings(t); !reflect.DeepEqual(got, started) || !m.app.holder.current.Pins.HasAny() {
				t.Errorf("after a pin: %+v, want %+v", got, started)
			}

			m.send(tc.change)
			if got := m.boundSettings(t); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("after the switch: %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCommandLine_ShouldEndWhenTheContextSwitches(t *testing.T) {
	typed := sdk.TypedFlags{"-target=module.net"}
	extra := []string{"-compact-warnings"}
	pick := sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"}
	for name, tc := range map[string]struct {
		chdir string
		steps []tea.Msg
		kept  bool
	}{
		"at startup":                       {"m", nil, true},
		"a pin":                            {"m", []tea.Msg{sdk.PinToggleRequestMsg{Addresses: []string{web}}}, true},
		"another member":                   {"m", []tea.Msg{pick}, false},
		"another workspace":                {"m", []tea.Msg{sdk.ContextSwitchRequestMsg{Chdir: "m", Workspace: "staging"}}, false},
		"the startup pick":                 {"", []tea.Msg{pick}, true},
		"the startup pick, then a pin":     {"", []tea.Msg{pick, sdk.PinToggleRequestMsg{Addresses: []string{web}}}, true},
		"the startup pick, then a switch":  {"", []tea.Msg{pick, sdk.ContextSwitchRequestMsg{Chdir: "m"}}, false},
		"a pick after leaving the startup": {"", []tea.Msg{tea.KeyMsg{Type: tea.KeyEsc}, pick}, false},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{
				files: map[string]string{"tfui.hcl": goodRoot, "m/tfui.hcl": "", "other/tfui.hcl": ""},
				cfg:   config.Config{Chdir: tc.chdir, ExtraArgs: extra, CommandFlags: typed},
			})
			m.begin()

			for _, step := range tc.steps {
				m.send(step)
			}

			got := m.app.holder.current
			if args, flags := slices.Equal(got.ExtraArgs, extra), slices.Equal(got.Typed, typed); args != tc.kept || flags != tc.kept {
				t.Errorf("ExtraArgs = %q, Typed = %q; want kept = %t", got.ExtraArgs, got.Typed, tc.kept)
			}
		})
	}
}

func planVerb(input tfuiplan.Input) *StandaloneConfig {
	return &StandaloneConfig{PluginID: "plan", Activate: func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(input) }}
}

// enterPlan opens Plan as a return to it does.
func (m *memberApp) enterPlan(input tfuiplan.Input) {
	plan, _ := m.app.registry.ByID("plan")
	drainPolicyAppCommand(&m.app, plan.(*tfuiplan.Plugin).Activate(input))
}

func TestTypedFlags_ShouldReachEveryPlanAndApplyOfTheirSession(t *testing.T) {
	again := func(m *memberApp) { m.send(tea.KeyMsg{Type: tea.KeyCtrlR}) }
	invalidate := func(m *memberApp) { m.send(sdk.PlanInvalidatedEvent{}) }
	for name, run := range map[string]struct {
		verb *StandaloneConfig
		act  func(m *memberApp)
		want []string
	}{
		"plan, refresh, apply": {planVerb(tfuiplan.Input{}), func(m *memberApp) { again(m); m.press("ay") }, []string{"plan", "plan", "apply"}},
		"plan, auto-apply":     {planVerb(tfuiplan.Input{}), func(m *memberApp) { m.press("A") }, []string{"plan", "apply"}},
		"stale plan, apply":    {planVerb(tfuiplan.Input{}), func(m *memberApp) { invalidate(m); m.press("a"); m.press("ay") }, []string{"plan", "plan", "apply"}},
		"json plan, entered again": {
			planVerb(tfuiplan.Input{JSON: true}),
			func(m *memberApp) { invalidate(m); m.enterPlan(tfuiplan.Input{}) },
			[]string{"plan -json", "plan -json"},
		},
		"one-shot apply": {
			&StandaloneConfig{PluginID: "apply", Activate: func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuiapply.Plugin).Activate(tfuiapply.Input{AutoApprove: true})
			}},
			func(*memberApp) {},
			[]string{"apply"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMemberApp(t, memberRun{
				loads:      true,
				files:      map[string]string{"tfui.hcl": "defaults {\n  lock = true\n}\n"},
				cfg:        config.Config{CommandFlags: sessionLock},
				standalone: run.verb,
			})
			log := logSettings(m.svc)
			m.begin()

			run.act(m)

			if !slices.Equal(log.verbs, run.want) {
				t.Fatalf("terraform ran %q, want %q:\n%s", log.verbs, run.want, m.app.View())
			}
			want := sdk.TerraformSettings{Lock: sdk.LockEnabled, Typed: sessionLock}
			for i, got := range log.settings {
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s %d ran with %+v, want %+v", log.verbs[i], i, got, want)
				}
			}
		})
	}
}

func TestTypedFlags_GivenAContextSwitch_WhenPlanIsReentered_ShouldPlanWithoutThem(t *testing.T) {
	for change, request := range map[string]sdk.ContextSwitchRequestMsg{
		"chdir":     {Chdir: "other", Workspace: "default"},
		"workspace": {Chdir: "m", Workspace: "staging"},
	} {
		for verb, input := range map[string]tfuiplan.Input{"plan": {}, "plan -json": {JSON: true}} {
			t.Run(change+"/"+verb, func(t *testing.T) {
				m := newMemberApp(t, memberRun{
					loads:      true,
					files:      map[string]string{"tfui.hcl": goodRoot + "defaults {\n  lock = true\n  lock_timeout = \"3s\"\n}\n"},
					cfg:        config.Config{Chdir: "m", CommandFlags: sessionLock},
					standalone: planVerb(input),
				})
				log := logSettings(m.svc)
				m.begin()

				m.send(request)
				m.enterPlan(tfuiplan.Input{})

				if !slices.Equal(log.verbs, []string{verb, verb}) {
					t.Fatalf("terraform ran %q, want %q twice", log.verbs, verb)
				}
				first, second := log.settings[0], log.settings[1]
				if !slices.Equal(first.Typed, sessionLock) {
					t.Errorf("before the switch: %+v, want the command line's lock", first)
				}
				if second.Lock != sdk.LockEnabled || second.LockTimeout != "3s" || second.Typed != nil {
					t.Errorf("after the switch: %+v, want the lock of tfui.hcl", second)
				}
			})
		}
	}
}
