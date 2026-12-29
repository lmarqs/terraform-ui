package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiblastradius "github.com/lmarqs/terraform-ui/plugins/blastradius"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	tfuicontext "github.com/lmarqs/terraform-ui/plugins/context"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiphantom "github.com/lmarqs/terraform-ui/plugins/phantom"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuirisk "github.com/lmarqs/terraform-ui/plugins/risk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuivalidate "github.com/lmarqs/terraform-ui/plugins/validate"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

const web = "aws_instance.web"

// analysisViews are the views that open from any other view, by their key.
var analysisViews = map[rune]string{'R': "risk", 'P': "phantom", 'B': "blastradius"}

// newRoutedApp returns an App on Home whose plugins have the routing that
// cmd/tfui/registry.go gives them. standalone names the verb's plugin, or is empty.
func newRoutedApp(t *testing.T, svc *sdktest.MockService, standalone string) *appDriver {
	t.Helper()
	registry := plugin.NewRegistry()
	for _, r := range []struct {
		id      string
		factory func(terraform.Service) plugin.Plugin
		meta    plugin.PluginMeta
	}{
		{"context", tfuicontext.New, plugin.PluginMeta{Keybinding: "C", MenuVisible: true}},
		{"state", tfuistate.New, plugin.PluginMeta{Keybinding: "s", MenuVisible: true}},
		{"plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true}},
		{"apply", tfuiapply.New, plugin.PluginMeta{Keybinding: "a"}},
		{"workspace", tfuiworkspace.New, plugin.PluginMeta{Keybinding: "w", MenuVisible: true, Nav: plugin.NavPush}},
		{"output", tfuioutput.New, plugin.PluginMeta{Keybinding: "o", MenuVisible: true}},
		{"validate", tfuivalidate.New, plugin.PluginMeta{Keybinding: "v", MenuVisible: true}},
		{"init", tfuiinit.New, plugin.PluginMeta{Keybinding: "i", MenuVisible: true}},
		{"risk", tfuirisk.New, plugin.PluginMeta{Keybinding: "R", MenuVisible: true, Nav: plugin.NavSwitch}},
		{"phantom", tfuiphantom.New, plugin.PluginMeta{Keybinding: "P", MenuVisible: true, Nav: plugin.NavSwitch}},
		{"blastradius", tfuiblastradius.New, plugin.PluginMeta{Keybinding: "B", MenuVisible: true, Nav: plugin.NavSwitch}},
		{"chdir", tfuichdir.New, plugin.PluginMeta{Nav: plugin.NavPush}},
		{"taint", tfuitaint.New, plugin.PluginMeta{Nav: plugin.NavPush}},
		{"untaint", tfuitaint.NewUntaint, plugin.PluginMeta{Nav: plugin.NavPush}},
		{"import", tfuiimport.New, plugin.PluginMeta{Nav: plugin.NavPush}},
		{"forceunlock", tfuiforceunlock.New, plugin.PluginMeta{Nav: plugin.NavPush}},
		{"version", tfuiversion.New, plugin.PluginMeta{Nav: plugin.NavPush}},
	} {
		registry.RegisterFactory(r.id, r.factory, r.meta)
	}
	registry.Build(svc, nil)
	chdir, _ := registry.ByID("chdir")
	chdir.(*tfuichdir.Plugin).SetMembers([]string{".", "next"})
	var sc *StandaloneConfig
	if standalone != "" {
		sc = &StandaloneConfig{PluginID: standalone}
	}
	d := &appDriver{NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil, sc)}
	begin(d.app)
	d.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	return d
}

// listService plans and lists two resources, and has two workspaces.
func listService() *sdktest.MockService {
	return &sdktest.MockService{
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return changes(web, "aws_s3_bucket.data"), nil
		},
		StateListFn: func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
			return resources(web, "aws_s3_bucket.data"), ctx.Err()
		},
		ShowFn: func(ctx context.Context, _ sdk.InstanceKey) (sdk.ResourceDetail, error) {
			return sdk.ResourceDetail{Text: "requested details"}, ctx.Err()
		},
		WorkspaceFn:     func(context.Context) (string, error) { return "default", nil },
		WorkspaceListFn: func(context.Context) ([]string, error) { return []string{"default", "staging"}, nil },
	}
}

// drain runs cmd and what follows from it to the end.
func (d *appDriver) drain(cmd tea.Cmd) { drainPolicyAppCommand(&d.app, cmd) }

// visit opens a view and waits until it has loaded.
func (d *appDriver) visit(id string) { d.drain(d.open(id)) }

func (d *appDriver) screen() string { return ansi.Strip(d.app.View()) }

// expect fails the test unless the view with this ID is active; "" is Home.
func (d *appDriver) expect(t *testing.T, id string) {
	t.Helper()
	active := ""
	if d.app.nav.Active() != nil {
		active = d.app.nav.Active().ID()
	}
	if active != id {
		t.Fatalf("active view = %q, want %q (error %q)", active, id, d.app.commandError)
	}
}

func TestSwitchView_GivenAPinnedView_WhenEscPressed_ShouldReturnToItWithThePin(t *testing.T) {
	for _, id := range []string{"plan", "state"} {
		for key, analysis := range analysisViews {
			t.Run(id+"/"+analysis, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit(id)
				d.pin(web)
				d.drain(d.press(tea.KeyCtrlR))
				before := d.screen()

				d.drain(d.key(key))
				d.expect(t, analysis)
				d.drain(d.press(tea.KeyEsc))

				d.expect(t, id)
				if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
					t.Errorf("pins = %v, want the pin kept", pins)
				}
				if after := d.screen(); after != before {
					t.Errorf("screen =\n%s\nwant\n%s", after, before)
				}
			})
		}
	}
}

func TestSwitchView_GivenAPlanThatPrunedAPin_WhenTheUserReturns_ShouldKeepThePlanCurrent(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.pin(web, "aws_instance.gone")
	d.drain(d.press(tea.KeyCtrlR))
	if !d.app.review.Targeted() || d.app.holder.current.Pins.Contains("aws_instance.gone") {
		t.Fatal("setup: the plan pruned no pin")
	}

	d.drain(d.key('R'))
	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "plan")
	if !d.app.review.Targeted() {
		t.Error("returning ended the pruned scope")
	}
	d.drain(d.key('a'))
	d.expect(t, "apply")
}

func TestSwitchView_GivenAnAnalysisViewOverPlan_WhenAnotherOpens_ShouldReturnToPlan(t *testing.T) {
	for first := range analysisViews {
		for second, id := range analysisViews {
			if first == second {
				continue
			}
			t.Run(string([]rune{first, second}), func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("plan")
				d.drain(d.key(first))

				d.drain(d.key(second))
				d.expect(t, id)
				d.drain(d.press(tea.KeyEsc))

				d.expect(t, "plan")
			})
		}
	}
}

func TestSwitchView_GivenRiskOverPlan_WhenQPressed_ShouldGoHomeWithThePins(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.pin(web)
	d.drain(d.press(tea.KeyCtrlR))
	d.drain(d.key('R'))
	d.expect(t, "risk")

	d.drain(d.key('q'))

	d.expect(t, "")
	if pins := d.app.holder.current.Pins; len(d.app.nav.Below()) != 0 || !slices.Equal(pins, sdk.Pins{web}) {
		t.Errorf("return path = %v, pins = %v; want no path and the pin kept", d.app.nav.Below(), pins)
	}
}

func TestSwitchView_GivenAnalysisViewsOpenedFromHome_WhenEscPressed_ShouldGoHome(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.drain(d.key('R'))
	d.drain(d.key('B'))
	d.expect(t, "blastradius")

	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "")
}

func TestSwitchView_GivenRisk_WhenRPressed_ShouldChangeNothing(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.drain(d.key('R'))
	before := d.screen()

	if cmd := d.key('R'); cmd != nil {
		t.Errorf("R in Risk started %T", firstResult(cmd))
	}

	d.expect(t, "risk")
	if d.screen() != before || len(d.app.nav.Below()) != 1 {
		t.Errorf("return path = %v, screen =\n%s\nwant\n%s", d.app.nav.Below(), d.screen(), before)
	}
}

func TestSwitchView_GivenApplyConfirming_WhenAnAnalysisKeyIsPressed_ShouldKeepTheConfirmation(t *testing.T) {
	for key := range analysisViews {
		d := newRoutedApp(t, listService(), "")
		d.visit("plan")
		d.drain(d.key('a'))

		d.drain(d.key(key))

		d.expect(t, "apply")
		if !d.app.nav.Active().(*tfuiapply.Plugin).IsConfirming() {
			t.Errorf("%c ended the confirmation", key)
		}
	}
}

func TestSwitchView_GivenPlanRunning_WhenRPressed_ShouldRefuse(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.open("plan")

	d.key('R')

	d.expect(t, "plan")
	if !strings.Contains(d.app.commandError, "plan is running") {
		t.Errorf("commandError = %q, want the refusal", d.app.commandError)
	}
}

func TestSwitchView_GivenStandalonePlan_WhenAnAnalysisKeyIsPressed_ShouldStay(t *testing.T) {
	d := newRoutedApp(t, listService(), "plan")
	d.drain(d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault)))
	before := d.screen()

	for key := range analysisViews {
		d.drain(d.key(key))

		d.expect(t, "plan")
		if d.screen() != before {
			t.Errorf("%c changed the screen to\n%s", key, d.screen())
		}
	}
}

func TestSwitchView_GivenStateLoading_WhenTheUserReturns_ShouldShowWhatItLoaded(t *testing.T) {
	for _, tc := range []struct {
		name string
		load func(d *appDriver) tea.Cmd
		want string
	}{
		{"list", func(d *appDriver) tea.Cmd { return d.open("state") }, "aws_s3_bucket.data"},
		{"details", func(d *appDriver) tea.Cmd { d.visit("state"); return d.press(tea.KeyEnter) }, "requested details"},
	} {
		for _, late := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/late=%t", tc.name, late), func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				request := tc.load(d)
				d.key('R')
				d.expect(t, "risk")

				if !late {
					d.follow(request)
				}
				resumed := d.follow(d.press(tea.KeyEsc))
				d.expect(t, "state")
				if late {
					if resumed == nil {
						t.Fatal("the loading view gets no tick, so its clock stands still")
					}
					if _, ok := resumed().(sdkui.TimerTickMsg); !ok {
						t.Fatal("returning to the loading view does not resume its clock")
					}
					d.follow(request)
				}

				if !strings.Contains(d.screen(), tc.want) {
					t.Errorf("screen =\n%s\nwant %q", d.screen(), tc.want)
				}
			})
		}
	}
}

// leaveCovered are the ways to leave for good while an analysis view covers another.
var leaveCovered = map[string]func(d *appDriver){
	"q":         func(d *appDriver) { d.key('q') },
	"C":         func(d *appDriver) { d.key('C') },
	":validate": func(d *appDriver) { d.open("validate") },
}

func TestSwitchView_GivenTheWorkspacePickerWorks_WhenRiskIsOpened_ShouldRefuseAndSwitchTheContext(t *testing.T) {
	for name, openRisk := range map[string]func(d *appDriver) tea.Cmd{
		"R":     func(d *appDriver) tea.Cmd { return d.key('R') },
		":risk": func(d *appDriver) tea.Cmd { return d.open("risk") },
	} {
		for _, selects := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeyRunes, Runes: []rune{'s'}}} {
			t.Run(name+"/"+selects.String(), func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("workspace")
				d.key('j')
				selecting := d.send(selects)

				if cmd := openRisk(d); cmd != nil {
					t.Errorf("the refused switch started %T", firstResult(cmd))
				}

				d.expect(t, "workspace")
				if got := d.app.commandError; !strings.Contains(got, "workspace is running") || !strings.Contains(got, "navigate:risk") {
					t.Errorf("commandError = %q, want what loads and what was blocked", got)
				}
				d.drain(selecting)
				if got := d.app.holder.current.Workspace.String(); got != "staging" {
					t.Errorf("Context workspace = %q, want the one terraform selected", got)
				}
			})
		}
	}
}

func TestSwitchView_GivenTheContextSwitchIsStillToCome_WhenRPressed_ShouldRefuse(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("workspace")
	d.key('j')
	request := d.follow(d.press(tea.KeyEnter))

	d.key('R')

	d.expect(t, "workspace")
	if d.app.commandError == "" {
		t.Error("R is refused without a message")
	}
	d.drain(request)
	if got := d.app.holder.current.Workspace.String(); got != "staging" {
		t.Errorf("Context workspace = %q, want the one terraform selected", got)
	}
}

// pickerLoads leave the workspace picker loading its list, with no change under way.
var pickerLoads = map[string]func(d *appDriver) tea.Cmd{
	"first load": func(d *appDriver) tea.Cmd { return d.open("workspace") },
	"ctrl+r": func(d *appDriver) tea.Cmd {
		d.visit("workspace")
		return d.press(tea.KeyCtrlR)
	},
	"after a delete": func(d *appDriver) tea.Cmd {
		d.visit("workspace")
		d.key('j')
		return d.follow(pickerChanges["d"](d))
	},
}

func TestSwitchView_GivenTheWorkspaceListLoads_WhenAnAnalysisViewCoversIt_ShouldFillThePickerBelow(t *testing.T) {
	for load, start := range pickerLoads {
		for key, analysis := range analysisViews {
			for _, byCommand := range []bool{false, true} {
				for _, late := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/command=%t/late=%t", load, analysis, byCommand, late), func(t *testing.T) {
						svc := listService()
						plans := planCounter(svc)
						d := newRoutedApp(t, svc, "")
						d.visit("plan") // the analysis views reuse this plan
						loading := start(d)

						if byCommand {
							d.visit(analysis)
						} else {
							d.drain(d.key(key))
						}
						d.expect(t, analysis)
						covering := d.screen()
						if !late {
							d.drain(loading)
							d.expect(t, analysis)
							if d.screen() != covering {
								t.Errorf("the list changed the screen to\n%s\nwant\n%s", d.screen(), covering)
							}
						}
						back := d.follow(d.press(tea.KeyEsc))
						if late {
							d.drain(loading)
						}
						d.drain(back)

						d.expect(t, "workspace")
						if view := d.screen(); !strings.Contains(view, "Current:") || !strings.Contains(view, "staging") {
							t.Errorf("screen =\n%s\nwant the list", view)
						}
						if *plans != 1 {
							t.Errorf("%d plans ran, want only the first", *plans)
						}
						if got := d.app.holder.current.Workspace.String(); got != "default" {
							t.Errorf("Context workspace = %q, want it unchanged", got)
						}
					})
				}
			}
		}
	}
}

// The list is up after s, or loads again after a creation, but the Context has yet
// to follow.
func TestSwitchView_GivenTheListLoadsAfterAChange_WhenAnAnalysisViewIsOpened_ShouldRefuse(t *testing.T) {
	for _, change := range []string{"s", "n"} {
		for key, analysis := range analysisViews {
			t.Run(change+"/"+analysis, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("workspace")
				d.key('j')
				following := d.follow(pickerChanges[change](d))

				d.drain(d.key(key))

				d.expect(t, "workspace")
				if got := d.app.commandError; !strings.Contains(got, "workspace is running") {
					t.Errorf("commandError = %q, want what runs", got)
				}
				d.drain(following)
				if got := d.app.holder.current.Workspace.String(); got != "staging" {
					t.Errorf("Context workspace = %q, want the one terraform selected", got)
				}
			})
		}
	}
}

func TestSwitchView_GivenRiskOverState_WhenWorkspaceOpensByCommand_ShouldKeepBothBelowIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.visit("risk")
	d.visit("workspace")

	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "risk")
	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "state")
}

func TestSwitchView_GivenTheWorkspacePickerIsIdle_WhenRPressed_ShouldReturnToIt(t *testing.T) {
	for name, err := range map[string]error{"list": nil, "error": errors.New("list failed")} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			list := svc.WorkspaceListFn
			svc.WorkspaceListFn = func(ctx context.Context) ([]string, error) {
				names, _ := list(ctx)
				return names, err
			}
			d := newRoutedApp(t, svc, "")
			d.visit("workspace")
			before := d.screen()

			d.drain(d.key('R'))
			d.expect(t, "risk")
			d.drain(d.press(tea.KeyEsc))

			d.expect(t, "workspace")
			if d.screen() != before {
				t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
			}
		})
	}
}

func TestSwitchView_GivenAnInitFormTheUserFilledIn_WhenTheUserReturns_ShouldKeepTheField(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("init")
	d.press(tea.KeySpace)
	before := d.screen()
	if !strings.Contains(before, "[x]") {
		t.Fatalf("setup: the form has no changed field:\n%s", before)
	}

	d.drain(d.key('R'))
	d.expect(t, "risk")
	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "init")
	if d.screen() != before {
		t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
	}
}

func TestSwitchView_GivenAPlanThatWouldRunAgain_WhenTheUserReturns_ShouldNotRunTerraform(t *testing.T) {
	for name, prepare := range map[string]func(d *appDriver, svc *sdktest.MockService){
		"failed": func(d *appDriver, svc *sdktest.MockService) {
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
				return nil, errors.New("plan failed")
			}
			d.drain(d.press(tea.KeyCtrlR))
		},
		"stale":   func(d *appDriver, _ *sdktest.MockService) { d.pin(web) },
		"details": func(d *appDriver, _ *sdktest.MockService) { d.pin(web); d.press(tea.KeyEnter) },
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			prepare(d, svc)
			before := d.screen()
			d.drain(d.key('R'))
			d.expect(t, "risk")
			plans := len(svc.PlanCalls)

			d.drain(d.press(tea.KeyEsc))

			d.expect(t, "plan")
			if d.screen() != before {
				t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
			}
			if got := len(svc.PlanCalls); got != plans {
				t.Errorf("returning ran %d plans", got-plans)
			}
		})
	}
}

func TestSwitchView_GivenPinsAndAHostPlanTheUserLeft_WhenItEnds_ShouldKeepThePins(t *testing.T) {
	for key, analysis := range analysisViews {
		for name, err := range map[string]error{"planned": nil, "failed": errors.New("plan failed")} {
			t.Run(analysis+"/"+name, func(t *testing.T) {
				svc := listService()
				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return changes(web), err }
				d := newRoutedApp(t, svc, "")
				d.visit("state")
				d.pin(web)
				run := d.key(key)
				d.expect(t, analysis)
				d.drain(d.key('q'))
				d.expect(t, "")

				d.drain(run)

				if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) || d.app.commandError != "" {
					t.Errorf("pins = %v, commandError = %q once the plan ended; want the pin kept and no error", pins, d.app.commandError)
				}
			})
		}
	}
}

func TestSwitchView_GivenAHostPlanTheUserLeft_WhenAnEarlierOneEnds_ShouldNotReportARefusal(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.pin(web)
	earlier := d.key('R')
	d.expect(t, "risk")
	d.drain(d.press(tea.KeyEsc))
	running := d.key('P')
	d.drain(d.key('q'))
	d.key('j')

	d.follow(earlier)

	if d.app.commandError != "" {
		t.Errorf("commandError = %q for a key the user did not press", d.app.commandError)
	}
	d.drain(running)
	if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
		t.Errorf("pins = %v, want the pin kept once the running plan ended", pins)
	}
}

// Risk's plan runs on after q, as it does from any other place.
func TestSwitchView_GivenRiskReopenedFromThePicker_WhenQPressed_ShouldLeaveItsHostPlanRunning(t *testing.T) {
	svc := listService()
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return nil, errors.New("plan failed")
	}
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.drain(d.key('R'))
	d.visit("workspace")
	d.key('R')
	d.expect(t, "risk")
	risk := d.app.nav.Active().(*tfuirisk.Plugin)
	if risk.Status() != sdk.StatusLoading {
		t.Fatal("setup: Risk runs no host plan")
	}

	d.key('q')

	d.expect(t, "")
	if risk.Status() != sdk.StatusLoading {
		t.Error("q cancelled the host plan")
	}
}

func TestSwitchView_GivenAnAnalysisViewBelowThePicker_WhenItsKeyIsPressed_ShouldReturnToIt(t *testing.T) {
	for key, analysis := range analysisViews {
		for _, open := range []string{"key", "command"} {
			t.Run(analysis+"/"+open, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("state")
				d.drain(d.key(key))
				before := d.screen()
				d.visit("workspace")
				d.key('j')
				d.key('d') // a confirmation that must not wait in the picker

				if open == "key" {
					d.drain(d.key(key))
				} else {
					d.visit(analysis)
				}

				d.expect(t, analysis)
				if d.screen() != before {
					t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
				}
				d.drain(d.press(tea.KeyEsc))
				d.expect(t, "state")
				d.visit("workspace")
				if strings.Contains(d.screen(), "Delete workspace") {
					t.Errorf("screen =\n%s\nwant the picker's list", d.screen())
				}
			})
		}
	}
}

func TestSwitchView_GivenTheContextSwitchedUnderRisk_WhenTheUserReturns_ShouldLoadTheView(t *testing.T) {
	for _, id := range []string{"plan", "state", "validate", "init", "context"} {
		t.Run(id, func(t *testing.T) {
			address := "aws_instance.default"
			svc := listService()
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return changes(address), nil }
			svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
				return resources(address), nil
			}
			svc.ValidateFn = func(context.Context) ([]sdk.Diagnostic, error) {
				return []sdk.Diagnostic{{Severity: "error", Summary: address}}, nil
			}
			svc.WorkspaceSelectFn = func(context.Context, string) error { address = "aws_instance.staging"; return nil }
			want := map[string]string{"plan": "aws_instance.staging", "state": "aws_instance.staging", "validate": "aws_instance.staging", "init": "Run terraform init", "context": "staging"}[id]
			d := newRoutedApp(t, svc, "")
			d.visit(id)
			d.drain(d.key('R'))
			d.visit("workspace")
			d.key('j')
			d.drain(d.press(tea.KeyEnter))
			d.expect(t, "risk")

			d.drain(d.press(tea.KeyEsc))

			d.expect(t, id)
			view := ansi.Strip(d.app.nav.Active().View(120, 24))
			if !strings.Contains(view, want) || strings.Contains(view, "aws_instance.default") {
				t.Errorf("view =\n%s\nwant %q", view, want)
			}
		})
	}
}

func TestSwitchView_GivenAValidationUnderRisk_WhenTheContextSwitchesBeforeItEnds_ShouldShowOnlyTheNewOne(t *testing.T) {
	for _, arrives := range []string{"before esc", "while the new one runs", "after the new one"} {
		t.Run(arrives, func(t *testing.T) {
			svc := listService()
			summary := "old directory"
			svc.ValidateFn = func(context.Context) ([]sdk.Diagnostic, error) {
				return []sdk.Diagnostic{{Severity: "error", Summary: summary}}, nil
			}
			d := newRoutedApp(t, svc, "")
			d.visit("plan") // Risk reuses this plan, so it holds no lock
			old := firstResult(d.open("validate"))
			summary = "new directory"
			d.key('R')
			d.expect(t, "risk")
			d.visit("workspace")
			d.key('j')
			d.drain(d.press(tea.KeyEnter))
			d.expect(t, "risk")

			if arrives == "before esc" {
				d.send(old)
			}
			entry := d.follow(d.press(tea.KeyEsc))
			d.expect(t, "validate")
			if arrives == "while the new one runs" {
				d.send(old)
			}
			d.drain(entry)
			if arrives == "after the new one" {
				d.send(old)
			}

			if screen := d.screen(); !strings.Contains(screen, "new directory") || strings.Contains(screen, "old directory") {
				t.Errorf("screen =\n%s\nwant only the new directory's diagnostics", screen)
			}
		})
	}
}

func TestSwitchView_GivenAValidationUnderRisk_WhenTheUserLeavesRiskAndReturns_ShouldShowItsDiagnosticsAndValidateOnce(t *testing.T) {
	for exit, leave := range map[string]func(d *appDriver){
		"q":      func(d *appDriver) { d.key('q') },
		"C":      func(d *appDriver) { d.key('C') },
		":state": func(d *appDriver) { d.open("state") },
	} {
		t.Run(exit, func(t *testing.T) {
			svc, runs := listService(), 0
			svc.ValidateFn = func(ctx context.Context) ([]sdk.Diagnostic, error) {
				runs++
				return []sdk.Diagnostic{{Severity: "error", Summary: "Missing argument"}}, ctx.Err()
			}
			d := newRoutedApp(t, svc, "")
			d.visit("plan") // Risk reuses this plan, so it holds no lock
			validation := d.open("validate")
			d.key('R')
			d.expect(t, "risk")

			leave(d)
			entry := d.open("validate")
			d.follow(validation)
			d.drain(entry)

			d.expect(t, "validate")
			if screen := d.screen(); runs != 1 || !strings.Contains(screen, "Missing argument") {
				t.Errorf("terraform validated %d times, screen =\n%s\nwant once and its diagnostics", runs, screen)
			}
		})
	}
}

func TestSwitchView_GivenDetailsThatArrivedUnderRisk_WhenTheUserLeavesRisk_ShouldOpenStateOnItsList(t *testing.T) {
	for exit, leave := range leaveCovered {
		t.Run(exit, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("plan") // Risk reuses this plan, so it holds no lock
			d.visit("state")
			details := d.press(tea.KeyEnter)
			d.key('R')
			d.expect(t, "risk")
			d.follow(details)

			leave(d)
			d.visit("state")

			d.expect(t, "state")
			if screen := d.screen(); strings.Contains(screen, "requested details") || !strings.Contains(screen, "aws_s3_bucket.data") {
				t.Errorf("screen =\n%s\nwant the list", screen)
			}
		})
	}
}

func TestSwitchView_GivenADeleteConfirmationUnderRisk_WhenTheUserLeavesRisk_ShouldDisarmIt(t *testing.T) {
	for exit, leave := range leaveCovered {
		t.Run(exit, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan") // Risk reuses this plan, so it holds no lock
			d.visit("workspace")
			d.key('j')
			d.key('d')
			if depth := d.app.nav.Active().(sdk.Stackable).Stack().Depth(); depth != 2 {
				t.Fatalf("setup: stack depth = %d, want the confirmation open", depth)
			}
			d.key('R')
			d.expect(t, "risk")

			leave(d)
			d.visit("workspace")
			d.expect(t, "workspace")
			d.drain(d.key('y'))

			if got := svc.WorkspaceDeleteCalls; len(got) != 0 {
				t.Errorf("y deleted %v from a list that shows no confirmation", got)
			}
		})
	}
}

func TestSwitchView_GivenAViewInTheReturnPath_WhenItIsOpenedAgain_ShouldReturnToItOnce(t *testing.T) {
	for _, tc := range []struct {
		open []string // the last one is opened again
		back []string // where Esc leads from it
	}{
		{open: []string{"workspace", "risk", "workspace"}, back: []string{""}},
		{open: []string{"state", "risk", "state"}, back: []string{""}},
		{open: []string{"state", "workspace", "chdir", "workspace"}, back: []string{"state", ""}},
		{open: []string{"state", "workspace", "workspace"}, back: []string{"state", ""}},
		{open: []string{"plan", "blastradius", "chdir", "plan"}, back: []string{""}},
		{open: []string{"context", "chdir", "risk", "context"}, back: []string{""}},
	} {
		t.Run(strings.Join(tc.open, " "), func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			for _, id := range tc.open {
				d.visit(id)
				d.expect(t, id)
			}
			for _, id := range tc.back {
				d.drain(d.press(tea.KeyEsc))
				d.expect(t, id)
			}
		})
	}
}

func TestSwitchView_GivenDetailsUnderRisk_WhenTheirViewIsOpenedAgain_ShouldKeepThem(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.drain(d.press(tea.KeyEnter))
	before := d.screen()
	d.drain(d.key('R'))

	d.visit("state")

	if view := d.screen(); view != before {
		t.Errorf("screen =\n%s\nwant the details\n%s", view, before)
	}
}

func TestSwitchView_GivenAConfirmationInThePicker_WhenRiskAndThePickerAreReopened_ShouldKeepIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("workspace")
	d.key('j')
	d.key('d')
	d.drain(d.key('R'))
	d.visit("workspace")
	d.drain(d.key('R'))

	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "workspace")
	if view := d.screen(); !strings.Contains(view, `Delete workspace "staging"?`) {
		t.Errorf("screen =\n%s\nwant the confirmation Risk covered", view)
	}
}

func TestSwitchView_GivenAnEditedInitForm_WhenInitIsOpenedAgainUnderRisk_ShouldKeepTheField(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("init")
	d.press(tea.KeySpace)
	before := d.screen()
	if !strings.Contains(before, "[x]") {
		t.Fatalf("setup: the form has no changed field:\n%s", before)
	}
	d.drain(d.key('R'))
	d.expect(t, "risk")

	d.visit("init")

	d.expect(t, "init")
	if d.screen() != before {
		t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
	}
}

func TestSwitchView_GivenAPinnedPlan_WhenPlanIsOpenedAgainUnderRisk_ShouldShowItWithoutPlanning(t *testing.T) {
	for name, details := range map[string]bool{"list": false, "details": true} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.pin(web)
			if details {
				d.openDetails(t, web)
			}
			before := d.screen()
			d.drain(d.key('R'))
			d.expect(t, "risk")
			plans := len(svc.PlanCalls)
			p, _ := d.app.registry.ByID("plan")
			plan := p.(*tfuiplan.Plugin)
			old := plan.Assessment()

			d.visit("plan")

			d.expect(t, "plan")
			if d.screen() != before {
				t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
			}
			if got := len(svc.PlanCalls); got != plans {
				t.Errorf(":plan ran %d plans, want none", got-plans)
			}
			if now := plan.Assessment(); now == nil || now == old {
				t.Error(":plan did not assess the plan again, so an edited risk policy would not show")
			}
		})
	}
}

// Asking for a plan by name gets a new one if the one below Risk failed or no longer
// describes the configuration or the state.
func TestSwitchView_GivenAFailedOrInvalidatedPlan_WhenPlanIsOpenedAgainUnderRisk_ShouldPlanOnce(t *testing.T) {
	invalidate := func(d *appDriver, _ *sdktest.MockService) { d.deliver(sdk.PlanInvalidatedEvent{}) }
	for name, prepare := range map[string]func(d *appDriver, svc *sdktest.MockService){
		"failed": func(d *appDriver, svc *sdktest.MockService) {
			plan := svc.PlanFn
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
				return nil, errors.New("plan failed")
			}
			d.drain(d.press(tea.KeyCtrlR))
			svc.PlanFn = plan
		},
		"invalidated":            invalidate,
		"invalidated and pinned": func(d *appDriver, svc *sdktest.MockService) { invalidate(d, svc); d.pin(web) },
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			prepare(d, svc)
			d.drain(d.key('R'))
			d.expect(t, "risk")
			plans := len(svc.PlanCalls)

			d.visit("plan")

			d.expect(t, "plan")
			if got := len(svc.PlanCalls) - plans; got != 1 {
				t.Errorf(":plan ran %d plans, want 1", got)
			}
			if view := d.screen(); !strings.Contains(view, web) {
				t.Errorf("screen =\n%s\nwant the new plan", view)
			}

			d.drain(d.key('R'))
			plans = len(svc.PlanCalls)
			d.visit("plan")
			if got := len(svc.PlanCalls) - plans; got != 0 {
				t.Errorf(":plan over the new plan ran %d plans, want none", got)
			}
		})
	}
}

func TestSwitchView_GivenAFailedStateList_WhenStateIsOpenedAgainUnderRisk_ShouldLoadIt(t *testing.T) {
	svc := listService()
	list := svc.StateListFn
	svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, errors.New("list failed")
	}
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	if view := d.screen(); !strings.Contains(view, "list failed") {
		t.Fatalf("setup: screen =\n%s\nwant the failure", view)
	}
	d.drain(d.key('R'))
	d.expect(t, "risk")
	svc.StateListFn = list

	d.visit("state")

	d.expect(t, "state")
	if view := d.screen(); !strings.Contains(view, web) {
		t.Errorf("screen =\n%s\nwant the list", view)
	}
}

// Apply's confirmation and the Taint and Untaint verbs are steps of a workflow, which
// an analysis view must neither cover nor end.
func TestSwitchView_GivenAConfirmationOrItsResult_WhenAnAnalysisKeyIsPressed_ShouldDoNothing(t *testing.T) {
	for _, step := range []struct {
		view, from, key, answer string
		calls                   func(svc *sdktest.MockService) int
	}{
		{"apply", "plan", "a", "", func(svc *sdktest.MockService) int { return len(svc.ApplyCalls) }},
		{"taint", "state", "t", "", func(svc *sdktest.MockService) int { return len(svc.TaintCalls) }},
		{"untaint", "state", "T", "", func(svc *sdktest.MockService) int { return len(svc.UntaintCalls) }},
		{"apply", "plan", "a", "y", nil},
		{"taint", "state", "t", "y", nil},
		{"untaint", "state", "T", "y", nil},
	} {
		for key, analysis := range analysisViews {
			t.Run(step.view+step.answer+"/"+analysis, func(t *testing.T) {
				svc := listService()
				plans := planCounter(svc)
				d := newRoutedApp(t, svc, "")
				d.visit(step.from)
				d.drain(d.key([]rune(step.key)[0]))
				if step.answer != "" {
					d.drain(d.key('y'))
				}
				d.expect(t, step.view)
				before, planned := d.screen(), *plans

				d.drain(d.key(key))

				d.expect(t, step.view)
				if d.screen() != before || *plans != planned {
					t.Errorf("%d plans ran, screen =\n%s\nwant none and\n%s", *plans-planned, d.screen(), before)
				}
				if step.calls != nil {
					d.drain(d.key('y'))
					if got := step.calls(svc); got != 1 {
						t.Errorf("y ran %d operations, want the one it was asked about", got)
					}
				}
			})
		}
	}
}

func TestSwitchView_GivenApplysConfirmation_WhenAnAnalysisViewOpensByCommand_ShouldForgetTheReviewedPlan(t *testing.T) {
	for _, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.drain(d.key('a'))
			d.expect(t, "apply")

			d.visit(analysis)
			d.expect(t, analysis)
			d.drain(d.press(tea.KeyEsc))
			d.expect(t, "")
			d.visit("apply")
			d.drain(d.key('y'))

			if len(svc.ApplyCalls) != 0 {
				t.Errorf("applies = %+v, want none after leaving the confirmation", svc.ApplyCalls)
			}
		})
	}
}

// assessableService is listService with a plan complete enough to assess.
func assessableService() *sdktest.MockService {
	const resource = `{"address":"terraform_data.new","mode":"managed","type":"terraform_data","name":"new","provider_name":"terraform.io/builtin/terraform","change":{"actions":["create"],"before":null,"after":{"input":"a"},"after_unknown":{}}}`
	svc := listService()
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return terraform.LoadPlan([]byte(effectsDoc([]string{resource})))
	}
	return svc
}

// hintBar returns the screen's last row.
func (d *appDriver) hintBar() string {
	rows := strings.Split(strings.TrimRight(d.screen(), "\n"), "\n")
	return rows[len(rows)-1]
}

func TestSwitchView_GivenALoadedAnalysisView_ShouldHintEscOnlyWhenItReturnsToAView(t *testing.T) {
	for key, id := range analysisViews {
		other := 'R'
		if key == other {
			other = 'P'
		}
		for _, tc := range []struct {
			name, from string
			keys       []rune
		}{
			{"over State", "state", []rune{key}},
			{"replacing another over State", "state", []rune{other, key}},
			{"from Home", "", []rune{key}},
		} {
			t.Run(id+"/"+tc.name, func(t *testing.T) {
				d := newRoutedApp(t, assessableService(), "")
				if tc.from != "" {
					d.visit(tc.from)
				}
				for _, k := range tc.keys {
					d.drain(d.key(k))
				}
				d.expect(t, id)

				bar := d.hintBar()
				back, home := strings.Index(bar, "Esc back"), strings.Index(bar, "q home")
				switch {
				case home < 0:
					t.Errorf("hint bar = %q, want q home", bar)
				case tc.from == "" && back >= 0:
					t.Errorf("hint bar = %q, want no Esc back without a view to return to", bar)
				case tc.from != "" && (back < 0 || back > home):
					t.Errorf("hint bar = %q, want Esc back before q home", bar)
				}

				d.drain(d.press(tea.KeyEsc))
				d.expect(t, tc.from)
			})
		}
	}
}

func TestSwitchView_GivenRiskDetailsOverState_ShouldHintEscOnce(t *testing.T) {
	d := newRoutedApp(t, assessableService(), "")
	d.visit("state")
	d.drain(d.key('R'))
	list := d.screen()

	d.drain(d.press(tea.KeyEnter))

	if d.screen() == list {
		t.Fatalf("setup: Enter opened no details; screen =\n%s", list)
	}
	if bar := d.hintBar(); strings.Count(bar, "Esc") != 1 || !strings.Contains(bar, "Esc back") {
		t.Errorf("hint bar = %q, want Esc back once", bar)
	}
}

func TestSwitchView_GivenALoneMemberChosen_WhenWorkspaceOpensFirst_ShouldKeepItAndLoadTheNewDirectory(t *testing.T) {
	svc, next := memberServices()
	next.WorkspaceListFn = func(context.Context) ([]string, error) { return []string{"default", "next-workspace"}, nil }
	d := newRoutedApp(t, svc, "")
	chdir, _ := d.app.registry.ByID("chdir")
	chdir.(*tfuichdir.Plugin).SetMembers([]string{"next"})
	d.visit("state")
	chosen := d.open("chdir")
	d.visit("workspace")

	d.drain(chosen)

	d.expect(t, "workspace")
	if got := d.app.holder.current.Chdir; got != "next" {
		t.Errorf("Context chdir = %q, want the chosen member", got)
	}
	if screen := d.screen(); !strings.Contains(screen, "next-workspace") || strings.Contains(screen, "Loading") {
		t.Errorf("screen =\n%s\nwant the new directory's workspaces", screen)
	}
}

func TestSwitchView_GivenALoneMemberChosen_WhenEscPressedInTheWorkspaceOpenedFirst_ShouldNotReturnToThePicker(t *testing.T) {
	svc, next := memberServices()
	current, listed := "default", ""
	next.WorkspaceFn = func(context.Context) (string, error) { return current, nil }
	next.WorkspaceSelectFn = func(_ context.Context, name string) error {
		current = name
		return nil
	}
	next.StateListFn = func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		listed = current
		return resources(web), ctx.Err()
	}
	d := newRoutedApp(t, svc, "")
	chdir, _ := d.app.registry.ByID("chdir")
	chdir.(*tfuichdir.Plugin).SetMembers([]string{"next"})
	chosen := d.open("chdir")
	d.visit("workspace")
	d.drain(chosen)
	d.key('j')
	d.drain(d.key('s'))
	before := d.app.holder.current

	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "")
	if d.app.holder.current != before {
		t.Errorf("Context was rebuilt on Esc: %+v, want %+v", d.app.holder.current, before)
	}
	if got := d.app.holder.current.Workspace.String(); got != "staging" {
		t.Errorf("Context workspace = %q, want the one selected with s", got)
	}
	d.visit("state")
	if listed != "staging" {
		t.Errorf("State listed in workspace %q, want staging from the chosen member", listed)
	}
}

func TestSwitchView_GivenALoneMemberChosen_WhenPlanOpensFirst_ShouldNotPlanAgain(t *testing.T) {
	svc, next := memberServices()
	planned := 0
	next.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		planned++
		return changes(web), nil
	}
	d := newRoutedApp(t, svc, "")
	chdir, _ := d.app.registry.ByID("chdir")
	chdir.(*tfuichdir.Plugin).SetMembers([]string{"next"})
	chosen := d.open("chdir")
	d.visit("plan")

	d.drain(chosen)

	d.expect(t, "plan")
	if got := d.app.holder.current.Chdir; got != "next" {
		t.Errorf("Context chdir = %q, want the chosen member", got)
	}
	if planned != 0 {
		t.Errorf("plans in the new directory = %d, want none until the user asks", planned)
	}
}

func TestSwitchView_GivenAWorkspaceSwitchedWithS_ShouldStayInTheListOnIt(t *testing.T) {
	for _, below := range []string{"state", "risk"} {
		t.Run(below, func(t *testing.T) {
			svc := listService()
			plans := planCounter(svc)
			d := newRoutedApp(t, svc, "")
			d.visit(below)
			d.pin(web)
			d.visit("workspace")
			d.key('j')

			d.drain(d.key('s'))

			d.expect(t, "workspace")
			if got := d.app.holder.current.Workspace.String(); got != "staging" {
				t.Errorf("Context workspace = %q, want the one terraform selected", got)
			}
			if pins := d.app.holder.current.Pins; pins.HasAny() {
				t.Errorf("pins = %v, want them ended with the old Context", pins)
			}
			screen := d.screen()
			if !strings.Contains(screen, "* staging") || !strings.Contains(screen, "Current: staging") || strings.Contains(screen, "Loading") {
				t.Errorf("screen =\n%s\nwant the list on staging", screen)
			}
			if got := d.app.nav.Active().(*tfuiworkspace.Plugin).Selected(); got != 1 {
				t.Errorf("cursor = %d, want it kept on staging", got)
			}
			if cmd := d.key('s'); cmd != nil {
				t.Errorf("s on the current workspace started %T", firstResult(cmd))
			}

			planned := *plans
			d.drain(d.press(tea.KeyEsc))

			d.expect(t, below)
			if below == "risk" && *plans != planned+1 {
				t.Errorf("returning ran %d plans, want Risk to plan the new Context", *plans-planned)
			}
			if screen := d.screen(); below == "state" && !strings.Contains(screen, web) {
				t.Errorf("screen =\n%s\nwant %s loaded", screen, web)
			}
		})
	}
}

func TestSwitchView_GivenAWorkspaceSwitchThatFails_ShouldStayInTheListWithTheError(t *testing.T) {
	for _, change := range []string{"enter", "s"} {
		t.Run(change, func(t *testing.T) {
			svc := listService()
			svc.WorkspaceSelectFn = func(context.Context, string) error { return errors.New("refused by the backend") }
			d := newRoutedApp(t, svc, "")
			d.visit("workspace")
			d.key('j')

			d.drain(pickerChanges[change](d))

			d.expect(t, "workspace")
			if screen := d.screen(); !strings.Contains(screen, "refused by the backend") {
				t.Errorf("screen =\n%s\nwant the error", screen)
			}
			if got := d.app.holder.current.Workspace.String(); got != "default" {
				t.Errorf("Context workspace = %q, want it unchanged", got)
			}
		})
	}
}

func TestSwitchView_GivenAWorkspaceSwitchRunning_WhenTheUserLeftTheList_ShouldFollowItOnHome(t *testing.T) {
	for _, change := range []string{"enter", "s"} {
		t.Run(change, func(t *testing.T) {
			svc := listService()
			current := "default"
			svc.WorkspaceFn = func(context.Context) (string, error) { return current, nil }
			svc.WorkspaceSelectFn = func(_ context.Context, name string) error { current = name; return nil }
			d := newRoutedApp(t, svc, "")
			d.visit("workspace")
			d.key('j')
			switching := pickerChanges[change](d)

			d.drain(d.key('q'))
			d.drain(switching)

			d.expect(t, "")
			if got := d.app.holder.current.Workspace.String(); got != "staging" {
				t.Errorf("Context workspace = %q, want the one terraform selected", got)
			}
			d.visit("workspace")
			if screen := d.screen(); !strings.Contains(screen, "Current: staging") {
				t.Errorf("screen =\n%s\nwant the list on staging", screen)
			}
		})
	}
}

func TestSwitchView_GivenStateLoadingUnderRisk_WhenTheUserLeavesRisk_ShouldShowWhatItLoaded(t *testing.T) {
	for exit, leave := range leaveCovered {
		for _, load := range []string{"list", "details"} {
			for _, queued := range []bool{false, true} {
				for _, late := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/queued=%t/late=%t", exit, load, queued, late), func(t *testing.T) {
						svc := listService()
						d := newRoutedApp(t, svc, "")
						d.visit("plan") // Risk reuses this plan, so it holds no lock
						request := d.open("state")
						svc.StateListFn = func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
							return resources("aws_instance.loaded"), ctx.Err()
						}
						if load == "details" {
							d.drain(request)
							request = d.press(tea.KeyEnter)
						}
						d.key('R')
						d.expect(t, "risk")

						var result tea.Msg
						if queued {
							result = firstResult(request)
						}
						leave(d)
						if !queued {
							result = firstResult(request)
						}
						svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
							return nil, errors.New("terraform ran a second time")
						}
						if !late {
							d.send(result)
						}
						entry := d.open("state")
						if late {
							d.send(result)
						}
						d.drain(entry)

						d.expect(t, "state")
						if screen := d.screen(); !strings.Contains(screen, "aws_instance.loaded") {
							t.Errorf("screen =\n%s\nwant what the first entry loaded", screen)
						}
					})
				}
			}
		}
	}
}
