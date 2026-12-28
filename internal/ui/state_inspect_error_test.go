package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const inspectNotice = "Cannot inspect: Error: Failed to read the state"

const terraformExecDiagnostic = `running terraform show: exit status 1

Error: Failed to read the state

  on backend.tf line 2:
   2:   backend "s3" {

The backend refused the credentials.
`

func listServiceWithFailingInspect() *sdktest.MockService {
	svc := listService()
	svc.ShowFn = func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{}, errors.New(terraformExecDiagnostic)
	}
	return svc
}

func TestStateInspectError_GivenAShortTerminal_ShouldKeepEveryRowOfTheList(t *testing.T) {
	for _, tc := range []struct {
		name   string
		narrow func(d *appDriver)
	}{
		{"plain list", func(*appDriver) {}},
		{"filtered list", func(d *appDriver) {
			for _, key := range "/a" {
				d.drain(d.key(key))
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newRoutedApp(t, listServiceWithFailingInspect(), "")
			d.send(tea.WindowSizeMsg{Width: 80, Height: 10})
			d.visit("state")
			tc.narrow(d)
			before := d.screen()

			d.drain(d.press(tea.KeyEnter))

			view := d.screen()
			if height := lipgloss.Height(view); height > 10 {
				t.Errorf("the view has %d lines in a terminal of 10:\n%s", height, view)
			}
			for _, text := range []string{web, "aws_s3_bucket.data"} {
				if !strings.Contains(before, text) || !strings.Contains(view, text) {
					t.Errorf("the list lost %q\nbefore:\n%s\nafter:\n%s", text, before, view)
				}
			}
			if !strings.Contains(view, inspectNotice) {
				t.Errorf("the view lacks %q:\n%s", inspectNotice, view)
			}

			d.drain(d.key('j'))
			if view := d.screen(); strings.Contains(view, "Cannot inspect") {
				t.Errorf("the notice outlived the next key:\n%s", view)
			}
		})
	}
}

func TestStateInspectError_GivenLongTexts_ShouldStayOnOneLine(t *testing.T) {
	longAddress := "module." + strings.Repeat("long_", 20) + "name.aws_instance.web"
	for name, tc := range map[string]struct{ err, want string }{
		"address": {terraformExecDiagnostic, inspectNotice},
		"error":   {`resource "` + longAddress + `" not found in state`, `Cannot inspect: resource "module.long_`},
	} {
		t.Run(name, func(t *testing.T) {
			svc := listServiceWithFailingInspect()
			svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
				return resources(longAddress, "aws_s3_bucket.data"), nil
			}
			svc.ShowFn = func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
				return sdk.ResourceDetail{}, errors.New(tc.err)
			}
			d := newRoutedApp(t, svc, "")
			d.send(tea.WindowSizeMsg{Width: 80, Height: 10})
			d.visit("state")

			d.drain(d.press(tea.KeyEnter))

			view := d.screen()
			if height := lipgloss.Height(view); height > 10 {
				t.Errorf("the view has %d lines in a terminal of 10:\n%s", height, view)
			}
			for _, text := range []string{tc.want, "aws_s3_bucket.data", "delete"} {
				if !strings.Contains(view, text) {
					t.Errorf("the view lacks %q:\n%s", text, view)
				}
			}
		})
	}
}

func TestStateInspectError_GivenAnAnalysisViewOverState_ShouldWaitForState(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			d := newRoutedApp(t, listServiceWithFailingInspect(), "")
			d.visit("state")
			inspect := d.press(tea.KeyEnter)
			d.drain(d.key(key))

			d.drain(inspect)

			d.expect(t, analysis)
			if view := d.screen(); strings.Contains(view, "Cannot inspect") {
				t.Errorf("State's notice shows over %s:\n%s", analysis, view)
			}
			d.drain(d.press(tea.KeyEsc))
			d.expect(t, "state")
			if view := d.screen(); !strings.Contains(view, inspectNotice) {
				t.Errorf("State lacks %q:\n%s", inspectNotice, view)
			}
		})
	}
}

func TestStateInspectError_WhenTheUserLeavesState_ShouldNotComeBack(t *testing.T) {
	d := newRoutedApp(t, listServiceWithFailingInspect(), "")
	d.visit("state")
	d.drain(d.press(tea.KeyEnter))

	d.drain(d.key('q'))
	d.visit("state")

	if view := d.screen(); strings.Contains(view, "Cannot inspect") {
		t.Errorf("the notice came back:\n%s", view)
	}
}
