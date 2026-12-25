package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// q leaves a cold plan running and goes Home, which requests a pin clear the
// user did not ask for: only pins it cannot clear are worth a message.
func TestQuitKey_GivenHostPlanRunning_ShouldReportTheBlockedPinClearOnlyWithPins(t *testing.T) {
	for _, tc := range []struct {
		name        string
		pins        sdk.Pins
		wantBlocked bool
	}{
		{"nothing pinned", nil, false},
		{"pinned address", sdk.Pins{"aws_db_instance.database"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newPendingAssessmentApp(t, "blastradius", false)
			app.holder.current = app.holder.current.WithPins(tc.pins)
			view := app.ActivePlugin().(sdk.Busy)

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
			app = model.(App)
			drainPolicyAppCommand(&app, cmd)

			if app.ActivePlugin() != nil || !view.Busy() {
				t.Fatalf("active=%v busy=%v; want Home with the host plan still running", app.ActivePlugin(), view.Busy())
			}
			if blocked := strings.Contains(app.commandError, "(blocked: pin)"); blocked != tc.wantBlocked || (!blocked && app.commandError != "") {
				t.Fatalf("commandError = %q, want a blocked pin clear reported: %v", app.commandError, tc.wantBlocked)
			}
			if got := app.holder.current.Pins; !slices.Equal(got, tc.pins) {
				t.Fatalf("pins = %v, want %v kept", got, tc.pins)
			}
		})
	}
}
