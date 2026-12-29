package init

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	sdkframes "github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// newTestResultFrame creates a resultFrame backed by a no-op StreamFrame for unit tests.
func newTestResultFrame(timer *ui.Timer) *resultFrame {
	lw, ch := sdkframes.NewLineWriter()
	lw.Close()
	sf := sdkframes.NewStreamFrame("test", ch, nil)
	return newResultFrame(timer, sf)
}

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	if p.ID() != "init" {
		t.Errorf("ID() = %q, want %q", p.ID(), "init")
	}
	if p.Name() != "Init" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Init")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if !p.Ready() {
		t.Error("Ready() should always be true")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(&sdk.PluginDeps{Service: svc}); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
}

func TestActivate_WhenEmptyInput_ShouldWaitAtTheForm(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	cmd := p.Activate(Input{})

	if cmd != nil || p.Busy() || p.stack.Peek().ID() != "form" {
		t.Errorf("command = %t, Busy() = %t, top frame = %q; want only the form", cmd != nil, p.Busy(), p.stack.Peek().ID())
	}
	if view := p.View(80, 24); !strings.Contains(view, "Run terraform init") {
		t.Errorf("View() =\n%s\nwant the form", view)
	}
}

func TestUpdate_WhenInitSucceeds_ShouldShowOnlyTheResultAndInvalidateThePlan(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{Run: true})

	_, cmd := p.Update(InitResultMsg{})

	if cmd == nil {
		t.Fatal("success returned no command")
	}
	if msg := cmd(); msg != (sdk.PlanInvalidatedEvent{}) {
		t.Errorf("message = %#v, want PlanInvalidatedEvent", msg)
	}
	// With the form still beneath, the App's q would go back to it instead of home.
	if p.stack.Depth() != 1 || p.stack.Peek().ID() != "result" {
		t.Errorf("top frame = %q of %d, want only the result", p.stack.Peek().ID(), p.stack.Depth())
	}
	if view := p.View(80, 24); !strings.Contains(view, "Terraform initialized successfully.") {
		t.Errorf("View() = %q, want the success", view)
	}
}

func TestUpdate_WhenInitFails_ShouldShowTheErrorOverTheForm(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{Run: true})

	_, cmd := p.Update(InitResultMsg{Err: errors.New("backend error")})

	if cmd != nil || p.Busy() || p.stack.Depth() != 2 {
		t.Errorf("command = %t, Busy() = %t, %d frames; want the ended run over the form", cmd != nil, p.Busy(), p.stack.Depth())
	}
	if view := p.View(80, 24); !strings.Contains(view, "Init failed: backend error") {
		t.Errorf("View() = %q, want the error", view)
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if p.stack.Peek().ID() != "form" {
		t.Errorf("after enter: top frame = %q, want the form", p.stack.Peek().ID())
	}
}

func TestView_GivenLoadingWithNoStreamOutput_ShouldShowProgressMessage(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{})
	p.run()

	view := p.View(80, 24)
	// Before any output arrives, the stream shows its elapsed header so the user
	// gets immediate feedback instead of a blank panel.
	if !strings.Contains(view, "terraform init") {
		t.Errorf("View in Loading state should show progress header, got %q", view)
	}
	if !strings.Contains(view, "0s") {
		t.Errorf("View in Loading state should show elapsed time, got %q", view)
	}
}

// requireInitRan fails the test unless p was busy at once and cmd runs init one time.
func requireInitRan(t *testing.T, p *Plugin, svc *sdktest.MockService, cmd tea.Cmd) {
	t.Helper()
	if !p.Busy() {
		t.Error("Busy() = false before the command ran, so another plugin could start terraform")
	}
	executeBatch(cmd)
	if len(svc.InitCalls) != 1 {
		t.Errorf("init ran %d times, want 1", len(svc.InitCalls))
	}
}

func TestPlugin_WhenCancelWithFn_ShouldCallAndClear(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	called := false
	p.cancelFn = func() { called = true }
	p.Cancel()
	if !called {
		t.Error("Cancel() should call cancelFn")
	}
	if p.cancelFn != nil {
		t.Error("Cancel() should clear cancelFn")
	}
}

func upgrading() Input {
	yes := true
	return Input{Upgrade: &yes}
}

func TestActivate_GivenAnyInput_ShouldRunInitWithItsOptions(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		input Input
		want  sdk.InitOptions
	}{
		"run":            {Input{Run: true}, sdk.InitOptions{}},
		"upgrade":        {Input{Upgrade: &yes}, sdk.InitOptions{Upgrade: &yes}},
		"reconfigure":    {Input{Reconfigure: &yes}, sdk.InitOptions{Reconfigure: &yes}},
		"backend on":     {Input{Backend: &yes}, sdk.InitOptions{Backend: sdk.BackendEnabled}},
		"backend off":    {Input{Backend: &no}, sdk.InitOptions{Backend: sdk.BackendDisabled}},
		"backend config": {Input{BackendConfig: []string{"config.hcl", "key=value"}}, sdk.InitOptions{BackendConfig: []string{"config.hcl", "key=value"}}},
		"defaults typed": {Input{Upgrade: &no, Reconfigure: &no, Backend: &yes}, sdk.InitOptions{Upgrade: &no, Reconfigure: &no, Backend: sdk.BackendEnabled}},
		"several":        {Input{Upgrade: &yes, Reconfigure: &yes, Backend: &no}, sdk.InitOptions{Upgrade: &yes, Reconfigure: &yes, Backend: sdk.BackendDisabled}},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)

			requireInitRan(t, p, svc, p.Activate(tc.input))

			requireOptions(t, svc.InitCalls[0], tc.want)
		})
	}
}

func TestActivate_GivenOptionsTurnedOff_ShouldWaitForTheFormAndPassWhatItShows(t *testing.T) {
	yes, no := true, false
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	if cmd := p.Activate(Input{Upgrade: &no, Reconfigure: &no}); cmd != nil {
		t.Fatal("init started, want the form")
	}
	p.upgrade = true

	requireInitRan(t, p, svc, p.run())
	requireOptions(t, svc.InitCalls[0], sdk.InitOptions{Upgrade: &yes, Reconfigure: &no})
}

func TestPlugin_WhenSubmitWithTypedOptions_ShouldForwardAll(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Activate(Input{})
	p.forceCopy = true
	p.get = false
	p.fromModule = "./template"
	p.pluginDir = []string{"/plugins"}

	requireInitRan(t, p, svc, p.run())

	no := false
	requireOptions(t, svc.InitCalls[0], sdk.InitOptions{ForceCopy: true, Get: &no, FromModule: "./template", PluginDir: []string{"/plugins"}})
}

func requireOptions(t *testing.T, got, want sdk.InitOptions) {
	t.Helper()
	got.Writer = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("init ran with %+v, want %+v", got, want)
	}
}

// The lock settings of init come from tfui.hcl.
func TestPlugin_ShouldNotOfferLockOptions(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{})
	view := p.View(120, 40)
	if strings.Contains(view, "lock") {
		t.Errorf("init form must not offer lock/lock-timeout options, got view:\n%s", view)
	}
}

func TestOutputPort_GivenInitRuns_ShouldReportTheLastFinishedOne(t *testing.T) {
	const success, failure = "Initialized successfully.\n", "backend init failed\n"
	boom := errors.New("backend init failed")
	start := func(p *Plugin) tea.Cmd { return p.Activate(upgrading()) }
	press := func(p *Plugin, key tea.KeyType) tea.Cmd { return p.Stack().Update(tea.KeyMsg{Type: key}) }
	for _, tc := range []struct {
		name       string
		results    []error // of the runs, in order
		drive      func(p *Plugin, finish func(tea.Cmd))
		wantStdout string
		wantStderr string
	}{
		{name: "no run", drive: func(p *Plugin, _ func(tea.Cmd)) { p.Activate(Input{}) }},
		{name: "a run that has not finished", drive: func(p *Plugin, _ func(tea.Cmd)) { start(p) }},
		{name: "succeeded", results: []error{nil}, wantStdout: success,
			drive: func(p *Plugin, finish func(tea.Cmd)) { finish(start(p)) }},
		{name: "failed", results: []error{boom}, wantStderr: failure,
			drive: func(p *Plugin, finish func(tea.Cmd)) { finish(start(p)) }},
		{name: "failed, then q back to the form", results: []error{boom}, wantStderr: failure,
			drive: func(p *Plugin, finish func(tea.Cmd)) {
				finish(start(p))
				p.Stack().Clear() // the App's q
			}},
		{name: "failed, then esc back to the form", results: []error{boom}, wantStderr: failure,
			drive: func(p *Plugin, finish func(tea.Cmd)) {
				finish(start(p))
				press(p, tea.KeyEsc)
			}},
		{name: "failed, then succeeded from the form", results: []error{boom, nil}, wantStdout: success,
			drive: func(p *Plugin, finish func(tea.Cmd)) {
				finish(start(p))
				press(p, tea.KeyEsc)
				finish(press(p, tea.KeyEnter))
			}},
		{name: "succeeded, then failed and back to the form", results: []error{nil, boom}, wantStderr: failure,
			drive: func(p *Plugin, finish func(tea.Cmd)) {
				finish(start(p))
				finish(start(p))
				press(p, tea.KeyEsc)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			svc.InitFn = func(context.Context, sdk.InitOptions) error { return tc.results[len(svc.InitCalls)-1] }
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			// The batch's first command is init; the others wait for a tick and the output.
			tc.drive(p, func(run tea.Cmd) { p.Update(run().(tea.BatchMsg)[0]()) })

			if len(svc.InitCalls) != len(tc.results) {
				t.Fatalf("setup: init ran %d times, want %d", len(svc.InitCalls), len(tc.results))
			}
			if stdout, err := p.Stdout(); err != nil || string(stdout) != tc.wantStdout {
				t.Errorf("Stdout() = %q, %v; want %q", stdout, err, tc.wantStdout)
			}
			if stderr := p.Stderr(); string(stderr) != tc.wantStderr || tc.wantStderr == "" && stderr != nil {
				t.Errorf("Stderr() = %q, want %q", stderr, tc.wantStderr)
			}
			wantCode := 0
			if tc.wantStderr != "" {
				wantCode = 1
			}
			if code := p.ExitCode(); code != wantCode {
				t.Errorf("ExitCode() = %d, want %d", code, wantCode)
			}
		})
	}
}

func TestResultFrame_Hints_WhenInitEnded_ShouldOfferTheWayOut(t *testing.T) {
	for status, want := range map[sdk.Status][]sdk.KeyHint{
		sdk.StatusError: {{Key: "Enter", Description: "back"}, sdk.HintBack},
		sdk.StatusDone:  sdk.HintSetQuit.Hints(),
	} {
		rf := newTestResultFrame(&ui.Timer{})
		rf.status = status

		if got := rf.Hints(); !slices.Equal(got, want) {
			t.Errorf("status %v: Hints() = %v, want %v", status, got, want)
		}
	}
}

func TestResultFrame_WhenLeaveKeyInDone_ShouldDeactivate(t *testing.T) {
	cases := map[string]tea.KeyMsg{
		"esc": {Type: tea.KeyEsc},
		"q":   {Type: tea.KeyRunes, Runes: []rune{'q'}},
	}
	for name, key := range cases {
		t.Run(name, func(t *testing.T) {
			var timer ui.Timer
			rf := newTestResultFrame(&timer)
			rf.status = sdk.StatusDone
			frame, cmd := rf.Update(key)
			if frame != rf {
				t.Error("leaving Done should return self (app handles deactivation)")
			}
			if cmd == nil {
				t.Fatal("leaving Done should return a command")
			}
			if _, ok := cmd().(sdk.DeactivateMsg); !ok {
				t.Errorf("cmd() = %T, want sdk.DeactivateMsg", cmd())
			}
		})
	}
}

func TestResultFrame_GivenInitEnded_WhenAnotherKey_ShouldStay(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusError, sdk.StatusDone} {
		for _, key := range []rune{'j', 'x'} {
			rf := newTestResultFrame(&ui.Timer{})
			rf.status = status

			if frame, cmd := rf.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}}); frame != rf || cmd != nil {
				t.Errorf("status %v, %c: stays = %t, command = %t; want only the result", status, key, frame == rf, cmd != nil)
			}
		}
	}
}

func executeBatch(cmd tea.Cmd) []tea.Msg {
	msg := cmd()
	if batchMsg, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, c := range batchMsg {
			if c != nil {
				msgs = append(msgs, c())
			}
		}
		return msgs
	}
	return []tea.Msg{msg}
}

func TestPlugin_WhenUpdateWithUnhandledMsg_ShouldReturnNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{})

	type unknownMsg struct{}
	_, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Error("Update(unknownMsg) should return nil cmd")
	}
}

func TestUpdate_GivenNoResultFrame_ShouldDropWhatArrives(t *testing.T) {
	for _, msg := range []tea.Msg{ui.TimerTickMsg{}, InitResultMsg{}} {
		p := New(&sdktest.MockService{}).(*Plugin)

		if _, cmd := p.Update(msg); cmd != nil {
			t.Errorf("%T returned a command", msg)
		}
	}
}

func TestForm_GivenACheckbox_WhenSpace_ShouldToggleIt(t *testing.T) {
	for row, field := range []func(*Plugin) *bool{
		func(p *Plugin) *bool { return &p.upgrade },
		func(p *Plugin) *bool { return &p.reconfigure },
		func(p *Plugin) *bool { return &p.backend },
		func(p *Plugin) *bool { return &p.get },
		func(p *Plugin) *bool { return &p.forceCopy },
	} {
		p := New(&sdktest.MockService{}).(*Plugin)
		p.Activate(Input{})
		before := *field(p)
		for range row {
			p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
		}

		p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
		if *field(p) == before {
			t.Errorf("row %d: space left the checkbox at %t", row, before)
		}
		p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
		if *field(p) != before {
			t.Errorf("row %d: a second space did not bring back %t", row, before)
		}
	}
}

func TestForm_WhenEnter_ShouldRunInitFromAnyField(t *testing.T) {
	for name, row := range map[string]int{"checkbox": 0, "text": 6} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Activate(Input{})
			for range row {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
			}

			cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

			if p.upgrade {
				t.Error("enter toggled the checkbox")
			}
			requireInitRan(t, p, svc, cmd)
		})
	}
}

func TestPlugin_WhenSpaceOnTextField_ShouldEmitInputRequest(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{})

	// Move down past the 5 toggle fields to the first text field (from-module).
	for i := 0; i < 5; i++ {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for space on text field")
	}
	if _, ok := cmd().(sdk.RequestInputMsg); !ok {
		t.Errorf("expected RequestInputMsg, got %T", cmd())
	}
}

func TestTextField_ShouldShowAndStoreWhatIsTyped(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	field := textField("from-module", &p.fromModule)
	if got := field.Value(); got != "(none)" {
		t.Errorf("Value() = %q, want (none)", got)
	}

	if cmd := field.OnSpace()().(sdk.RequestInputMsg).Request.Callback("./template"); cmd != nil {
		t.Error("the callback returned a command")
	}

	if p.fromModule != "./template" || field.Value() != "./template" {
		t.Errorf("fromModule = %q, Value() = %q; want ./template", p.fromModule, field.Value())
	}
}

func TestPlugin_WhenListFieldCallback_ShouldSplitAndStore(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	field := listField("plugin-dir", &p.pluginDir)

	reqMsg := field.OnSpace()().(sdk.RequestInputMsg)
	reqMsg.Request.Callback("/a /b")
	if len(p.pluginDir) != 2 || p.pluginDir[0] != "/a" || p.pluginDir[1] != "/b" {
		t.Errorf("pluginDir = %v, want [/a /b]", p.pluginDir)
	}

	// Clearing the field resets the slice to nil.
	reqMsg.Request.Callback("   ")
	if p.pluginDir != nil {
		t.Errorf("pluginDir = %v, want nil after clearing", p.pluginDir)
	}
}

func TestUpdate_GivenInitRunning_WhenTimerTickMsg_ShouldTickOn(t *testing.T) {
	t.Parallel()
	p := New(&sdktest.MockService{}).(*Plugin)
	sdktest.LandTick(t, p.Activate(Input{Run: true}))

	if _, cmd := p.Update(ui.TimerTickMsg{}); cmd == nil {
		t.Error("TimerTickMsg returned no command, so the elapsed time stands still")
	}
}

func TestUpdate_GivenTheLogClosed_WhenStreamLineMsg_ShouldKeepReadingTheOutput(t *testing.T) {
	svc := &sdktest.MockService{InitFn: func(_ context.Context, opts sdk.InitOptions) error {
		_, err := opts.Writer.Write([]byte("output\nmore\n"))
		return err
	}}
	p := New(svc).(*Plugin)
	p.Activate(Input{})
	msgs := executeBatch(p.run())
	p.stack.Clear()

	_, cmd := p.Update(msgs[len(msgs)-1])
	if cmd == nil {
		t.Fatal("StreamLineMsg returned no command, so the log would stand still when it opens again")
	}
	p.run()
	if view := p.View(80, 24); !strings.Contains(view, "output") {
		t.Errorf("View() = %q, want the line that arrived meanwhile", view)
	}
}

func TestActivate_GivenInitRunning_ShouldKeepIt(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{})
	p.run()

	if cmd := p.Activate(upgrading()); cmd != nil || !p.Busy() || p.stack.Peek() != p.result {
		t.Errorf("Activate() replaced the running init: cmd = %v, Busy() = %t", cmd != nil, p.Busy())
	}
}

func TestShowRun_GivenTheLogClosed_ShouldPutItBackOnce(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Activate(Input{Run: true})
	p.Stack().Clear()

	for range 2 {
		p.ShowRun()

		if top := p.Stack().Peek(); top != p.result || p.Stack().Depth() != 2 {
			t.Fatalf("top frame = %q of %d, want the log over the form", top.ID(), p.Stack().Depth())
		}
	}
}

func TestActivate_ShouldResetPreviousState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.upgrade = true
	p.reconfigure = true
	p.backend = false
	p.get = false
	p.forceCopy = true
	p.fromModule = "./old"
	p.pluginDir = []string{"/old"}
	p.backendConfigs = []string{"old"}

	p.Activate(upgrading())

	if !p.upgrade {
		t.Error("upgrade should be true (from args)")
	}
	if p.reconfigure {
		t.Error("reconfigure should be reset to false")
	}
	if !p.backend {
		t.Error("backend should be reset to true (default)")
	}
	if !p.get {
		t.Error("get should be reset to true (default)")
	}
	if p.forceCopy {
		t.Error("forceCopy should be reset to false")
	}
	if p.fromModule != "" {
		t.Errorf("fromModule should be reset, got %q", p.fromModule)
	}
	if len(p.pluginDir) != 0 {
		t.Errorf("pluginDir should be reset, got %v", p.pluginDir)
	}
	if len(p.backendConfigs) != 0 {
		t.Errorf("backendConfigs should be reset, got %v", p.backendConfigs)
	}
}

func TestHandleContextChanged_ShouldResetStack(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Activate(Input{}) // pushes form
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.stack.Depth() != 0 {
		t.Errorf("stack not reset, depth = %d", p.stack.Depth())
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

func TestResultFrame_WhenInitIsRunning_ShouldScrollItsLogOnMovementKeysOnly(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyMsg
		want string // the first log line under the elapsed header
	}{
		{"k", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")}, "line 15"},
		{"pgup", tea.KeyMsg{Type: tea.KeyPgUp}, "line 12"},
		{"home", tea.KeyMsg{Type: tea.KeyHome}, "line 00"},
		{"ctrl+c", tea.KeyMsg{Type: tea.KeyCtrlC}, "line 16"},
		{"esc", tea.KeyMsg{Type: tea.KeyEsc}, "line 16"},
		{"enter", tea.KeyMsg{Type: tea.KeyEnter}, "line 16"},
		{"another letter", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}, "line 16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Activate(Input{})
			p.run()
			for i := range 20 {
				p.Update(sdkframes.StreamLineMsg{Stream: p.ch, Line: fmt.Sprintf("line %02d", i)})
			}
			p.View(80, 5)

			p.stack.Update(tt.key)

			lines := strings.Split(p.View(80, 5), "\n")
			if len(lines) != 5 || !strings.HasPrefix(lines[1], tt.want) {
				t.Errorf("log should start at %q, got:\n%s", tt.want, strings.Join(lines, "\n"))
			}
		})
	}
}

func TestResultFrame_Quits_ShouldFollowInitsLog(t *testing.T) {
	var run context.Context
	p := New(&sdktest.MockService{InitFn: func(ctx context.Context, _ sdk.InitOptions) error {
		run = ctx
		return nil
	}}).(*Plugin)
	p.Activate(Input{})
	executeBatch(p.run())
	ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}
	frame := p.stack.Peek().(sdkframes.Quitter)
	if frame.Quits(ctrlC) {
		t.Fatal("ctrl+c quits over a running init")
	}

	p.stack.Update(ctrlC)
	if run.Err() == nil {
		t.Error("ctrl+c did not cancel init")
	}

	p.stack.Update(ctrlC)
	if !frame.Quits(ctrlC) {
		t.Error("ctrl+c does not quit at the question")
	}

	p.Update(InitResultMsg{Err: run.Err()})
	if !frame.Quits(ctrlC) {
		t.Error("ctrl+c does not quit after init ended")
	}
}

func TestResultFrame_GivenTheQuitQuestion_WhenInitEnds_ShouldStopConfirming(t *testing.T) {
	f := newTestResultFrame(&ui.Timer{})
	if f.IsConfirming() {
		t.Error("IsConfirming() = true while init runs, want false")
	}

	f.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	f.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !f.IsConfirming() {
		t.Error("IsConfirming() = false at the quit question, want true")
	}

	f.Update(InitResultMsg{})
	if f.IsConfirming() {
		t.Error("IsConfirming() = true after init ended, want false")
	}
}

func TestInvalidating_GivenAnInit_WhenItEnds_ShouldWaitOnlyAfterSuccess(t *testing.T) {
	for name, err := range map[string]error{"success": nil, "failure": errors.New("no backend")} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
			p.Activate(Input{Run: true})
			if p.Invalidating() {
				t.Fatal("Invalidating() = true before the run ends")
			}

			p.Update(InitResultMsg{Err: err})

			if got, want := p.Invalidating(), err == nil; got != want {
				t.Errorf("Invalidating() = %t, want %t", got, want)
			}
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			if p.Invalidating() {
				t.Error("Invalidating() = true after the event")
			}
		})
	}
}

func TestResultFrame_GivenTheLogEndedBeforeItsResult_WhenEscPressed_ShouldCloseTheLogAsHinted(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Init(sdktest.NewDeps(&sdktest.MockService{}).Deps)
	p.Activate(Input{Run: true})
	p.Update(sdkframes.StreamDoneMsg{Stream: p.ch})
	if hints := p.Stack().Hints(); len(hints) != 1 || hints[0] != sdk.HintBack {
		t.Fatalf("setup: hints = %v, want only Esc back", hints)
	}

	p.Stack().Update(tea.KeyMsg{Type: tea.KeyEsc})

	if top := p.Stack().Peek().ID(); top != "form" || !p.Busy() {
		t.Errorf("top frame = %q, Busy() = %t; want the form while init runs", top, p.Busy())
	}
}

func TestResultFrame_WhenSuccess_ShouldInvalidatePlanButStay(t *testing.T) {
	var timer ui.Timer
	rf := newTestResultFrame(&timer)
	frame, cmd := rf.Update(InitResultMsg{Err: nil, Duration: time.Second})
	if cmd == nil {
		t.Fatal("success should return cmd")
	}
	if frame != rf {
		t.Error("success should stay on the result frame (not pop)")
	}
	if rf.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done", rf.status)
	}
	// Success emits PlanInvalidatedEvent but does NOT auto-deactivate — the
	// success message stays on screen until the user leaves.
	if _, ok := cmd().(sdk.PlanInvalidatedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.PlanInvalidatedEvent", cmd())
	}
}
