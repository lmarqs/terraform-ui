package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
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

// showSecret answers Show with one sensitive attribute, "password".
func showSecret(ctx context.Context, _ sdk.InstanceKey) (sdk.ResourceDetail, error) {
	text := func(password string) string { return "{\n  \"values\": {\n    \"password\": " + password + "\n  }\n}" }
	return sdk.ResourceDetail{
		Text: text(`"(sensitive)"`), Sensitive: []string{"password"}, Reveal: func(string) string { return text(secretValue) },
	}, ctx.Err()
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

var revealedViews = map[string]func(t *testing.T) *appDriver{"plan": newRevealedApp, "state": newRevealedStateApp}

func TestReveal_WhenAnotherViewOpensOverTheDetails_ShouldKeepTheValue(t *testing.T) {
	others := map[string]string{":workspace\n": "workspace"}
	for key, analysis := range analysisViews {
		others[string(key)] = analysis
	}
	for id, open := range revealedViews {
		for keys, other := range others {
			t.Run(id+"/"+other, func(t *testing.T) {
				d := open(t)

				d.typed(keys)
				d.expect(t, other)
				d.drain(d.press(tea.KeyEsc))

				d.expect(t, id)
				if screen := d.screen(); !strings.Contains(screen, secretValue) {
					t.Errorf("screen =\n%s\nwant the details as the user left them", screen)
				}
			})
		}
	}
}

func TestReveal_WhenTheDetailsClose_ShouldHideTheValue(t *testing.T) {
	for id, open := range revealedViews {
		for name, closeDetails := range map[string]func(d *appDriver){
			"Esc":            func(d *appDriver) { d.drain(d.press(tea.KeyEsc)) },
			"q":              func(d *appDriver) { d.drain(d.key('q')) },
			"q goes Home":    func(d *appDriver) { d.drain(d.key('q')); d.drain(d.key('q')) },
			"a chdir switch": func(d *appDriver) { d.send(sdk.ContextSwitchRequestMsg{Chdir: "next", Workspace: "default"}) },
		} {
			t.Run(id+"/"+name, func(t *testing.T) {
				d := open(t)

				closeDetails(d)
				d.visit(id)
				list := d.screen()
				d.openDetails(t, web)

				if screen := list + d.screen(); strings.Contains(screen, secretValue) || !strings.Contains(screen, "(sensitive)") {
					t.Errorf("screens =\n%s\nwant the value hidden", screen)
				}
			})
		}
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
