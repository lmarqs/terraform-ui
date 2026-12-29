package validate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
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

func TestUpdate_GivenMoves_ShouldExpandOnlyTheSelectedRow(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	if got, _ := p.Update(ValidateResultMsg{Diagnostics: numberedErrors(3)}); got != p {
		t.Fatalf("Update() = %v, want the plugin itself", got)
	}

	for _, key := range []tea.KeyMsg{{Type: tea.KeyDown}, {Type: tea.KeyDown}, {Type: tea.KeyUp}, keyEnter} {
		p.Update(key)
	}

	if p.Selected() != 1 {
		t.Errorf("selected = %d, want 1", p.Selected())
	}
	for i, want := range []bool{false, true, false} {
		if got := p.IsExpanded(i); got != want {
			t.Errorf("IsExpanded(%d) = %t, want %t", i, got, want)
		}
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

func TestHandleContextChanged_ShouldResetStateAndUpdateService(t *testing.T) {
	finds := func(summary string) *sdktest.MockService {
		return &sdktest.MockService{ValidateFn: func(context.Context) ([]sdk.Diagnostic, error) {
			return []sdk.Diagnostic{{Severity: "error", Summary: summary}}, nil
		}}
	}
	svc := finds("old")
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.diagnostics = []sdk.Diagnostic{{Severity: "error", Summary: "old"}}
	p.errMsg = "old error"
	p.selected = 3
	p.expander.Toggle(0)

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{WorkingDir: "/project/modules/vpc", Service: finds("new")},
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

	p.Update(p.Activate(Input{})().(tea.BatchMsg)[0]())
	if got := p.Diagnostics(); len(got) != 1 || got[0].Summary != "new" {
		t.Errorf("diagnostics = %v, want those of the new service", got)
	}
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

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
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

// validated returns a plugin that finished a run in which terraform gave diags or failed with err.
func validated(t *testing.T, diags []sdk.Diagnostic, err error) *Plugin {
	t.Helper()
	svc := &sdktest.MockService{
		ValidateFn: func(context.Context) ([]sdk.Diagnostic, error) { return diags, err },
	}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(p.Activate(Input{})().(tea.BatchMsg)[0]())
	return p
}

func TestRun_ShouldListTheErrorsFirst(t *testing.T) {
	deprecated := sdk.Diagnostic{Severity: "warning", Summary: "Deprecated", File: "vars.tf"}
	unset := sdk.Diagnostic{Severity: "warning", Summary: "Unset"}
	invalid := sdk.Diagnostic{Severity: "error", Summary: "Invalid ref", File: "main.tf", Line: 5, Detail: "Not found"}
	missing := sdk.Diagnostic{Severity: "error", Summary: "Missing argument"}
	for name, tc := range map[string]struct {
		diags    []sdk.Diagnostic
		stdout   string
		view     string
		exitCode int
	}{
		"valid":        {[]sdk.Diagnostic{}, "✓ Configuration is valid\n", "✓ Configuration is valid", 0},
		"only warning": {[]sdk.Diagnostic{deprecated}, "⚠ Deprecated (vars.tf)\n", " ⚠ Deprecated vars.tf\n\n1 warning(s)", 0},
		"errors and warnings": {
			[]sdk.Diagnostic{deprecated, invalid, unset, missing},
			"✗ Invalid ref (main.tf:5)\n  Not found\n✗ Missing argument\n⚠ Deprecated (vars.tf)\n⚠ Unset\n",
			" ✗ Invalid ref main.tf:5\n ✗ Missing argument\n ⚠ Deprecated vars.tf\n ⚠ Unset\n\n2 error(s), 2 warning(s)",
			1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := validated(t, tc.diags, nil)

			if got, err := p.Stdout(); err != nil || string(got) != tc.stdout {
				t.Errorf("Stdout() = %q, %v, want %q", got, err, tc.stdout)
			}
			if got := p.Stderr(); got != nil {
				t.Errorf("Stderr() = %q, want nothing", got)
			}
			if got := p.ExitCode(); got != tc.exitCode {
				t.Errorf("ExitCode() = %d, want %d", got, tc.exitCode)
			}
			if got := drawn(p.View(80, 24)); got != tc.view {
				t.Errorf("View() =\n%s\nwant:\n%s", got, tc.view)
			}
			if !p.Ready() {
				t.Error("Ready() = false after the run")
			}
		})
	}
}

func TestRun_WhenTerraformFails_ShouldShowItsErrorAndClaimNothing(t *testing.T) {
	p := validated(t, nil, errors.New("terraform validate: exec failed"))

	if got, err := p.Stdout(); err != nil || got != nil {
		t.Errorf("Stdout() = %q, %v, want nothing", got, err)
	}
	if got := string(p.Stderr()); got != "terraform validate: exec failed\n" {
		t.Errorf("Stderr() = %q, want terraform's error", got)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
	if got := ansi.Strip(p.View(80, 24)); got != "Error: terraform validate: exec failed" {
		t.Errorf("View() = %q, want terraform's error", got)
	}
}

func TestActivate_ShouldValidateUnlessARunIsUnderWayOrDone(t *testing.T) {
	for status, want := range map[sdk.Status]bool{
		sdk.StatusIdle: true, sdk.StatusError: true, sdk.StatusLoading: false, sdk.StatusDone: false,
	} {
		p := New(&sdktest.MockService{}).(*Plugin)
		p.status = status

		cmd := p.Activate(Input{})

		if (cmd != nil) != want || want && p.status != sdk.StatusLoading {
			t.Errorf("Activate() in status %v: command = %v, status = %v, want a run: %v", status, cmd != nil, p.status, want)
		}
	}
}

func TestKeys_GivenNoRow_ShouldDoNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		status sdk.Status
		view   string
		hints  sdk.HintSet
	}{
		"idle":    {sdk.StatusIdle, "Ready to validate.", sdk.HintSetConfirm | sdk.HintSetQuit},
		"loading": {sdk.StatusLoading, "Running terraform validate... 0s", sdk.HintSetQuit},
		"error":   {sdk.StatusError, "Error:", sdk.HintSetRetry | sdk.HintSetQuit},
		"valid":   {sdk.StatusDone, "✓ Configuration is valid", sdk.HintSetRefresh | sdk.HintSetQuit},
		"unknown": {sdk.Status(99), "", sdk.HintSetQuit},
	} {
		t.Run(name, func(t *testing.T) {
			p := doneWith(t, nil)
			p.status = tc.status

			for _, key := range []tea.KeyMsg{keyShift, keyEnter, keyRight, keyWrap} {
				if _, cmd := p.Update(key); cmd != nil {
					t.Errorf("%s returned a command", key)
				}
				if got := drawn(p.View(80, 24)); got != tc.view {
					t.Errorf("after %s: View() = %q, want %q", key, got, tc.view)
				}
				if p.Selected() != 0 {
					t.Errorf("after %s: selected = %d, want 0", key, p.Selected())
				}
				if got, want := p.Hints(), tc.hints.Hints(); !slices.Equal(got, want) {
					t.Errorf("after %s: Hints() = %v, want %v", key, got, want)
				}
			}
		})
	}
}

// drawn is the view without styles and the padding of the selected row.
func drawn(view string) string {
	lines := strings.Split(ansi.Strip(view), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}
