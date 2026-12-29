package init

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

// newPlugin returns the plugin in a session with typed on its command line.
func newPlugin(svc sdk.Service, typed ...string) *Plugin {
	h := sdktest.NewDeps(svc)
	h.Ctx.Typed = typed
	p := New(svc).(*Plugin)
	p.Init(h.Deps)
	return p
}

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newPlugin(svc)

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
	if cmd := p.Init(sdktest.NewDeps(svc).Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
}

func TestActivate_WhenEmptyInput_ShouldWaitAtTheForm(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})

	cmd := p.Activate(Input{})

	if cmd != nil || p.Busy() || p.stack.Peek().ID() != "form" {
		t.Errorf("command = %t, Busy() = %t, top frame = %q; want only the form", cmd != nil, p.Busy(), p.stack.Peek().ID())
	}
	if view := p.View(80, 24); !strings.Contains(view, "Run terraform init") {
		t.Errorf("View() =\n%s\nwant the form", view)
	}
}

func TestUpdate_WhenInitSucceeds_ShouldShowOnlyTheResult(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})
	p.Activate(Input{Run: true})

	p.Update(InitResultMsg{})

	// With the form still beneath, the App's q would go back to it instead of home.
	if p.stack.Depth() != 1 || p.stack.Peek().ID() != "result" {
		t.Errorf("top frame = %q of %d, want only the result", p.stack.Peek().ID(), p.stack.Depth())
	}
	if view := p.View(80, 24); !strings.Contains(view, "Terraform initialized successfully.") {
		t.Errorf("View() = %q, want the success", view)
	}
}

func TestUpdate_WhenInitFails_ShouldShowTheErrorOverTheForm(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})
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
	p := newPlugin(&sdktest.MockService{})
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

// pressOn moves the cursor to row and presses Space there, which toggles a checkbox.
func pressOn(p *Plugin, row int) tea.Cmd {
	for range 10 {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyUp})
	}
	for range row {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	return p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
}

// enter answers the question that Space on row asks with text.
func enter(p *Plugin, row int, text string) {
	pressOn(p, row)().(sdk.RequestInputMsg).Request.Callback(text)
}

// The rows of the form.
const (
	upgrade = iota
	reconfigure
	backend
	get
	forceCopy
	fromModule
	pluginDir
	backendConfig
)

func TestForm_ShouldGiveTerraformTheTypedFlagsAndWhatTheUserChanged(t *testing.T) {
	typed := []string{"-upgrade=true", "-migrate-state=true", "-backend-config=a=b c", "-backend-config=d", "-lock=false", "--", "-backend-config", "x"}
	for name, tc := range map[string]struct {
		typed  []string
		change func(*Plugin)
		want   string
	}{
		"nothing": {},
		"every option": {change: func(p *Plugin) {
			for _, row := range []int{upgrade, reconfigure, backend, get, forceCopy} {
				pressOn(p, row)
			}
			enter(p, fromModule, "./a template")
			enter(p, pluginDir, "/a  /b")
			enter(p, backendConfig, "k=v")
		}, want: "-upgrade=true -reconfigure=true -backend=false -get=false -force-copy=true -from-module=./a template -plugin-dir=/a -plugin-dir=/b -backend-config=k=v"},
		"options changed back": {change: func(p *Plugin) {
			for _, row := range []int{upgrade, upgrade, get, get} {
				pressOn(p, row)
			}
			enter(p, fromModule, "x")
			enter(p, fromModule, "")
			enter(p, pluginDir, "x")
			enter(p, pluginDir, "  ")
		}, want: "-upgrade=false -get=true"},
		"typed flags":                     {typed: typed, want: strings.Join(typed, " ")},
		"a typed default":                 {typed: []string{"-upgrade=false"}, want: "-upgrade=false"},
		"a value for terraform to reject": {typed: []string{"-upgrade=maybe"}, want: "-upgrade=maybe"},
		"a typed option turned off": {typed: typed, change: func(p *Plugin) { pressOn(p, upgrade) },
			want: "-migrate-state=true -backend-config=a=b c -backend-config=d -lock=false -upgrade=false -- -backend-config x"},
		"a typed list left as it was": {typed: typed, change: func(p *Plugin) { enter(p, backendConfig, "a=b c d") }, want: strings.Join(typed, " ")},
		"a typed list changed": {typed: typed, change: func(p *Plugin) { enter(p, backendConfig, "e") },
			want: "-upgrade=true -migrate-state=true -lock=false -backend-config=e -- -backend-config x"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := newPlugin(svc, tc.typed...)
			p.Activate(Input{})
			if tc.change != nil {
				tc.change(p)
			}

			p.run()().(tea.BatchMsg)[0]()

			if got := strings.Join(svc.Settings.Typed, " "); got != tc.want {
				t.Errorf("init ran with\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func TestForm_GivenAFailedInit_ShouldRunAgainWithTheTypedFlags(t *testing.T) {
	svc := &sdktest.MockService{InitFn: func(context.Context, sdk.InitOptions) error { return errors.New("failed") }}
	p := newPlugin(svc, "-migrate-state=true", "-get=false")
	p.Update(p.Activate(Input{Run: true})().(tea.BatchMsg)[0]())
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	pressOn(p, upgrade)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})().(tea.BatchMsg)[0]()

	want := sdk.TypedFlags{"-migrate-state=true", "-get=false", "-upgrade=true"}
	if len(svc.InitCalls) != 2 || !slices.Equal(svc.Settings.Typed, want) {
		t.Errorf("init ran %d times, the last with %q, want a second run with %q", len(svc.InitCalls), svc.Settings.Typed, want)
	}
}

func TestForm_ShouldShowTheValuesOfTheFlags(t *testing.T) {
	p := newPlugin(&sdktest.MockService{}, "-upgrade=true", "-backend=false", "-from-module=./m", "-backend-config=a", "-backend-config=b", "-get=maybe")
	p.Activate(Input{})

	view := p.View(100, 30)

	for label, want := range map[string]string{
		"upgrade": "[x]", "reconfigure": "[ ]", "backend": "[ ]", "get": "[x]", "from-module": "./m", "plugin-dir": "(none)", "backend-config": "a b",
	} {
		if !regexp.MustCompile(`(?m)\b` + label + `\W* +` + regexp.QuoteMeta(want)).MatchString(view) {
			t.Errorf("the form does not show %s as %q:\n%s", label, want, view)
		}
	}
}

// The lock settings of init come from tfui.hcl.
func TestPlugin_ShouldNotOfferLockOptions(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})
	p.Activate(Input{})
	view := p.View(120, 40)
	if strings.Contains(view, "lock") {
		t.Errorf("init form must not offer lock/lock-timeout options, got view:\n%s", view)
	}
}

func TestOutputPort_GivenInitRuns_ShouldReportTheLastFinishedOne(t *testing.T) {
	const success, failure = "Initialized successfully.\n", "backend init failed\n"
	boom := errors.New("backend init failed")
	start := func(p *Plugin) tea.Cmd { return p.Activate(Input{Run: true}) }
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
			p := newPlugin(svc)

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
	p := newPlugin(&sdktest.MockService{})
	p.Activate(Input{})

	type unknownMsg struct{}
	_, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Error("Update(unknownMsg) should return nil cmd")
	}
}

func TestUpdate_GivenNoResultFrame_ShouldDropWhatArrives(t *testing.T) {
	for _, msg := range []tea.Msg{ui.TimerTickMsg{}, InitResultMsg{}} {
		p := newPlugin(&sdktest.MockService{})

		if _, cmd := p.Update(msg); cmd != nil {
			t.Errorf("%T returned a command", msg)
		}
	}
}

func TestForm_WhenEnter_ShouldRunInitFromAnyField(t *testing.T) {
	for name, row := range map[string]int{"checkbox": 0, "text": 6} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := newPlugin(svc)
			p.Activate(Input{})
			for range row {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
			}

			cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

			requireInitRan(t, p, svc, cmd)
			if flags := svc.Settings.Typed; len(flags) > 0 {
				t.Errorf("init ran with %q, want enter to change no option", flags)
			}
		})
	}
}

func TestUpdate_GivenInitRunning_WhenTimerTickMsg_ShouldTickOn(t *testing.T) {
	t.Parallel()
	p := newPlugin(&sdktest.MockService{})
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
	p := newPlugin(svc)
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
	p := newPlugin(&sdktest.MockService{})
	p.Activate(Input{})
	p.run()

	if cmd := p.Activate(Input{Run: true}); cmd != nil || !p.Busy() || p.stack.Peek() != p.result {
		t.Errorf("Activate() replaced the running init: cmd = %v, Busy() = %t", cmd != nil, p.Busy())
	}
}

func TestShowRun_GivenTheLogClosed_ShouldPutItBackOnce(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})
	p.Activate(Input{Run: true})
	p.Stack().Clear()

	for range 2 {
		p.ShowRun()

		if top := p.Stack().Peek(); top != p.result || p.Stack().Depth() != 2 {
			t.Fatalf("top frame = %q of %d, want the log over the form", top.ID(), p.Stack().Depth())
		}
	}
}

func TestActivate_ShouldForgetWhatWasChangedInTheForm(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newPlugin(svc)
	p.Activate(Input{})
	pressOn(p, upgrade)

	p.Activate(Input{Run: true})().(tea.BatchMsg)[0]()

	if flags := svc.Settings.Typed; len(flags) > 0 {
		t.Errorf("init ran with %q, want none", flags)
	}
}

func TestHandleContextChanged_ShouldResetStack(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newPlugin(svc)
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
	p := newPlugin(svc)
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
		{"enter", tea.KeyMsg{Type: tea.KeyEnter}, "line 16"},
		{"another letter", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}, "line 16"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPlugin(&sdktest.MockService{})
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
	p := newPlugin(&sdktest.MockService{InitFn: func(ctx context.Context, _ sdk.InitOptions) error {
		run = ctx
		return nil
	}})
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

func TestResultFrame_GivenTheLogEndedBeforeItsResult_WhenEscPressed_ShouldCloseTheLogAsHinted(t *testing.T) {
	p := newPlugin(&sdktest.MockService{})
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

func TestInitResultMsg_Changed_ShouldTellWhetherInitSucceeded(t *testing.T) {
	if !(InitResultMsg{}).Changed() || (InitResultMsg{Err: errors.New("failed")}).Changed() {
		t.Error("want a plan to be outdated only by an init that succeeded")
	}
}

func TestResultFrame_WhenSuccess_ShouldStay(t *testing.T) {
	var timer ui.Timer
	rf := newTestResultFrame(&timer)
	frame, cmd := rf.Update(InitResultMsg{Err: nil, Duration: time.Second})
	if cmd != nil {
		t.Errorf("message = %#v, want none: the App invalidates the plan", cmd())
	}
	if frame != rf {
		t.Error("success should stay on the result frame (not pop)")
	}
	if rf.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done", rf.status)
	}
}
