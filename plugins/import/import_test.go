package tfimport

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func newTestPlugin(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
	h := sdktest.NewDeps(svc)
	p := New(svc).(*Plugin)
	p.Init(h.Deps)
	return p, h
}

// driveToTerminal runs the import synchronously and feeds the result back so the
// plugin reaches Done/Error. Returns the follow-up.
func driveToTerminal(t *testing.T, p *Plugin) tea.Cmd {
	t.Helper()
	return finish(t, p, p.start())
}

func finish(t *testing.T, p *Plugin, start tea.Cmd) tea.Cmd {
	t.Helper()
	msg := start()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]() // batch[0] is the work cmd → importResultMsg
	}
	if _, ok := msg.(importResultMsg); !ok {
		t.Fatalf("start returned %T, want the result", msg)
	}
	_, followUp := p.Update(msg)
	return followUp
}

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "import" {
		t.Errorf("ID() = %q, want %q", p.ID(), "import")
	}
	if p.Name() != "Import" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Import")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(sdktest.NewDeps(svc).Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before activation")
	}
}

func TestPlugin_OptionalInterfaces(t *testing.T) {
	p := New(&sdktest.MockService{})
	if _, ok := p.(sdk.Busy); !ok {
		t.Error("import must implement sdk.Busy")
	}
	if _, ok := p.(sdk.Statusable); !ok {
		t.Error("import must implement sdk.Statusable")
	}
	if _, ok := p.(sdk.StderrEmitter); !ok {
		t.Error("import must implement sdk.StderrEmitter")
	}
	if _, ok := p.(sdk.ExitCoder); !ok {
		t.Error("import must implement sdk.ExitCoder")
	}
	if _, ok := p.(sdk.StdoutEmitter); ok {
		t.Error("import must not implement sdk.StdoutEmitter (no stdout content)")
	}
}

func TestPlugin_Activate(t *testing.T) {
	t.Run("both address and ID skip the form and confirm", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		cmd := p.Activate(Input{Addr: "aws_instance.web", ID: "i-abc", JSON: true})
		if cmd == nil {
			t.Fatal("Activate() should return a confirm cmd")
		}
		if p.address != "aws_instance.web" || p.id != "i-abc" {
			t.Errorf("address/id = %q/%q", p.address, p.id)
		}
		if !p.input.JSON {
			t.Error("Input should be stored on plugin state")
		}
		req := cmd().(sdk.RequestInputMsg)
		if req.Request.Mode != sdk.InputRequestBool {
			t.Errorf("mode = %v, want InputRequestBool (confirm)", req.Request.Mode)
		}
	})

	t.Run("only address pre-fills the form", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		cmd := p.Activate(Input{Addr: "aws_instance.web"})
		req := cmd().(sdk.RequestInputMsg)
		if req.Request.Mode != sdk.InputRequestText {
			t.Errorf("mode = %v, want InputRequestText (form)", req.Request.Mode)
		}
		if req.Request.Default != "aws_instance.web" {
			t.Errorf("default = %q, want the address", req.Request.Default)
		}
		if p.address != "aws_instance.web" {
			t.Errorf("address = %q, want pre-filled", p.address)
		}
	})

	t.Run("no input opens an empty form", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{})().(sdk.RequestInputMsg)
		if req.Request.Default != "" {
			t.Errorf("default = %q, want empty", req.Request.Default)
		}
	})

	t.Run("while busy returns nil", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addr: "a", ID: "b"})().(sdk.RequestInputMsg)
		req.Request.Callback("y") // → Start → Loading
		if !p.Busy() {
			t.Fatal("precondition: should be Busy after confirm")
		}
		if cmd := p.Activate(Input{Addr: "x", ID: "y"}); cmd != nil {
			t.Error("Activate() while busy should return nil")
		}
	})
}

// runHeadless walks the cmd chain returned by Activate, failing on any
// sdk.RequestInputMsg (form or confirm) and feeding every other message back
// through Update until the plugin reaches a terminal status.
func runHeadless(t *testing.T, p *Plugin, cmd tea.Cmd) {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 100 {
			t.Fatal("cmd chain did not terminate")
		}
		if p.Status() == sdk.StatusDone || p.Status() == sdk.StatusError {
			return
		}
		next := queue[0]
		queue = queue[1:]
		if next == nil {
			continue
		}
		switch msg := next().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case sdk.RequestInputMsg:
			t.Fatalf("AutoConfirm chain produced sdk.RequestInputMsg (prompt %q)", msg.Request.Prompt)
		case ui.TimerTickMsg:
			// swallow: re-feeding real ticks would loop forever
		default:
			_, cmd := p.Update(msg)
			queue = append(queue, cmd)
		}
	}
}

func TestPlugin_Activate_AutoConfirm(t *testing.T) {
	t.Run("skips form and confirm, reports success on stderr", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		cmd := p.Activate(Input{Addr: "aws_instance.web", ID: "i-123", AutoConfirm: true})
		if cmd == nil {
			t.Fatal("Activate() with AutoConfirm should return a start cmd")
		}
		runHeadless(t, p, cmd)
		if p.Status() != sdk.StatusDone {
			t.Fatalf("status = %v, want Done", p.Status())
		}
		if got := string(p.Stderr()); got != "✓ Imported i-123 as aws_instance.web\n" {
			t.Errorf("Stderr() = %q, want the imported line", got)
		}
		if p.ExitCode() != 0 {
			t.Errorf("ExitCode() = %d, want 0", p.ExitCode())
		}
	})

	t.Run("skips form and confirm, reports failure on stderr", func(t *testing.T) {
		svc := &sdktest.MockService{ImportFn: func(context.Context, string, string) error {
			return errors.New("already managed")
		}}
		p, _ := newTestPlugin(svc)
		runHeadless(t, p, p.Activate(Input{Addr: "aws_instance.web", ID: "i-123", AutoConfirm: true}))
		if p.Status() != sdk.StatusError {
			t.Fatalf("status = %v, want Error", p.Status())
		}
		if got := string(p.Stderr()); got != "already managed\n" {
			t.Errorf("Stderr() = %q, want the error line", got)
		}
		if p.ExitCode() != 1 {
			t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
		}
	})
}

func TestPlugin_Form(t *testing.T) {
	t.Run("empty address deactivates", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{})().(sdk.RequestInputMsg)
		cmd := req.Request.Callback("")
		if _, ok := cmd().(sdk.DeactivateMsg); !ok {
			t.Errorf("empty address → %T, want DeactivateMsg", cmd())
		}
	})

	t.Run("empty ID deactivates", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		addrReq := p.Activate(Input{})().(sdk.RequestInputMsg)
		idReq := addrReq.Request.Callback("aws_instance.web")().(sdk.RequestInputMsg)
		if idReq.Request.Mode != sdk.InputRequestText {
			t.Errorf("ID prompt mode = %v, want InputRequestText", idReq.Request.Mode)
		}
		cmd := idReq.Request.Callback("")
		if _, ok := cmd().(sdk.DeactivateMsg); !ok {
			t.Errorf("empty ID → %T, want DeactivateMsg", cmd())
		}
	})

	t.Run("completed form stores address and ID, then confirms", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		addrReq := p.Activate(Input{})().(sdk.RequestInputMsg)
		idReq := addrReq.Request.Callback("aws_instance.web")().(sdk.RequestInputMsg)
		confirmCmd := idReq.Request.Callback("i-123")
		if confirmCmd == nil {
			t.Fatal("the ID should produce a confirm cmd")
		}
		if p.address != "aws_instance.web" || p.id != "i-123" {
			t.Errorf("submit should store address/id, got %q/%q", p.address, p.id)
		}
		req := confirmCmd().(sdk.RequestInputMsg)
		if req.Request.Mode != sdk.InputRequestBool {
			t.Errorf("confirm mode = %v, want InputRequestBool", req.Request.Mode)
		}
	})

	t.Run("declining the confirm returns nil", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addr: "a", ID: "b"})().(sdk.RequestInputMsg)
		if req.Request.Callback("n") != nil {
			t.Error("declining should return nil")
		}
	})
}

func TestPlugin_Start_ShouldImportTheAddressWithTheID(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTestPlugin(svc)
	p.address, p.id = "aws_instance.web", "i-1234"

	driveToTerminal(t, p)

	if len(svc.ImportCalls) != 1 || svc.ImportCalls[0][0] != "aws_instance.web" || svc.ImportCalls[0][1] != "i-1234" {
		t.Errorf("ImportCalls = %v, want one call with addr+id", svc.ImportCalls)
	}
}

func TestPlugin_Keys(t *testing.T) {
	keyP := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}

	t.Run("p opens Plan from the result when Input.OfferPlan is set", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.input.OfferPlan = true
		driveToTerminal(t, p)
		_, cmd := p.Update(keyP)
		if cmd == nil {
			t.Fatal("p should return a cmd")
		}
		if nav, ok := cmd().(sdk.NavigateMsg); !ok || nav.PluginID != "plan" {
			t.Errorf("p → %#v, want NavigateMsg{plan}", cmd())
		}
	})

	t.Run("p does nothing when Input.OfferPlan is off", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		driveToTerminal(t, p)
		if _, cmd := p.Update(keyP); cmd != nil {
			t.Error("p should be ignored")
		}
	})

	t.Run("p and ctrl+r do nothing during the import", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.input.OfferPlan = true
		p.start()
		for _, key := range []tea.KeyMsg{keyP, {Type: tea.KeyCtrlR}} {
			if _, cmd := p.Update(key); cmd != nil {
				t.Errorf("%s should be ignored", key)
			}
		}
	})
}

func TestPlugin_WhenARetrySucceeds_ShouldRunOnSuccessOnlyThen(t *testing.T) {
	refusal := errors.New("refused")
	svc := &sdktest.MockService{ImportFn: func(context.Context, string, string) error { return refusal }}
	p, _ := newTestPlugin(svc)
	type succeeded struct{}
	followUp := func() tea.Cmd { return func() tea.Msg { return succeeded{} } }

	start := p.Activate(Input{Addr: "a", ID: "b", AutoConfirm: true, OnSuccess: followUp})
	if cmd := finish(t, p, start); cmd != nil {
		t.Errorf("a failure returned %#v, want nothing", cmd())
	}
	refusal = nil
	_, retry := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if !p.Busy() {
		t.Fatal("ctrl+r after a failure should import again")
	}
	cmd := finish(t, p, retry)

	if cmd == nil || cmd() != (succeeded{}) {
		t.Error("the retry succeeded without the command of OnSuccess")
	}
	if len(svc.ImportCalls) != 2 || svc.ImportCalls[1] != svc.ImportCalls[0] {
		t.Errorf("ImportCalls = %v, want the same import twice", svc.ImportCalls)
	}
}

// The error can quote the ID, which the user typed.
func TestPlugin_WhenTheImportFails_ShouldLogItWithoutTheErrorText(t *testing.T) {
	var log strings.Builder
	h := sdktest.NewDeps(&sdktest.MockService{ImportFn: func(context.Context, string, string) error {
		return errors.New("no such id: s3cr3t")
	}})
	h.Deps.Logger = slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	p := New(h.Deps.Service).(*Plugin)
	p.Init(h.Deps)

	driveToTerminal(t, p)

	if !strings.Contains(log.String(), "import.error") || strings.Contains(log.String(), "s3cr3t") {
		t.Errorf("log = %q, want the failure without its text", log.String())
	}
}

func TestPlugin_DriveToDone_EmitsEvents(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTestPlugin(svc)
	p.address, p.id = "aws_instance.web", "i-1"

	eventCmd := driveToTerminal(t, p)
	if !p.Ready() {
		t.Fatalf("status = %v, want Done", p.Status())
	}
	if eventCmd != nil {
		t.Errorf("event = %#v, want none: the App invalidates the plan", eventCmd())
	}
}

func TestPlugin_DriveToError_SetsMessage(t *testing.T) {
	svc := &sdktest.MockService{ImportFn: func(context.Context, string, string) error {
		return errors.New("boom")
	}}
	p, _ := newTestPlugin(svc)
	p.address, p.id = "a", "b"

	eventCmd := driveToTerminal(t, p)
	if p.Status() != sdk.StatusError {
		t.Errorf("status = %v, want Error", p.Status())
	}
	if view := p.View(80, 24); !strings.Contains(view, "✗ Import failed: boom") {
		t.Errorf("View() = %q, want the error", view)
	}
	if eventCmd != nil {
		t.Error("failure should not emit events")
	}
}

func TestPlugin_Update(t *testing.T) {
	p, _ := newTestPlugin(&sdktest.MockService{})

	if _, cmd := p.Update(ui.TimerTickMsg{}); cmd != nil {
		t.Error("idle timer tick should be handled with no cmd")
	}

	sdktest.LandTick(t, p.start())
	if _, cmd := p.Update(ui.TimerTickMsg{}); cmd == nil {
		t.Error("a timer tick during the import should return the next one")
	}

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("esc should return a cmd")
	}
	if _, ok := cmd().(sdk.DeactivateMsg); !ok {
		t.Errorf("esc cmd = %T, want DeactivateMsg", cmd())
	}

	if self, cmd := p.Update(struct{}{}); self.(*Plugin) != p || cmd != nil {
		t.Error("unknown msg should return same plugin and nil cmd")
	}
}

func TestPlugin_View(t *testing.T) {
	t.Run("idle shows the form placeholder", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		if !strings.Contains(p.View(80, 24), "Import resource into terraform state") {
			t.Errorf("idle view = %q", p.View(80, 24))
		}
	})

	t.Run("a running import names the address", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.address, p.id = "aws_instance.web", "i-1"
		p.start()
		if got := p.View(80, 24); !strings.Contains(got, "Importing aws_instance.web... 0s") {
			t.Errorf("running view = %q", got)
		}
		if got := p.Stderr(); got != nil {
			t.Errorf("Stderr() = %q, want nothing before the end", got)
		}
	})

	t.Run("done says what was imported and how long it took", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTestPlugin(svc)
		p.address, p.id = "aws_instance.web", "i-1"
		driveToTerminal(t, p)
		if got := p.View(80, 24); !strings.Contains(got, "✓ Imported i-1 as aws_instance.web") || !strings.Contains(got, "Duration: 0s") {
			t.Errorf("done view = %q, want imported message and duration", got)
		}
	})
}

func TestPlugin_Hints(t *testing.T) {
	t.Run("idle offers quit", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		hints := p.Hints()
		if len(hints) == 0 || hints[len(hints)-1].Description != "quit" {
			t.Errorf("idle hints = %+v, want quit", hints)
		}
	})

	t.Run("a running import offers only quit", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.start()
		if hints := p.Hints(); !p.Busy() || !slices.Equal(hints, []sdk.KeyHint{sdk.HintQuit}) {
			t.Errorf("Busy() = %t, hints = %v; want only q", p.Busy(), hints)
		}
	})

	t.Run("done offers quit when Input.OfferPlan is off", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTestPlugin(svc)
		p.address, p.id = "a", "b"
		driveToTerminal(t, p)
		hints := p.Hints()
		if len(hints) != 1 || hints[0].Description != "quit" {
			t.Errorf("done hints = %+v, want [{q quit}]", hints)
		}
	})

	t.Run("done offers plan and cancel when Input.OfferPlan is set", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTestPlugin(svc)
		p.input.OfferPlan = true
		p.address, p.id = "a", "b"
		driveToTerminal(t, p)
		hints := p.Hints()
		if len(hints) != 2 || hints[0].Key != "p" {
			t.Errorf("done hints = %+v, want [{p plan} {Esc cancel}]", hints)
		}
	})

	t.Run("error offers retry and quit", func(t *testing.T) {
		svc := &sdktest.MockService{ImportFn: func(context.Context, string, string) error {
			return errors.New("x")
		}}
		p, _ := newTestPlugin(svc)
		p.address, p.id = "a", "b"
		driveToTerminal(t, p)
		var retry, quit bool
		for _, h := range p.Hints() {
			if h.Description == "retry" {
				retry = true
			}
			if h.Description == "quit" {
				quit = true
			}
		}
		if !retry || !quit {
			t.Errorf("error hints: retry=%v quit=%v, want both", retry, quit)
		}
	})
}

func TestPlugin_HandleContextChanged(t *testing.T) {
	t.Run("resets and clears address/id", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTestPlugin(svc)
		p.address, p.id = "old.addr", "old-id"
		cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})
		if cmd != nil {
			t.Error("HandleContextChanged should return nil cmd")
		}
		if p.address != "" || p.id != "" || p.Status() != sdk.StatusIdle {
			t.Errorf("not reset: addr=%q id=%q status=%v", p.address, p.id, p.Status())
		}
	})

	t.Run("nil Next is a no-op", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.address = "keep"
		if cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil}); cmd != nil {
			t.Error("nil Next should return nil cmd")
		}
		if p.address != "keep" {
			t.Errorf("address mutated on no-op: %q", p.address)
		}
	})
}

func TestImportResultMsg_ShouldBeAChangeOnlyOnSuccess(t *testing.T) {
	var end sdk.ChangeResult = importResultMsg{}
	if !end.Changed() {
		t.Error("a success is no change")
	}
	if end = (importResultMsg{err: errors.New("refused")}); end.Changed() {
		t.Error("a failure is a change")
	}
}

func TestTimer_ShouldStopWithTheRunAndOnASwitch(t *testing.T) {
	svc := &sdktest.MockService{}

	t.Run("the run ends", func(t *testing.T) {
		p, _ := newTestPlugin(svc)
		driveToTerminal(t, p)
		if p.timer.Running() {
			t.Error("the timer still runs")
		}
	})

	t.Run("the directory or workspace changes", func(t *testing.T) {
		p, _ := newTestPlugin(svc)
		p.start()
		p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})
		if p.timer.Running() || p.Status() != sdk.StatusIdle {
			t.Errorf("timer runs = %t, status = %v; want a plugin at rest", p.timer.Running(), p.Status())
		}
	})
}
