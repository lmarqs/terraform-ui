package validate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "validate" {
		t.Errorf("ID() = %q, want %q", p.ID(), "validate")
	}
	if p.Name() != "Validate" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Validate")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	ctx := sdktest.NewDeps(svc).Deps
	if cmd := p.Init(ctx); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before data loads")
	}
}

func TestActivate_WhenIdle_ShouldStartLoading(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)

	pp := p.(*Plugin)
	cmd := pp.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() returned nil cmd, want non-nil")
	}
	if pp.status != sdk.StatusLoading {
		t.Errorf("status = %v, want sdk.StatusLoading", pp.status)
	}
}

// TestActivate_WhenJSONInputProvided_ShouldStoreOnPlugin verifies the typed
// input port copies JSON onto plugin state so Stdout reads it back.
func TestActivate_WhenJSONInputProvided_ShouldStoreOnPlugin(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)

	p.Activate(Input{JSON: true})
	if !p.input.JSON {
		t.Error("Input.JSON should be stored on plugin state")
	}
}

func TestActivate_WhenServiceSucceeds_ShouldReturnValidateResultMsg(t *testing.T) {
	diags := []sdk.Diagnostic{
		{Severity: "error", Summary: "Missing required argument", File: "main.tf", Line: 10},
	}
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return diags, nil
		},
	}
	p := New(svc)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)

	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result ValidateResultMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(ValidateResultMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain ValidateResultMsg")
	}
	if result.Err != nil {
		t.Errorf("ValidateResultMsg.Err = %v, want nil", result.Err)
	}
	if len(result.Diagnostics) != 1 {
		t.Errorf("len(Diagnostics) = %d, want 1", len(result.Diagnostics))
	}
}

// validatedJSON returns a plugin that finished a -json run in which terraform printed data
// or failed with err.
func validatedJSON(t *testing.T, data string, err error) *Plugin {
	t.Helper()
	svc := &sdktest.MockService{
		ValidateJSONFn: func(context.Context) ([]byte, error) { return []byte(data), err },
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(p.Activate(Input{JSON: true})().(tea.BatchMsg)[0]())
	return p
}

func TestJSON_ShouldPrintTerraformsBytesAndListItsDiagnostics(t *testing.T) {
	const (
		failure = `{"severity":"error","summary":"Undeclared variable","detail":"No variable \"region\".","range":{"filename":"main.tf","start":{"line":2,"column":11,"byte":28},"end":{"line":2,"column":21,"byte":38}}}`
		warning = `{"severity":"warning","summary":"Deprecated argument","detail":""}`
	)
	undeclared := sdk.Diagnostic{Severity: "error", Summary: "Undeclared variable", Detail: `No variable "region".`, File: "main.tf", Line: 2}
	deprecated := sdk.Diagnostic{Severity: "warning", Summary: "Deprecated argument"}
	for name, tc := range map[string]struct {
		diagnostics string
		want        []sdk.Diagnostic
		view        string
		exitCode    int
	}{
		"valid":        {"", nil, "Configuration is valid", 0},
		"only warning": {warning, []sdk.Diagnostic{deprecated}, "Deprecated argument", 0},
		"invalid":      {warning + "," + failure, []sdk.Diagnostic{undeclared, deprecated}, "main.tf:2", 1},
	} {
		t.Run(name, func(t *testing.T) {
			printed := "{\n  \"format_version\": \"1.0\",\n  \"diagnostics\": [" + tc.diagnostics + "]\n}\n"

			p := validatedJSON(t, printed, nil)

			if data, err := p.Stdout(); err != nil || string(data) != printed {
				t.Errorf("Stdout() = %q, %v, want %q", data, err, printed)
			}
			if got := p.Stderr(); got != nil {
				t.Errorf("Stderr() = %q, want nothing", got)
			}
			if got := p.ExitCode(); got != tc.exitCode {
				t.Errorf("ExitCode() = %d, want %d", got, tc.exitCode)
			}
			if got := p.Diagnostics(); !slices.Equal(got, tc.want) {
				t.Errorf("Diagnostics() = %+v, want %+v", got, tc.want)
			}
			if got := p.View(80, 20); !strings.Contains(got, tc.view) {
				t.Errorf("View() = %q, want it to hold %q", got, tc.view)
			}
		})
	}
}

func TestJSON_WhenTerraformFails_ShouldPrintItsErrorOnStderr(t *testing.T) {
	p := validatedJSON(t, "", errors.New("terraform validate: exit status 1"))

	if data, err := p.Stdout(); err != nil || len(data) != 0 {
		t.Errorf("Stdout() = %q, %v, want nothing", data, err)
	}
	if got := string(p.Stderr()); got != "terraform validate: exit status 1\n" {
		t.Errorf("Stderr() = %q, want terraform's error", got)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
}

func TestActivate_WhenServiceFails_ShouldReturnErrorMsg(t *testing.T) {
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return nil, errors.New("validate failed")
		},
	}
	p := New(svc)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)

	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result ValidateResultMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(ValidateResultMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain ValidateResultMsg")
	}
	if result.Err == nil {
		t.Error("ValidateResultMsg.Err = nil, want error")
	}
}

func TestUpdate_WhenValidateResultSuccess_ShouldSetDoneWithDiagnostics(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	diags := []sdk.Diagnostic{
		{Severity: "warning", Summary: "Deprecated attribute"},
		{Severity: "error", Summary: "Invalid reference"},
	}

	result, cmd := p.Update(ValidateResultMsg{Diagnostics: diags, Err: nil})
	if cmd != nil {
		t.Errorf("Update(ValidateResultMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.diagnostics == nil {
		t.Error("diagnostics = nil, want non-nil")
	}
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
}

func TestUpdate_WhenValidateResult_ShouldSortErrorsFirst(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	diags := []sdk.Diagnostic{
		{Severity: "warning", Summary: "Deprecated attribute"},
		{Severity: "error", Summary: "Invalid reference"},
		{Severity: "warning", Summary: "Another warning"},
		{Severity: "error", Summary: "Missing argument"},
	}

	result, _ := p.Update(ValidateResultMsg{Diagnostics: diags, Err: nil})
	updated := result.(*Plugin)

	// Errors should come first
	if updated.diagnostics[0].Severity != "error" {
		t.Errorf("diagnostics[0].Severity = %q, want \"error\"", updated.diagnostics[0].Severity)
	}
	if updated.diagnostics[1].Severity != "error" {
		t.Errorf("diagnostics[1].Severity = %q, want \"error\"", updated.diagnostics[1].Severity)
	}
	if updated.diagnostics[2].Severity != "warning" {
		t.Errorf("diagnostics[2].Severity = %q, want \"warning\"", updated.diagnostics[2].Severity)
	}
	if updated.diagnostics[3].Severity != "warning" {
		t.Errorf("diagnostics[3].Severity = %q, want \"warning\"", updated.diagnostics[3].Severity)
	}
}

func TestUpdate_WhenValidateResultError_ShouldSetErrorStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	result, cmd := p.Update(ValidateResultMsg{Diagnostics: nil, Err: errors.New("terraform error")})
	if cmd != nil {
		t.Errorf("Update(ValidateResultMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "terraform error" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "terraform error")
	}
}

func TestUpdate_WhenValidateResultEmpty_ShouldSetDoneWithZeroDiagnostics(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	result, _ := p.Update(ValidateResultMsg{Diagnostics: []sdk.Diagnostic{}, Err: nil})
	updated := result.(*Plugin)

	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if len(updated.diagnostics) != 0 {
		t.Errorf("len(diagnostics) = %d, want 0", len(updated.diagnostics))
	}
}

func TestUpdate_WhenNavigationKeys_ShouldMoveCursor(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone
	pp.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "a"},
		{Severity: "error", Summary: "b"},
		{Severity: "warning", Summary: "c"},
	}

	// Move down
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if pp.selected != 1 {
		t.Errorf("after j: selected = %d, want 1", pp.selected)
	}

	// Move down again
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if pp.selected != 2 {
		t.Errorf("after j,j: selected = %d, want 2", pp.selected)
	}

	// Move down at boundary
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if pp.selected != 2 {
		t.Errorf("after j,j,j: selected = %d, want 2 (boundary)", pp.selected)
	}

	// Move up
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if pp.selected != 1 {
		t.Errorf("after k: selected = %d, want 1", pp.selected)
	}

	// Move up to start
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if pp.selected != 0 {
		t.Errorf("after k,k: selected = %d, want 0", pp.selected)
	}

	// Move up at boundary
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if pp.selected != 0 {
		t.Errorf("after k,k,k: selected = %d, want 0 (boundary)", pp.selected)
	}
}

func TestUpdate_WhenGAndGKeys_ShouldMoveToEndAndStart(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone
	pp.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "a"},
		{Severity: "error", Summary: "b"},
		{Severity: "warning", Summary: "c"},
	}

	// G moves to end
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if pp.selected != 2 {
		t.Errorf("after G: selected = %d, want 2", pp.selected)
	}

	// g moves to start
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if pp.selected != 0 {
		t.Errorf("after g: selected = %d, want 0", pp.selected)
	}
}

func TestUpdate_WhenEnterOrIKey_ShouldToggleExpand(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone
	pp.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "Invalid reference", Detail: "The resource does not exist"},
	}

	// Toggle expand with enter
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !pp.IsExpanded(0) {
		t.Error("after enter: expanded[0] = false, want true")
	}

	// Toggle again
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if pp.IsExpanded(0) {
		t.Error("after enter,enter: expanded[0] = true, want false")
	}

	// Toggle with i
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if !pp.IsExpanded(0) {
		t.Error("after i: expanded[0] = false, want true")
	}
}

func TestUpdate_WhenCtrlRPressed_ShouldRefreshInDoneOrError(t *testing.T) {
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{}, nil
		},
	}
	p := New(svc)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone

	// ctrl+r triggers refresh when status is Done
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusDone: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r triggers refresh when status is Error
	pp.status = sdk.StatusError
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusError: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r does nothing when Loading
	pp.status = sdk.StatusLoading
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("after ctrl+r in sdk.StatusLoading: cmd != nil, want nil")
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelf(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestNavigation_WhenMoving_ShouldRespectBounds(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "a"},
		{Severity: "error", Summary: "b"},
	}

	p.Move(ui.MoveDown)
	if p.selected != 1 {
		t.Errorf("MoveDown: selected = %d, want 1", p.selected)
	}
	p.Move(ui.MoveDown)
	if p.selected != 1 {
		t.Errorf("MoveDown (boundary): selected = %d, want 1", p.selected)
	}
	p.Move(ui.MoveUp)
	if p.selected != 0 {
		t.Errorf("MoveUp: selected = %d, want 0", p.selected)
	}
	p.Move(ui.MoveUp)
	if p.selected != 0 {
		t.Errorf("MoveUp (boundary): selected = %d, want 0", p.selected)
	}
}

func TestMoveDown_WhenNilDiagnostics_ShouldNotPanic(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.diagnostics = nil
	p.Move(ui.MoveDown)
	if p.selected != 0 {
		t.Errorf("MoveDown nil diagnostics: selected = %d, want 0", p.selected)
	}
}

func TestMoveToStartEnd_WhenCalled_ShouldMoveToExtremes(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "a"},
		{Severity: "error", Summary: "b"},
		{Severity: "warning", Summary: "c"},
	}

	p.Move(ui.MoveEnd)
	if p.selected != 2 {
		t.Errorf("MoveToEnd: selected = %d, want 2", p.selected)
	}
	p.Move(ui.MoveStart)
	if p.selected != 0 {
		t.Errorf("MoveToStart: selected = %d, want 0", p.selected)
	}
}

func TestMoveToEnd_WhenNilDiagnostics_ShouldNotPanic(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.diagnostics = nil
	p.Move(ui.MoveEnd)
	if p.selected != 0 {
		t.Errorf("MoveToEnd nil diagnostics: selected = %d, want 0", p.selected)
	}
}

func TestMoveToEnd_WhenEmptyDiagnostics_ShouldStayAtZero(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.diagnostics = []sdk.Diagnostic{}
	p.Move(ui.MoveEnd)
	if p.selected != 0 {
		t.Errorf("MoveToEnd empty: selected = %d, want 0", p.selected)
	}
}

func TestToggleExpand_WhenCalled_ShouldFlipExpandState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.selected = 2

	p.ToggleExpand()
	if !p.IsExpanded(2) {
		t.Error("ToggleExpand: IsExpanded(2) = false, want true")
	}
	p.ToggleExpand()
	if p.IsExpanded(2) {
		t.Error("ToggleExpand: IsExpanded(2) = true, want false")
	}
}

func TestIsExpanded_WhenNotToggled_ShouldReturnFalse(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	if p.IsExpanded(0) {
		t.Error("IsExpanded(0) = true before toggle, want false")
	}
}

func TestRefresh_WhenCalled_ShouldResetAndStartLoading(t *testing.T) {
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{}, nil
		},
	}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.selected = 5
	p.expander.Toggle(0)

	cmd := p.Refresh()
	if cmd == nil {
		t.Error("Refresh() returned nil cmd")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after Refresh: status = %v, want sdk.StatusLoading", p.status)
	}
	if p.selected != 0 {
		t.Errorf("after Refresh: selected = %d, want 0", p.selected)
	}
}

func TestView_WhenIdle_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusIdle) returned empty string")
	}
}

func TestView_WhenLoading_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusLoading

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusLoading) returned empty string")
	}
}

func TestView_WhenError_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	p.errMsg = "some error"

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusError) returned empty string")
	}
}

func TestView_WhenDoneNoDiagnostics_ShouldShowValid(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, no diagnostics) returned empty string")
	}
	if !strings.Contains(view, "Configuration is valid") {
		t.Error("View(sdk.StatusDone, no diagnostics) should contain success message")
	}
}

func TestView_WhenDoneWithDiagnostics_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "Invalid reference", File: "main.tf", Line: 10, Detail: "Resource not found"},
		{Severity: "warning", Summary: "Deprecated attribute", File: "vars.tf", Line: 5},
		{Severity: "error", Summary: "Missing argument"},
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, with diagnostics) returned empty string")
	}
}

func TestView_WhenDoneWithExpandedDetail_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "Invalid reference", Detail: "The resource aws_instance.foo does not exist"},
	}
	p.expander.Toggle(0)

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with expanded detail returned empty string")
	}
}

func TestView_WhenManyDiagnostics_ShouldScrollCorrectly(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone

	// Create many diagnostics to trigger scrolling
	diags := make([]sdk.Diagnostic, 50)
	for i := range diags {
		diags[i] = sdk.Diagnostic{Severity: "error", Summary: fmt.Sprintf("error %d", i)}
	}
	p.diagnostics = diags
	p.selected = 45

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with scrolling returned empty string")
	}
}

func TestView_WhenUnknownStatus_ShouldReturnEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.Status(99) // invalid status

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestView_WhenSmallHeight_ShouldReturnNonEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "Invalid reference"},
	}

	view := p.View(80, 5)
	if view == "" {
		t.Error("View with small height returned empty string")
	}
}

func TestSortDiagnostics_WhenMixed_ShouldPlaceErrorsFirst(t *testing.T) {
	diags := []sdk.Diagnostic{
		{Severity: "warning", Summary: "w1"},
		{Severity: "error", Summary: "e1"},
		{Severity: "warning", Summary: "w2"},
		{Severity: "error", Summary: "e2"},
	}

	sorted := sortDiagnostics(diags)
	if len(sorted) != 4 {
		t.Fatalf("len(sorted) = %d, want 4", len(sorted))
	}
	if sorted[0].Summary != "e1" {
		t.Errorf("sorted[0].Summary = %q, want %q", sorted[0].Summary, "e1")
	}
	if sorted[1].Summary != "e2" {
		t.Errorf("sorted[1].Summary = %q, want %q", sorted[1].Summary, "e2")
	}
	if sorted[2].Summary != "w1" {
		t.Errorf("sorted[2].Summary = %q, want %q", sorted[2].Summary, "w1")
	}
	if sorted[3].Summary != "w2" {
		t.Errorf("sorted[3].Summary = %q, want %q", sorted[3].Summary, "w2")
	}
}

func TestSortDiagnostics_WhenNil_ShouldReturnNil(t *testing.T) {
	sorted := sortDiagnostics(nil)
	if sorted != nil {
		t.Errorf("sortDiagnostics(nil) = %v, want nil", sorted)
	}
}

func TestSortDiagnostics_WhenEmpty_ShouldReturnEmpty(t *testing.T) {
	sorted := sortDiagnostics([]sdk.Diagnostic{})
	if len(sorted) != 0 {
		t.Errorf("len(sorted) = %d, want 0", len(sorted))
	}
}

func TestDiagnostics_WhenCalled_ShouldReturnStoredDiagnostics(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	if p.Diagnostics() != nil {
		t.Error("Diagnostics() = non-nil before validate, want nil")
	}

	p.diagnostics = []sdk.Diagnostic{{Severity: "error", Summary: "test"}}
	if len(p.Diagnostics()) != 1 {
		t.Errorf("Diagnostics() len = %d, want 1", len(p.Diagnostics()))
	}
}

func TestStatus_WhenNew_ShouldReturnIdle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want sdk.StatusIdle", p.Status())
	}
}

func TestSelected_WhenSet_ShouldReturnCurrentIndex(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.selected = 5

	if p.Selected() != 5 {
		t.Errorf("Selected() = %d, want 5", p.Selected())
	}
}

func TestView_WhenDiagnosticHasFileButNoLine_ShouldRenderCorrectly(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "warning", Summary: "Deprecated", File: "main.tf", Line: 0},
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with file but no line returned empty string")
	}
}

func TestHints_WhenIdle_ShouldReturnConfirmAndBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for Idle status")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "confirm")
	assertContains(t, descs, "quit")
}

func TestHints_WhenLoading_ShouldReturnBackOnly(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for Loading status")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "quit")
}

func TestHints_WhenError_ShouldReturnRetryAndBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusError

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for Error status")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "retry")
	assertContains(t, descs, "quit")
}

func TestHints_WhenDoneWithDiagnostics_ShouldReturnInspectRefreshBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "some error"},
	}

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for Done status with diagnostics")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "inspect")
	assertContains(t, descs, "refresh")
	assertContains(t, descs, "quit")
}

func TestHints_WhenDoneWithoutDiagnostics_ShouldReturnRefreshAndBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{}

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for Done status without diagnostics")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "refresh")
	assertContains(t, descs, "quit")
	assertNotContains(t, descs, "inspect")
}

func TestHints_WhenUnknownStatus_ShouldReturnBackOnly(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.Status(99)

	hints := p.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty slice for unknown status")
	}
	descs := hintDescs(hints)
	assertContains(t, descs, "quit")
}

func TestHandleContextChanged_ShouldResetStateAndUpdateService(t *testing.T) {
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{{Severity: "error", Summary: "old error"}}, nil
		},
	}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{{Severity: "error", Summary: "old"}}
	p.errMsg = "old error"
	p.selected = 3
	p.expander.Toggle(0)

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{WorkingDir: "/project/modules/vpc", Service: svc},
	})

	if cmd != nil {
		t.Error("HandleContextChanged() should return nil cmd")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle", p.status)
	}
	if p.diagnostics != nil {
		t.Errorf("diagnostics = %v, want nil", p.diagnostics)
	}
	if p.errMsg != "" {
		t.Errorf("errMsg = %q, want empty", p.errMsg)
	}
	if p.selected != 0 {
		t.Errorf("selected = %d, want 0", p.selected)
	}
	if p.IsExpanded(0) {
		t.Error("expanded[0] = true, want false after reset")
	}
}

func TestHandleContextChanged_ShouldCallWithDir(t *testing.T) {
	originalSvc := &sdktest.MockService{}
	p := New(originalSvc).(*Plugin)
	deps := sdktest.NewDeps(originalSvc).Deps
	p.Init(deps)

	p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{Service: originalSvc},
	})

	if p.Svc == nil {
		t.Fatal("Svc should not be nil after HandleContextChanged")
	}
}

func TestActivate_WhenAlreadyLoading_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)
	p.status = sdk.StatusLoading

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() when Loading should return nil cmd")
	}
}

func TestActivate_WhenDone_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)
	p.status = sdk.StatusDone

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() when Done should return nil cmd")
	}
}

func TestActivate_WhenError_ShouldRetriggerValidation(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)
	p.status = sdk.StatusError

	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() when Error should return non-nil cmd")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want sdk.StatusLoading", p.status)
	}
}

func hintDescs(hints []sdk.KeyHint) []string {
	descs := make([]string, len(hints))
	for i, h := range hints {
		descs[i] = h.Description
	}
	return descs
}

func assertContains(t *testing.T, descs []string, want string) {
	t.Helper()
	for _, d := range descs {
		if d == want {
			return
		}
	}
	t.Errorf("expected hints to contain %q, got %v", want, descs)
}

func assertNotContains(t *testing.T, descs []string, notWant string) {
	t.Helper()
	for _, d := range descs {
		if d == notWant {
			t.Errorf("expected hints to NOT contain %q, got %v", notWant, descs)
			return
		}
	}
}

// TestOutput_WhenJsonInputAndJSONBytesSet_ShouldPassthroughVerbatim verifies
// the passthrough contract: with --json the plugin returns whatever raw bytes
// terraform produced via `terraform validate -json`, never synthesizing a
// tfui-defined JSON shape.
func TestOutput_WhenJsonInputAndJSONBytesSet_ShouldPassthroughVerbatim(t *testing.T) {
	want := []byte(`{"valid":false,"error_count":1,"diagnostics":[{"severity":"error"}]}`)
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.input = Input{JSON: true}
	p.jsonBytes = want

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if string(data) != string(want) {
		t.Errorf("Stdout() = %q, want %q (verbatim passthrough)", data, want)
	}
}

// TestOutput_WhenJsonInputAndBytesEmpty_ShouldReturnNil pins behavior when
// the Service hasn't yet captured bytes (before Activate runs, etc).
func TestOutput_WhenJsonInputAndBytesEmpty_ShouldReturnNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.input = Input{JSON: true}
	p.jsonBytes = nil

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if data != nil {
		t.Errorf("Stdout() = %q, want nil", string(data))
	}
}

func TestOutput_WhenJsonFalseWithDiagnostics_ShouldReturnText(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "error", Summary: "Invalid ref", File: "main.tf", Line: 5, Detail: "Not found"},
		{Severity: "warning", Summary: "Deprecated", File: "vars.tf"},
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "Invalid ref") {
		t.Error("text should contain error summary")
	}
	if !strings.Contains(s, "main.tf:5") {
		t.Error("text should contain file:line")
	}
	if !strings.Contains(s, "Not found") {
		t.Error("text should contain detail")
	}
	if !strings.Contains(s, "Deprecated") {
		t.Error("text should contain warning summary")
	}
}

func TestOutput_WhenJsonFalseNoDiagnostics_ShouldReturnValid(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	if !strings.Contains(string(data), "Configuration is valid") {
		t.Error("text should contain 'Configuration is valid'")
	}
}

func TestExitCode_WhenNoErrors_ShouldReturnZero(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.diagnostics = []sdk.Diagnostic{{Severity: "warning", Summary: "x"}}
	if code := p.ExitCode(); code != 0 {
		t.Errorf("ExitCode() = %d, want 0", code)
	}
}

func TestExitCode_WhenErrorsPresent_ShouldReturnOne(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.diagnostics = []sdk.Diagnostic{{Severity: "error", Summary: "x"}}
	if code := p.ExitCode(); code != 1 {
		t.Errorf("ExitCode() = %d, want 1", code)
	}
}

func TestExitCode_WhenNilDiagnostics_ShouldReturnZero(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.diagnostics = nil
	if code := p.ExitCode(); code != 0 {
		t.Errorf("ExitCode() = %d, want 0", code)
	}
}

func TestCancel_WhenNil_ShouldNotPanic(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.cancelFn = nil
	p.Cancel()
}

func TestCancel_WhenSet_ShouldCallAndClear(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	called := false
	p.cancelFn = func() { called = true }
	p.Cancel()
	if !called {
		t.Error("Cancel() should call cancelFn")
	}
	if p.cancelFn != nil {
		t.Error("Cancel() should set cancelFn to nil")
	}
}

func TestUpdate_WhenUnhandledMsg_ShouldReturnSelfAndNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	type customMsg struct{}
	result, cmd := p.Update(customMsg{})
	if cmd != nil {
		t.Error("unhandled msg should return nil cmd")
	}
	if result.(*Plugin) != p {
		t.Error("unhandled msg should return same plugin")
	}
}

func TestOutput_WhenTextWithFileNoLine_ShouldFormatCorrectly(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	ctx := sdktest.NewDeps(svc).Deps
	p.Init(ctx)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{
		{Severity: "warning", Summary: "deprecated", File: "main.tf", Line: 0},
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "(main.tf)") {
		t.Errorf("expected '(main.tf)' without line number, got %q", s)
	}
	if strings.Contains(s, "main.tf:0") {
		t.Error("should not show line number 0")
	}
}

func TestUpdate_WhenTimerTickMsgRunning_ShouldReturnTickCmd(t *testing.T) {
	t.Parallel()
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd == nil {
		t.Error("TimerTickMsg while timer running: cmd = nil, want non-nil")
	}
}

func TestUpdate_WhenTimerTickMsgNotRunning_ShouldReturnNilCmd(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd != nil {
		t.Error("TimerTickMsg while timer stopped: cmd != nil, want nil")
	}
}

func TestHandleContextChanged_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	p.errMsg = "boom"
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/x", Service: svc}})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.status != sdk.StatusIdle || p.errMsg != "" {
		t.Errorf("state not reset: status=%v errMsg=%q", p.status, p.errMsg)
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
}

func runValidateToCompletion(t *testing.T, p *Plugin) {
	t.Helper()
	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Fatal("Activate() returned nil cmd")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if r, ok := sub().(ValidateResultMsg); ok {
			p.Update(r)
		}
	}
}

func newFailedRunPlugin(t *testing.T, errMsg string) *Plugin {
	t.Helper()
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return nil, errors.New(errMsg)
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	runValidateToCompletion(t, p)
	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	return p
}

func TestStdout_WhenValidateRunFailed_ShouldNotClaimValid(t *testing.T) {
	p := newFailedRunPlugin(t, "terraform validate: exec failed")

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if data != nil {
		t.Errorf("Stdout() on failed run = %q, want nil (must not claim success)", data)
	}
	if strings.Contains(string(data), "valid") {
		t.Errorf("Stdout() on failed run = %q, must not contain %q", data, "valid")
	}
}

func TestStderr_WhenValidateRunFailed_ShouldEmitErrorMessage(t *testing.T) {
	p := newFailedRunPlugin(t, "terraform validate: exec failed")

	if got := string(p.Stderr()); got != "terraform validate: exec failed\n" {
		t.Errorf("Stderr() = %q, want %q", got, "terraform validate: exec failed\n")
	}
}

func TestStderr_WhenValidateRunSucceeded_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{
		ValidateFn: func(_ context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{}, nil
		},
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	runValidateToCompletion(t, p)
	if p.status != sdk.StatusDone {
		t.Fatalf("status = %v, want sdk.StatusDone", p.status)
	}

	if got := p.Stderr(); got != nil {
		t.Errorf("Stderr() on success = %q, want nil", got)
	}
}

func TestExitCode_WhenValidateRunFailed_ShouldReturnOne(t *testing.T) {
	p := newFailedRunPlugin(t, "terraform validate: exec failed")

	if code := p.ExitCode(); code != 1 {
		t.Errorf("ExitCode() on failed run = %d, want 1", code)
	}
}

// abandoned returns a plugin whose first validation the user or the App abandoned
// with leave, and that validation's result.
func abandoned(t *testing.T, input Input, leave func(p *Plugin)) (*Plugin, tea.Msg) {
	t.Helper()
	svc := &sdktest.MockService{
		ValidateFn: func(context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{{Severity: "error", Summary: "abandoned"}}, nil
		},
		ValidateJSONFn: func(context.Context) ([]byte, error) { return []byte("abandoned"), nil },
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	result := p.Activate(input)().(tea.BatchMsg)[0]()
	leave(p)
	return p, result
}

func TestUpdate_GivenAnAbandonedValidation_WhenItsResultArrives_ShouldDropIt(t *testing.T) {
	for name, tc := range map[string]struct {
		leave      func(p *Plugin)
		wantStatus sdk.Status
	}{
		"context change": {func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{}, Reason: sdk.ContextSwitched})
		}, sdk.StatusIdle},
		"cancel":           {(*Plugin).Cancel, sdk.StatusIdle},
		"cancel and entry": {func(p *Plugin) { p.Cancel(); p.Activate(p.input) }, sdk.StatusLoading},
		"refresh":          {func(p *Plugin) { p.Refresh() }, sdk.StatusLoading},
	} {
		for _, json := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json=%t", name, json), func(t *testing.T) {
				p, result := abandoned(t, Input{JSON: json}, tc.leave)

				p.Update(result)

				if p.Status() != tc.wantStatus || p.Diagnostics() != nil || p.jsonBytes != nil {
					t.Errorf("status = %v, diagnostics = %v, json = %q; want %v and no result", p.Status(), p.Diagnostics(), p.jsonBytes, tc.wantStatus)
				}
			})
		}
	}
}

func TestCancel_GivenAFinishedValidation_ShouldKeepItsDiagnostics(t *testing.T) {
	p, result := abandoned(t, Input{}, func(*Plugin) {})
	p.Update(result)

	p.Cancel()

	if p.Status() != sdk.StatusDone || len(p.Diagnostics()) != 1 {
		t.Errorf("status = %v with %d diagnostics, want the result kept", p.Status(), len(p.Diagnostics()))
	}
}
