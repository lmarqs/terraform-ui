package main

import (
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/apply"
)

func TestAutoApproved_ShouldLeaveAValueThatIsNoBooleanToTerraform(t *testing.T) {
	for _, tc := range []struct {
		typed sdk.TypedFlags
		want  bool
	}{
		{nil, false},
		{sdk.TypedFlags{"-auto-approve=true"}, true},
		{sdk.TypedFlags{"-auto-approve=1"}, true},
		{sdk.TypedFlags{"-auto-approve=false"}, false},
		{sdk.TypedFlags{"-auto-approve=true", "-auto-approve=false"}, false},
		{sdk.TypedFlags{"-auto-approve=maybe"}, true},
	} {
		if got := turnedOn(tc.typed, "auto-approve"); got != tc.want {
			t.Errorf("turnedOn(%q) = %t, want %t", tc.typed, got, tc.want)
		}
	}
}

// TestRequireApplyConfirmable enforces the invariant: apply without
// --auto-approve must never run in a context where it cannot confirm. The TUI
// prompt is the only confirmation gate, so a non-interactive session (silent
// stderr, no macro tape) without --auto-approve must fail fast rather than hang
// or apply silently.
func TestRequireApplyConfirmable(t *testing.T) {
	tests := []struct {
		name         string
		silentStderr bool
		macroURI     string
		autoApprove  bool
		wantErr      bool
	}{
		{name: "interactive, no auto-approve", silentStderr: false, wantErr: false},
		{name: "non-interactive without auto-approve", silentStderr: true, wantErr: true},
		{name: "non-interactive with auto-approve", silentStderr: true, autoApprove: true, wantErr: false},
		{name: "non-interactive driven by macro tape", silentStderr: true, macroURI: "tape.txt", wantErr: false},
		{name: "interactive with auto-approve", silentStderr: false, autoApprove: true, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{
				silentStderr: tt.silentStderr,
				macro:        MacroSpec{TapeURI: tt.macroURI},
			}
			err := requireApplyConfirmable(s, tt.autoApprove)
			if (err != nil) != tt.wantErr {
				t.Fatalf("requireApplyConfirmable() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestStandaloneApply_GivenStagedPlanAndNoAutoApprove_ShouldApplyOnlyAfterY(t *testing.T) {
	svc := &sdktest.MockService{}
	cfg := config.Config{}
	registry := buildRegistry(svc, cfg, nil)
	standalone := &ui.StandaloneConfig{
		PluginID: "apply",
		Activate: func(p sdk.Plugin) tea.Cmd {
			return p.(*apply.Plugin).ApplyPlan("tfui.tfplan", apply.Input{AutoApprove: false})
		},
	}
	d := macro.NewDriver(ui.NewApp(cfg, svc, registry, nil, standalone), 80, 24)

	d.Init()

	if !strings.Contains(d.View(), "Are you sure") {
		t.Errorf("view lacks the confirmation prompt:\n%s", d.View())
	}
	if len(svc.ApplyCalls) != 0 {
		t.Fatalf("Apply called %d time(s) before any confirmation", len(svc.ApplyCalls))
	}

	d.SendKey("y")

	if len(svc.ApplyCalls) != 1 {
		t.Errorf("Apply called %d time(s) after y, want 1", len(svc.ApplyCalls))
	}
}

func TestApplyCommand_GivenNonInteractiveWithoutAutoApprove_ShouldRejectWithoutRunning(t *testing.T) {
	session := &Session{cfg: config.Config{Dir: t.TempDir()}, silentStderr: true}
	c := buildApplyCommand(session)
	c.SetArgs([]string{})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)

	done := make(chan error, 1)
	go func() { done <- c.Execute() }()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "apply not allowed for non-interactive use") {
			t.Fatalf("Execute() error = %v, want the non-interactive rejection", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("apply ran instead of being rejected")
	}
}
