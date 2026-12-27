package ui

import (
	"reflect"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"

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
	begin(app)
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

	app = update(t, app, workspaceLoaded(app, sdk.WorkspaceDefault))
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

	app = update(t, app, workspaceLoaded(app, sdk.WorkspaceDefault))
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
	begin(app)
	return update(t, app, workspaceLoaded(app, sdk.WorkspaceDefault))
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

func TestStartupPins_GivenThePickerAbandoned_ShouldStayAndNotFollowALaterMemberPick(t *testing.T) {
	app := startWithTarget(t, true)
	if app.nav.Active() == nil || app.nav.Active().ID() != "chdir" {
		t.Fatalf("startup did not open the chdir picker")
	}

	app = update(t, app, sdk.NavigateMsg{PluginID: "workspace"})
	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Pins after leaving the picker = %#v, want %#v", got, want)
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
	registry.RegisterFactory("workspace", tfuiworkspace.New, plugin.PluginMeta{Keybinding: "w", MenuVisible: true, Nav: plugin.NavPush})
	registry.Build(nil, nil)
	picker, _ := registry.ByID("chdir")
	picker.(*tfuichdir.Plugin).SetMembers([]string{"modules/vpc", "modules/ecs"})
	app := NewApp(cfg, newMockService("default", nil), registry, nil)
	begin(app)
	app = update(t, app, workspaceLoaded(app, sdk.WorkspaceDefault))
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

func TestStartupPins_GivenThePushedPickerLeft_WhenTheContextSwitchesLater_ShouldStayUntilThen(t *testing.T) {
	for _, leave := range []struct {
		name string
		do   func(d *appDriver) tea.Cmd
		want string
	}{
		{"esc", func(d *appDriver) tea.Cmd { return d.press(tea.KeyEsc) }, ""},
		{"q", func(d *appDriver) tea.Cmd { return d.key('q') }, ""},
		{"deactivate", func(d *appDriver) tea.Cmd { return d.send(sdk.DeactivateMsg{}) }, ""},
		{":plan", func(d *appDriver) tea.Cmd { return d.open("plan") }, "plan"},
		{":workspace", func(d *appDriver) tea.Cmd { return d.open("workspace") }, "workspace"},
	} {
		for _, later := range []struct {
			name      string
			do        func(d *appDriver)
			chdir     sdk.Chdir
			workspace sdk.Workspace
		}{
			{"member pick", func(d *appDriver) { d.visit("chdir"); d.drain(d.press(tea.KeyEnter)) }, "modules/vpc", sdk.WorkspaceDefault},
			{"workspace switch", func(d *appDriver) {
				d.drain(d.send(sdk.ContextSwitchRequestMsg{Chdir: d.app.holder.current.Chdir, Workspace: sdk.NewWorkspace("staging")}))
			}, "", sdk.NewWorkspace("staging")},
		} {
			t.Run(leave.name+"/"+later.name, func(t *testing.T) {
				app, _ := newPushedPickerApp(t, "aws_instance.web")
				d := &appDriver{app}

				d.drain(leave.do(d))
				d.expect(t, leave.want)
				if got, want := d.app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
					t.Errorf("Pins after leaving the picker = %#v, want %#v", got, want)
				}

				later.do(d)
				if got := d.app.holder.current; got.Chdir != later.chdir || got.Workspace != later.workspace || got.Pins.HasAny() {
					t.Errorf("chdir = %q, workspace = %q, pins = %#v; want %q, %q and no pins", got.Chdir, got.Workspace, got.Pins, later.chdir, later.workspace)
				}
			})
		}
	}
}

func TestStartupPins_GivenPlanTypedInThePicker_ShouldReachPlan(t *testing.T) {
	app, plan := newPushedPickerApp(t, "aws_instance.web")

	for _, key := range ":plan" {
		app = update(t, app, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	}
	app = update(t, app, tea.KeyMsg{Type: tea.KeyEnter})
	if app.nav.Active() == nil || app.nav.Active().ID() != "plan" {
		t.Fatal(":plan did not open Plan")
	}
	if want := []sdk.Pins{{"aws_instance.web"}}; !reflect.DeepEqual(plan.activations, want) {
		t.Errorf("pins at each Plan activation = %#v, want %#v", plan.activations, want)
	}
}

func TestStartupPins_GivenThePickerReopenedByName_WhenAMemberIsPicked_ShouldCarryThem(t *testing.T) {
	app, _ := newPushedPickerApp(t, "aws_instance.web")
	d := &appDriver{app}

	d.typeKeys(":chdir")
	d.press(tea.KeyEnter)
	d.expect(t, "chdir")
	d.drain(d.press(tea.KeyEnter))

	if got := d.app.holder.current; got.Chdir != "modules/vpc" || !reflect.DeepEqual(got.Pins, sdk.Pins{"aws_instance.web"}) {
		t.Errorf("chdir = %q, pins = %#v, want modules/vpc with aws_instance.web", got.Chdir, got.Pins)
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
			drainPolicyAppCommand(&app, app.Init())

			if app.nav.Active() != nil || app.holder.current.Chdir != "modules/vpc" {
				t.Fatalf("active = %v, chdir = %q, want home in modules/vpc", app.nav.Active(), app.holder.current.Chdir)
			}
			if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
				t.Errorf("Pins after startup = %#v, want %#v", got, want)
			}
		})
	}
}
