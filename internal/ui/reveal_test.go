package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

const secretValue = `"new"`

func secretChanges() *sdk.PlanSummary {
	summary := changes(web, "aws_s3_bucket.data")
	summary.Changes[0].AttributeDiffs = []sdk.AttributeDiff{{Key: "password", OldValue: `"old"`, NewValue: secretValue, Sensitive: true}}
	return summary
}

// newRevealedApp returns an App on Plan's details with a secret on screen.
func newRevealedApp(t *testing.T) *appDriver {
	t.Helper()
	svc := listService()
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return secretChanges(), nil }
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.openDetails(t, web)
	d.drain(d.key('x'))
	if !strings.Contains(d.screen(), secretValue) {
		t.Fatalf("setup: the value is not on screen:\n%s", d.screen())
	}
	return d
}

func TestReveal_WhenAnotherViewOpens_ShouldHideTheValue(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			d := newRevealedApp(t)
			plan := d.app.nav.Active()

			opened := d.key(key)
			d.expect(t, analysis)
			if view := plan.View(120, 30); strings.Contains(view, secretValue) {
				t.Errorf("the covered view shows the value:\n%s", view)
			}
			d.drain(opened)
			d.drain(d.press(tea.KeyEsc))

			d.expect(t, "plan")
			if screen := d.screen(); strings.Contains(screen, secretValue) || !strings.Contains(screen, "password: (sensitive)") {
				t.Errorf("screen =\n%s\nwant the details with the value hidden", screen)
			}
		})
	}
}

func TestReveal_WhenPlanIsLeft_ShouldHideTheValue(t *testing.T) {
	command := func(name string) func(d *appDriver) {
		return func(d *appDriver) {
			d.typeKeys(":" + name)
			d.drain(d.press(tea.KeyEnter))
		}
	}
	for name, leave := range map[string]func(d *appDriver){
		"q closes the details": func(d *appDriver) { d.key('q') },
		"q goes Home":          func(d *appDriver) { d.key('q'); d.drain(d.key('q')) },
		"C":                    func(d *appDriver) { d.drain(d.key('C')) },
		":state":               command("state"),
		":plan":                command("plan"),
		":workspace":           command("workspace"),
		"a taint": func(d *appDriver) {
			d.drain(func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{web}} })
			d.expect(t, "taint")
		},
		"a chdir switch": func(d *appDriver) { d.send(sdk.ContextSwitchRequestMsg{Chdir: "next", Workspace: "default"}) },
	} {
		t.Run(name, func(t *testing.T) {
			d := newRevealedApp(t)
			plan, _ := d.app.registry.ByID("plan")

			leave(d)

			if screen := d.screen() + plan.View(120, 30); strings.Contains(screen, secretValue) {
				t.Errorf("the value is still shown:\n%s", screen)
			}
			if d.app.nav.Active() != plan {
				d.visit("plan")
			}
			if screen := d.screen(); strings.Contains(screen, secretValue) {
				t.Errorf("the value shows on the way back:\n%s", screen)
			}
		})
	}
}

// showSecret answers Show with one sensitive attribute, "password".
func showSecret(ctx context.Context, _ sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
	value := `"(sensitive)"`
	if reveal == "password" {
		value = secretValue
	}
	text := "{\n  \"values\": {\n    \"password\": " + value + "\n  }\n}"
	return sdk.ResourceDetail{Text: text, Sensitive: []string{"password"}}, ctx.Err()
}

// newRevealedStateApp returns an App on State's details with a secret on screen.
func newRevealedStateApp(t *testing.T) *appDriver {
	t.Helper()
	svc := listService()
	svc.ShowFn = showSecret
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.openDetails(t, web)
	d.drain(d.key('x'))
	if !strings.Contains(d.screen(), secretValue) {
		t.Fatalf("setup: the value is not on screen:\n%s", d.screen())
	}
	return d
}

func TestRevealInState_WhenAnotherViewOpens_ShouldHideTheValue(t *testing.T) {
	for key, analysis := range analysisViews {
		for _, waiting := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/waiting=%t", analysis, waiting), func(t *testing.T) {
				d := newRevealedStateApp(t)
				state := d.app.nav.Active()
				var answer tea.Cmd
				if waiting {
					d.key('x')
					answer = d.key('x')
				}

				opened := d.key(key)
				d.expect(t, analysis)
				if view := state.View(120, 30); strings.Contains(view, secretValue) {
					t.Errorf("the covered view shows the value:\n%s", view)
				}
				d.drain(answer)
				d.drain(opened)
				d.drain(d.press(tea.KeyEsc))

				d.expect(t, "state")
				if screen := d.screen(); strings.Contains(screen, secretValue) || !strings.Contains(screen, `"password": "(sensitive)"`) || strings.Contains(screen, "Revealing") {
					t.Errorf("screen =\n%s\nwant the details with the value hidden", screen)
				}
			})
		}
	}
}

func TestRevealInState_GivenAFailure_WhenAnotherViewOpens_ShouldNotRepeatTheReason(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			svc := listService()
			svc.ShowFn = func(ctx context.Context, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
				if reveal != "" {
					return sdk.ResourceDetail{}, errors.New("refused")
				}
				return showSecret(ctx, key, reveal)
			}
			d := newRoutedApp(t, svc, "")
			d.visit("state")
			d.openDetails(t, web)
			d.drain(d.key('x'))
			if !strings.Contains(d.screen(), "Cannot reveal password: refused") {
				t.Fatalf("setup: the reason is not on screen:\n%s", d.screen())
			}

			d.drain(d.key(key))
			d.expect(t, analysis)
			d.drain(d.press(tea.KeyEsc))

			d.expect(t, "state")
			if screen := d.screen(); strings.Contains(screen, "Cannot reveal") || !strings.Contains(screen, `"password": "(sensitive)"`) {
				t.Errorf("screen =\n%s\nwant the details without the old reason", screen)
			}
		})
	}
}

func TestRevealInState_WhenStateIsLeft_ShouldHideTheValue(t *testing.T) {
	command := func(name string) func(d *appDriver) {
		return func(d *appDriver) { d.drain(d.open(name)) }
	}
	for name, leave := range map[string]func(d *appDriver){
		"q closes the details": func(d *appDriver) { d.key('q') },
		"q goes Home":          func(d *appDriver) { d.key('q'); d.drain(d.key('q')) },
		"C":                    func(d *appDriver) { d.drain(d.key('C')) },
		":state":               command("state"),
		":plan":                command("plan"),
		":workspace":           command("workspace"),
		"a taint":              func(d *appDriver) { d.drain(d.key('t')); d.expect(t, "taint") },
		"a chdir switch":       func(d *appDriver) { d.send(sdk.ContextSwitchRequestMsg{Chdir: "next", Workspace: "default"}) },
	} {
		t.Run(name, func(t *testing.T) {
			d := newRevealedStateApp(t)
			state, _ := d.app.registry.ByID("state")

			leave(d)

			if screen := d.screen() + state.View(120, 30); strings.Contains(screen, secretValue) {
				t.Errorf("the value is still shown:\n%s", screen)
			}
			if d.app.nav.Active() != state {
				d.visit("state")
			}
			if screen := d.screen(); strings.Contains(screen, secretValue) {
				t.Errorf("the value shows on the way back:\n%s", screen)
			}
		})
	}
}

func TestReveal_WhenAKeyKeepsTheViewOpen_ShouldKeepTheValue(t *testing.T) {
	d := newRevealedApp(t)

	d.press(tea.KeyDown)
	d.pin(web)

	if !strings.Contains(d.screen(), secretValue) {
		t.Errorf("screen =\n%s\nwant the value kept", d.screen())
	}
}

func TestApp_GivenARecording_ShouldTellThePlugins(t *testing.T) {
	for _, recording := range []bool{false, true} {
		svc := &sdktest.MockService{}
		registry := plugin.NewRegistry()
		registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
		registry.Build(svc, nil)

		NewApp(config.Config{Dir: t.TempDir(), Recording: recording}, svc, registry, nil).Init()

		p, _ := registry.ByID("plan")
		if got := p.(*tfuiplan.Plugin).Recording; got != recording {
			t.Errorf("Recording = %t, want %t", got, recording)
		}
	}
}
