package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const inspectNotice = "Cannot inspect " + web + ": Error: Failed to read the state"

// failingInspect lists the resources of listService and fails to show one, with
// the text terraform-exec gives a diagnostic.
func failingInspect() *sdktest.MockService {
	svc := listService()
	svc.ShowFn = func(context.Context, string) (string, error) {
		return "", errors.New("running terraform show: exit status 1\n\nError: Failed to read the state\n\n" +
			"  on backend.tf line 2:\n   2:   backend \"s3\" {\n\nThe backend refused the credentials.\n")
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
			d := newRoutedApp(t, failingInspect(), "")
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

func TestStateInspectError_GivenAnAnalysisViewOverState_ShouldWaitForState(t *testing.T) {
	for key, analysis := range analysisViews {
		t.Run(analysis, func(t *testing.T) {
			d := newRoutedApp(t, failingInspect(), "")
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
	d := newRoutedApp(t, failingInspect(), "")
	d.visit("state")
	d.drain(d.press(tea.KeyEnter))

	d.drain(d.key('q'))
	d.visit("state")

	if view := d.screen(); strings.Contains(view, "Cannot inspect") {
		t.Errorf("the notice came back:\n%s", view)
	}
}
