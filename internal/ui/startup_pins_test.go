package ui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"

	tea "github.com/charmbracelet/bubbletea"
)

func newStartupPinsApp(t *testing.T, cfg config.Config) (App, *sdktest.MockService) {
	t.Helper()
	cfg.Dir = t.TempDir()
	cfg.Terraform = config.TerraformConfig{Bin: "terraform"}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)
	app.Init()
	return app, svc
}

func update(t *testing.T, app App, msg any) App {
	t.Helper()
	model, _ := app.Update(msg)
	return model.(App)
}

func TestStartupContext_GivenTargets_ShouldCarryThemAsPins(t *testing.T) {
	tests := []struct {
		name    string
		targets []string
		want    sdk.Pins
	}{
		{name: "no targets", targets: nil, want: nil},
		{name: "one target", targets: []string{"aws_instance.web"}, want: sdk.Pins{"aws_instance.web"}},
		{
			name:    "repeated targets keep their order once each",
			targets: []string{"aws_instance.web", `module.a["x y"].aws_s3_bucket.old`, "aws_instance.web"},
			want:    sdk.Pins{"aws_instance.web", `module.a["x y"].aws_s3_bucket.old`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, _ := newStartupPinsApp(t, config.Config{Pins: tt.targets})
			if got := app.holder.current.Pins; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("startup Context Pins = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestStartupPins_GivenTheStartupContextSwitch_ShouldCarryIntoTheFirstContextOnly(t *testing.T) {
	app, _ := newStartupPinsApp(t, config.Config{Pins: []string{"aws_instance.web"}})

	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Pins after the startup switch = %#v, want %#v", got, want)
	}

	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/ecs", Workspace: sdk.WorkspaceDefault})
	if got := app.holder.current.Pins; got != nil {
		t.Errorf("Pins after a later switch = %#v, want none: pins die on a context switch", got)
	}
}

func TestStartupPins_GivenPreloadedData_ShouldStayOnTheStartupContextAndNotFollowALaterSwitch(t *testing.T) {
	app, _ := newStartupPinsApp(t, config.Config{Pins: []string{"aws_instance.web"}, PreloadedData: true})

	app = update(t, app, openContextOnStartupMsg{})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Pins after startup = %#v, want %#v", got, want)
	}

	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if got := app.holder.current.Pins; got != nil {
		t.Errorf("Pins after a later switch = %#v, want none", got)
	}
}

func TestStartupPins_GivenAPinChangeBeforeTheSwitch_ShouldNotReturnOnTheSwitch(t *testing.T) {
	app, _ := newStartupPinsApp(t, config.Config{Pins: []string{"aws_instance.web", "aws_s3_bucket.old"}})

	app = update(t, app, sdk.PinClearRequestMsg{})
	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if got := app.holder.current.Pins; got != nil {
		t.Errorf("Pins after clearing then switching = %#v, want none", got)
	}
}

func TestStartupPins_GivenStartup_ShouldRunNoTerraformPlan(t *testing.T) {
	app, svc := newStartupPinsApp(t, config.Config{Pins: []string{"aws_instance.web"}})

	app = update(t, app, openContextOnStartupMsg{})
	update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if len(svc.PlanCalls) != 0 || len(svc.ApplyCalls) != 0 {
		t.Errorf("startup ran plan %d and apply %d times, want none: pins reach terraform only when the user plans",
			len(svc.PlanCalls), len(svc.ApplyCalls))
	}
}

func TestStartupPins_GivenPinToggles_ShouldAddAndRemoveLikeHandSetPins(t *testing.T) {
	app, _ := newStartupPinsApp(t, config.Config{Pins: []string{"aws_instance.web"}})
	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})

	app = update(t, app, sdk.PinToggleRequestMsg{Addresses: []string{"aws_s3_bucket.data"}})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web", "aws_s3_bucket.data"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Pins after pinning another address = %#v, want %#v", got, want)
	}
	app = update(t, app, sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_s3_bucket.data"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Pins after unpinning the -target address = %#v, want %#v", got, want)
	}
}

func startWithTarget(t *testing.T, chdirPlugin bool) App {
	t.Helper()
	cfg := config.Config{Dir: t.TempDir(), Terraform: config.TerraformConfig{Bin: "terraform"}, Pins: []string{"aws_instance.web"}}
	registry := plugin.NewRegistry()
	if chdirPlugin {
		registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
			return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
		}, plugin.PluginMeta{MenuVisible: false})
	}
	registry.RegisterFactory("workspace", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "workspace", name: "Workspace", viewOutput: "workspace view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.Build(nil, nil)
	app := NewApp(cfg, newMockService("default", nil), registry, nil)
	app.Init()
	return update(t, app, openContextOnStartupMsg{})
}

func TestStartupPins_GivenChdirDisabled_ShouldStayOnTheStartupContextAndNotFollowAWorkspaceSwitch(t *testing.T) {
	for _, workspace := range []sdk.Workspace{sdk.NewWorkspace("staging"), sdk.WorkspaceDefault} {
		t.Run(workspace.String(), func(t *testing.T) {
			app := startWithTarget(t, false)
			if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
				t.Fatalf("Pins after startup = %#v, want %#v", got, want)
			}
			app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: app.holder.current.Chdir, Workspace: workspace})
			if got := app.holder.current.Pins; got != nil {
				t.Errorf("Pins after a workspace switch = %#v, want none: pins die on a context switch", got)
			}
		})
	}
}

func TestStartupPins_GivenThePickerAbandoned_ShouldEndAndNotFollowALaterMemberPick(t *testing.T) {
	app := startWithTarget(t, true)
	if app.nav.Active() == nil || app.nav.Active().ID() != "chdir" {
		t.Fatalf("startup did not open the chdir picker")
	}

	app = update(t, app, sdk.NavigateMsg{PluginID: "workspace"})
	if got := app.holder.current.Pins; got.HasAny() {
		t.Errorf("Pins after leaving the picker = %#v, want none", got)
	}
	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if got := app.holder.current.Pins; got.HasAny() {
		t.Errorf("Pins after leaving the picker and picking a member = %#v, want none", got)
	}
}

func TestStartupPins_GivenThePickerPicksAMember_ShouldCarryThemIntoThatMember(t *testing.T) {
	app := startWithTarget(t, true)

	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Pins after the startup pick = %#v, want %#v", got, want)
	}
}

// pinRecordingPlugin records the pins its Context holds when it activates.
type pinRecordingPlugin struct {
	mockPluginWithInit
	context     func() *sdk.Context
	activations []sdk.Pins
}

func (p *pinRecordingPlugin) Activate() tea.Cmd {
	p.activations = append(p.activations, p.context().Pins)
	return nil
}

func newPushedPickerApp(t *testing.T, pins ...string) (App, *pinRecordingPlugin) {
	t.Helper()
	cfg := config.Config{Dir: t.TempDir(), Terraform: config.TerraformConfig{Bin: "terraform"}, Pins: pins}
	plan := &pinRecordingPlugin{}
	plan.mockPlugin = mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	plan.initFn = func(deps *plugin.PluginDeps) tea.Cmd {
		plan.context = deps.Context
		return nil
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", tfuichdir.New, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin { return plan }, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)
	picker, _ := registry.ByID("chdir")
	picker.(*tfuichdir.Plugin).SetMembers([]string{"modules/vpc", "modules/ecs"})
	app := NewApp(cfg, newMockService("default", nil), registry, nil)
	app.Init()
	app = update(t, app, openContextOnStartupMsg{})
	if app.nav.Active() == nil || app.nav.Active().ID() != "chdir" || len(app.nav.Below()) == 0 {
		t.Fatal("startup did not push the chdir picker")
	}
	return app, plan
}

func TestStartupPins_GivenEnterOnThePushedPicker_ShouldCarryThemIntoThatMember(t *testing.T) {
	app, _ := newPushedPickerApp(t, "aws_instance.web")

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = update(t, model.(App), cmd())
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Pins after picking a member = %#v, want %#v", got, want)
	}
}

func TestStartupPins_GivenThePushedPickerLeftForHome_ShouldEndAndNotFollowALaterWorkspaceSwitch(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.Msg
	}{
		{name: "esc", msg: tea.KeyMsg{Type: tea.KeyEsc}},
		{name: "q", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}},
		{name: "deactivate", msg: sdk.DeactivateMsg{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := newPushedPickerApp(t, "aws_instance.web")

			app = update(t, app, tc.msg)
			if app.nav.Active() != nil {
				t.Fatalf("%q is active, want home", app.nav.Active().ID())
			}
			if got := app.holder.current.Pins; got.HasAny() {
				t.Errorf("Pins at home = %#v, want none", got)
			}
			app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: app.holder.current.Chdir, Workspace: sdk.NewWorkspace("staging")})
			if got := app.holder.current.Pins; got.HasAny() {
				t.Errorf("Pins after a workspace switch = %#v, want none", got)
			}
		})
	}
}

func TestStartupPins_GivenPlanTypedInThePicker_ShouldEndBeforePlanActivates(t *testing.T) {
	app, plan := newPushedPickerApp(t, "aws_instance.web")

	for _, key := range ":plan" {
		app = update(t, app, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	}
	app = update(t, app, tea.KeyMsg{Type: tea.KeyEnter})
	if app.nav.Active() == nil || app.nav.Active().ID() != "plan" {
		t.Fatal(":plan did not open Plan")
	}
	if len(plan.activations) != 1 || plan.activations[0].HasAny() {
		t.Errorf("pins at each Plan activation = %#v, want one activation without pins", plan.activations)
	}
}

func TestStartupPins_GivenThePickerReopenedByName_WhenAMemberIsPicked_ShouldNotCarryThem(t *testing.T) {
	app, _ := newPushedPickerApp(t, "aws_instance.web")
	d := &appDriver{app}

	d.typeKeys(":chdir")
	d.press(tea.KeyEnter)
	d.expect(t, "chdir")
	d.drain(d.press(tea.KeyEnter))

	if got := d.app.holder.current; got.Chdir != "modules/vpc" || got.Pins.HasAny() {
		t.Errorf("chdir = %q, pins = %#v, want modules/vpc without pins", got.Chdir, got.Pins)
	}
}

// The startup picker is refused while Risk plans, so its pins stay pending. Leaving a
// later picker clears them, and that resets Output.
func TestStartupPins_GivenAPickerOverRiskOverOutput_WhenOutputIsOpenedByName_ShouldLoadIt(t *testing.T) {
	reads := 0
	svc := listService()
	svc.OutputFn = func(context.Context) (map[string]sdk.OutputValue, error) {
		reads++
		return map[string]sdk.OutputValue{"endpoint": {Name: "endpoint", Value: "https://example.com"}}, nil
	}
	d := newRoutedApp(t, svc, "")
	d.app.startupPins = sdk.Pins{web}
	d.app.holder.current = d.app.startupContext(sdk.WorkspaceDefault)
	d.visit("output")
	hostPlan := d.key('R')
	d.drain(d.send(openContextOnStartupMsg{}))
	d.expect(t, "risk")
	d.drain(hostPlan)
	d.typeKeys(":chdir")
	d.drain(d.press(tea.KeyEnter))
	d.expect(t, "chdir")
	if reads != 1 || !d.app.startupPins.HasAny() {
		t.Fatalf("setup: outputs read %d times, startup pins = %v; want one read and pending pins", reads, d.app.startupPins)
	}

	d.typeKeys(":output")
	d.drain(d.press(tea.KeyEnter))

	d.expect(t, "output")
	if reads != 2 || !strings.Contains(d.screen(), "https://example.com") {
		t.Errorf("outputs read %d times, want 2, screen =\n%s", reads, d.screen())
	}
	if got := d.app.holder.current.Pins; got.HasAny() {
		t.Errorf("Pins after leaving the picker = %#v, want none", got)
	}
}

func TestStartupPins_GivenNoTargets_ShouldNotCarryHandSetPinsIntoAContextSwitch(t *testing.T) {
	app, _ := newStartupPinsApp(t, config.Config{})
	app = update(t, app, sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})

	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: app.holder.current.Chdir, Workspace: sdk.NewWorkspace("staging")})
	if got := app.holder.current.Pins; got.HasAny() {
		t.Errorf("Pins after a workspace switch = %#v, want none: pins die on a context switch", got)
	}
}

func TestStartupPins_GivenHandSetPins_ShouldSurviveEscFromALaterPicker(t *testing.T) {
	app, _ := newPushedPickerApp(t)
	app = update(t, app, sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: sdk.WorkspaceDefault})
	app = update(t, app, sdk.NavigateMsg{PluginID: "plan"})
	app = update(t, app, sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})

	app = update(t, app, sdk.NavigateMsg{PluginID: "chdir"})
	app = update(t, app, tea.KeyMsg{Type: tea.KeyEsc})
	if app.nav.Active() == nil || app.nav.Active().ID() != "plan" {
		t.Fatal("Esc did not return to Plan")
	}
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Pins after Esc from the picker = %#v, want %#v", got, want)
	}
}

func TestStartupPins_GivenAMemberThatNeedsNoPick_ShouldCarryThemIntoIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		chdir   string
		members []string
	}{
		{name: "lone member", members: []string{"modules/vpc"}},
		{name: "-chdir", chdir: "modules/vpc", members: []string{"modules/vpc", "modules/ecs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := plugin.NewRegistry()
			registry.RegisterFactory("chdir", tfuichdir.New, plugin.PluginMeta{Nav: plugin.NavPush})
			registry.Build(nil, nil)
			picker, _ := registry.ByID("chdir")
			picker.(*tfuichdir.Plugin).SetMembers(tc.members)
			cfg := config.Config{
				Dir:       t.TempDir(),
				Chdir:     tc.chdir,
				Terraform: config.TerraformConfig{Bin: "terraform"},
				Pins:      []string{"aws_instance.web"},
			}
			app := NewApp(cfg, newMockService("default", nil), registry, nil)
			app.Init()

			model, cmd := app.Update(openContextOnStartupMsg{})
			app = model.(App)
			if cmd != nil { // the picker names a lone member; -chdir needs no picker
				app = update(t, app, cmd())
			}

			if app.nav.Active() != nil || app.holder.current.Chdir != "modules/vpc" {
				t.Fatalf("active = %v, chdir = %q, want home in modules/vpc", app.nav.Active(), app.holder.current.Chdir)
			}
			if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
				t.Errorf("Pins after startup = %#v, want %#v", got, want)
			}
		})
	}
}
