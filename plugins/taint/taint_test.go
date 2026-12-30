package taint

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

// verbCase is what one of the two verbs shows and runs.
type verbCase struct {
	id, name, description string
	newPlugin             func(sdk.Service) sdk.Plugin
	onePrompt, manyPrompt string
	running, runningMany  string
	doneOne, doneMany     string
	errorLabel            string
	service               func(own, other func(context.Context, string) error) *sdktest.MockService
}

var verbCases = []verbCase{
	{
		id: "taint", name: "Taint", description: "Mark resources for recreation on next apply",
		newPlugin:  New,
		onePrompt:  "Taint aws_instance.web? (will recreate on next apply) (y/n)",
		manyPrompt: "Taint 3 resources? (will recreate on next apply) (y/n)",
		running:    "Tainting aws_instance.web", runningMany: "Tainting 3 resources",
		doneOne: "✓ Tainted aws_instance.web", doneMany: "✓ Tainted 3 resources",
		errorLabel: "Taint failed",
		service: func(own, other func(context.Context, string) error) *sdktest.MockService {
			return &sdktest.MockService{TaintFn: own, UntaintFn: other}
		},
	},
	{
		id: "untaint", name: "Untaint", description: "Remove taint mark from resources",
		newPlugin:  NewUntaint,
		onePrompt:  "Untaint aws_instance.web? (y/n)",
		manyPrompt: "Untaint 3 resources? (y/n)",
		running:    "Untainting aws_instance.web", runningMany: "Untainting 3 resources",
		doneOne: "✓ Untainted aws_instance.web", doneMany: "✓ Untainted 3 resources",
		errorLabel: "Untaint failed",
		service: func(own, other func(context.Context, string) error) *sdktest.MockService {
			return &sdktest.MockService{UntaintFn: own, TaintFn: other}
		},
	},
}

func forEachVerb(t *testing.T, test func(t *testing.T, v verbCase)) {
	t.Helper()
	for _, v := range verbCases {
		t.Run(v.id, func(t *testing.T) { test(t, v) })
	}
}

// serviceFor returns a service whose method for the verb is own, and whose
// method for the other verb fails the test.
func (v verbCase) serviceFor(t *testing.T, own func(context.Context, string) error) *sdktest.MockService {
	t.Helper()
	return v.service(own, func(_ context.Context, addr string) error {
		t.Errorf("%s ran the other verb's service method on %q", v.id, addr)
		return nil
	})
}

func (v verbCase) newTestPlugin(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
	h := sdktest.NewDeps(svc)
	p := v.newPlugin(svc).(*Plugin)
	p.Init(h.Deps)
	return p, h
}

func TestPlugin_Lifecycle(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		svc := &sdktest.MockService{}
		p := v.newPlugin(svc)

		if p.ID() != v.id {
			t.Errorf("ID() = %q, want %q", p.ID(), v.id)
		}
		if p.Name() != v.name {
			t.Errorf("Name() = %q, want %q", p.Name(), v.name)
		}
		if p.Description() != v.description {
			t.Errorf("Description() = %q, want %q", p.Description(), v.description)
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
	})
}

// The App and the commands find these by interface, so a missing one fails silently.
func TestPlugin_OptionalInterfaces(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p := v.newPlugin(&sdktest.MockService{})
		if _, ok := p.(sdk.Busy); !ok {
			t.Errorf("%s must implement sdk.Busy", v.id)
		}
		if _, ok := p.(sdk.Statusable); !ok {
			t.Errorf("%s must implement sdk.Statusable", v.id)
		}
		if _, ok := p.(sdk.StderrEmitter); !ok {
			t.Errorf("%s must implement sdk.StderrEmitter", v.id)
		}
		if _, ok := p.(sdk.ExitCoder); !ok {
			t.Errorf("%s must implement sdk.ExitCoder", v.id)
		}
	})
}

// TestPlugin_DoesNotImplementStdoutEmitter pins the contract: neither verb emits
// stdout content (success/failure flows through stderr + exit code).
func TestPlugin_DoesNotImplementStdoutEmitter(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p := v.newPlugin(&sdktest.MockService{})
		if _, ok := p.(sdk.StdoutEmitter); ok {
			t.Errorf("%s must not implement sdk.StdoutEmitter (no stdout content)", v.id)
		}
	})
}

func TestPlugin_Activate(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		t.Run("stores input and addresses, requests confirmation", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			cmd := p.Activate(Input{Addrs: []string{"aws_instance.web", "aws_instance.db"}, JSON: true})
			if cmd == nil {
				t.Fatal("Activate() should return a confirm cmd")
			}
			if len(p.addresses) != 2 || p.addresses[0] != "aws_instance.web" {
				t.Errorf("addresses = %v, want the two supplied addrs", p.addresses)
			}
			if !p.input.JSON {
				t.Error("Input should be stored on plugin state")
			}
			req, ok := cmd().(sdk.RequestInputMsg)
			if !ok {
				t.Fatalf("Activate cmd = %T, want sdk.RequestInputMsg", cmd())
			}
			if req.Request.Mode != sdk.InputRequestBool {
				t.Errorf("request mode = %v, want InputRequestBool", req.Request.Mode)
			}
		})

		t.Run("no addresses deactivates", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			cmd := p.Activate(Input{Addrs: nil})
			if cmd == nil {
				t.Fatal("Activate() with no addresses should return a cmd")
			}
			if _, ok := cmd().(sdk.DeactivateMsg); !ok {
				t.Errorf("Activate cmd = %T, want sdk.DeactivateMsg", cmd())
			}
		})

		t.Run("while busy returns nil", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: []string{"a"}})().(sdk.RequestInputMsg)
			req.Request.Callback("y") // → Start → Loading
			if !p.Busy() {
				t.Fatal("precondition: plugin should be Busy after confirm")
			}
			if cmd := p.Activate(Input{Addrs: []string{"b"}}); cmd != nil {
				t.Error("Activate() while busy should return nil")
			}
		})
	})
}

// runHeadless walks the cmd chain returned by Activate, failing on any
// sdk.RequestInputMsg and feeding every other message back through Update
// until the plugin reaches a terminal status.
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
	forEachVerb(t, func(t *testing.T, v verbCase) {
		t.Run("runs without prompting and reports success on stderr", func(t *testing.T) {
			p, _ := v.newTestPlugin(v.serviceFor(t, nil))
			cmd := p.Activate(Input{Addrs: []string{"aws_instance.web"}, AutoConfirm: true})
			if cmd == nil {
				t.Fatal("Activate() with AutoConfirm should return a start cmd")
			}
			runHeadless(t, p, cmd)
			if p.Status() != sdk.StatusDone {
				t.Fatalf("status = %v, want Done", p.Status())
			}
			if got := string(p.Stderr()); got != v.doneOne+"\n" {
				t.Errorf("Stderr() = %q, want %q", got, v.doneOne+"\n")
			}
			if p.ExitCode() != 0 {
				t.Errorf("ExitCode() = %d, want 0", p.ExitCode())
			}
		})

		t.Run("runs without prompting and reports failure on stderr", func(t *testing.T) {
			svc := v.serviceFor(t, func(context.Context, string) error {
				return errors.New("lock held")
			})
			p, _ := v.newTestPlugin(svc)
			runHeadless(t, p, p.Activate(Input{Addrs: []string{"aws_instance.web"}, AutoConfirm: true}))
			if p.Status() != sdk.StatusError {
				t.Fatalf("status = %v, want Error", p.Status())
			}
			if got := string(p.Stderr()); got != "aws_instance.web: lock held\n" {
				t.Errorf("Stderr() = %q, want the error line", got)
			}
			if p.ExitCode() != 1 {
				t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
			}
		})
	})
}

func TestPlugin_Confirm(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		t.Run("single-address prompt and accept starts the run", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: []string{"aws_instance.web"}})().(sdk.RequestInputMsg)
			if req.Request.Prompt != v.onePrompt {
				t.Errorf("prompt = %q, want %q", req.Request.Prompt, v.onePrompt)
			}
			if start := req.Request.Callback("y"); start == nil {
				t.Error("accepting confirmation should return a start cmd")
			}
			if !p.Busy() {
				t.Error("accepting confirmation should put the plugin in Loading")
			}
		})

		t.Run("multi-address question counts the addresses and lists each", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: []string{"a", "b", "c"}})().(sdk.RequestInputMsg).Request
			if req.Prompt != v.manyPrompt || !slices.Equal(req.Lines, []string{"  a", "  b", "  c"}) {
				t.Errorf("question = %q with the lines %q, want %q", req.Prompt, req.Lines, v.manyPrompt)
			}
		})

		t.Run("declining returns nil", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: []string{"a"}})().(sdk.RequestInputMsg)
			if req.Request.Callback("n") != nil {
				t.Error("declining confirmation should return nil")
			}
		})
	})
}

func TestPlugin_Run_ShouldCallTheVerbOnEveryAddressInOrder(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		var calls []string
		p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "", 0, &calls))

		runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b"}, AutoConfirm: true}))

		if strings.Join(calls, ",") != "a,b" || p.Status() != sdk.StatusDone {
			t.Errorf("calls = %v, status = %v; want [a b] and Done", calls, p.Status())
		}
	})
}

func TestPlugin_Run_GivenAFailureMidway_ShouldStopAndCountWhatIsDone(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		var calls []string
		p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 1, &calls))

		runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b", "c"}, AutoConfirm: true}))

		if strings.Join(calls, ",") != "a,b" {
			t.Errorf("calls = %v, want [a b]", calls)
		}
		partial := "1 of 3 " + strings.ToLower(v.name) + "ed\n"
		if got := p.View(80, 24); !strings.HasPrefix(got, partial) || !strings.Contains(got, "✗ "+v.errorLabel+": b: lock held") {
			t.Errorf("View() = %q, want the count above the error", got)
		}
		if hints := p.Hints(); !slices.Equal(hints, (sdk.HintSetRetry | sdk.HintSetBack).Hints()) {
			t.Errorf("hints = %v, want retry and Esc back", hints)
		}
		if got, want := string(p.Stderr()), partial+"b: lock held\n"; got != want || p.ExitCode() != 1 {
			t.Errorf("Stderr() = %q, ExitCode() = %d; want %q and 1", got, p.ExitCode(), want)
		}

		p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		if got := p.View(80, 24); !strings.HasPrefix(got, partial+v.runningMany+"... ") {
			t.Errorf("View() during the retry = %q, want the count above the running phrase", got)
		}
	})
}

func TestTaintResultMsg_ShouldBeAChangeOnceAnAddressIsDone(t *testing.T) {
	refusal := errors.New("refused")
	for name, tc := range map[string]struct {
		end  sdk.ChangeResult
		want bool
	}{
		"success":         {taintResultMsg{done: []string{"a"}}, true},
		"failure midway":  {taintResultMsg{done: []string{"a"}, err: refusal}, true},
		"nothing changed": {taintResultMsg{err: refusal}, false},
	} {
		if got := tc.end.Changed(); got != tc.want {
			t.Errorf("%s: Changed() = %t, want %t", name, got, tc.want)
		}
	}
}

func TestPlugin_View_ShouldNameOneAddressAndCountSeveral(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		for _, tc := range []struct {
			addrs         []string
			running, done string
		}{
			{[]string{"aws_instance.web"}, v.running, v.doneOne},
			{[]string{"a", "b", "c"}, v.runningMany, v.doneMany},
		} {
			p, _ := v.newTestPlugin(v.serviceFor(t, nil))
			start := p.Activate(Input{Addrs: tc.addrs, AutoConfirm: true})
			if got := p.View(80, 24); !strings.Contains(got, tc.running+"... 0s") {
				t.Errorf("running view = %q, want %q", got, tc.running)
			}
			if got := p.Stderr(); got != nil {
				t.Errorf("Stderr() = %q, want nothing before the end", got)
			}
			runHeadless(t, p, start)
			if got := p.View(80, 24); !strings.Contains(got, tc.done+"\n") || !strings.Contains(got, "Duration: 0s") {
				t.Errorf("done view = %q, want %q and the duration", got, tc.done)
			}
		}
	})
}

func TestPlugin_Keys(t *testing.T) {
	keyP := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	forEachVerb(t, func(t *testing.T, v verbCase) {
		for _, offered := range []bool{true, false} {
			p, _ := v.newTestPlugin(v.serviceFor(t, nil))
			start := p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true, OfferPlan: offered})
			for _, key := range []tea.KeyMsg{keyP, {Type: tea.KeyCtrlR}} {
				if _, cmd := p.Update(key); cmd != nil {
					t.Errorf("%s during the run should be ignored", key)
				}
			}
			runHeadless(t, p, start)

			_, cmd := p.Update(keyP)
			hints := p.Hints()
			if !offered {
				if cmd != nil || !slices.Equal(hints, []sdk.KeyHint{sdk.HintBack}) {
					t.Errorf("without OfferPlan: p returned a command = %t, hints = %v; want only Esc back", cmd != nil, hints)
				}
				continue
			}
			if cmd == nil || cmd() != (sdk.NavigateMsg{PluginID: "plan"}) {
				t.Error("p should open Plan")
			}
			if !slices.Equal(hints, []sdk.KeyHint{{Key: "p", Description: "plan"}, sdk.HintCancel}) {
				t.Errorf("hints = %v, want p and Esc cancel", hints)
			}
		}
	})
}

// The App sends every plugin the end of every run.
func TestPlugin_GivenARun_WhenTheOtherVerbEnds_ShouldStayBusy(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(v.serviceFor(t, nil))
		p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true, OnSuccess: func() tea.Cmd {
			t.Error("the other verb's end ran the follow-up")
			return nil
		}})
		other := map[string]string{"taint": "untaint", "untaint": "taint"}[v.id]

		p.Update(taintResultMsg{verb: other, done: []string{"b"}})

		if !p.Busy() || p.done != nil {
			t.Errorf("Busy() = %t, done = %v; want the end of %s ignored", p.Busy(), p.done, other)
		}
	})
}

// The error can quote the address, which the user typed.
func TestPlugin_WhenTheRunFails_ShouldLogItWithoutTheErrorText(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		var log strings.Builder
		h := sdktest.NewDeps(v.serviceFor(t, func(context.Context, string) error { return errors.New("no such key: s3cr3t") }))
		h.Deps.Logger = slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
		p := v.newPlugin(h.Deps.Service).(*Plugin)
		p.Init(h.Deps)

		runHeadless(t, p, p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true}))

		if !strings.Contains(log.String(), "msg="+v.id+".error") || strings.Contains(log.String(), "s3cr3t") {
			t.Errorf("log = %q, want the failure without its text", log.String())
		}
	})
}

func TestTimer_ShouldTickDuringTheRunAndStopWithItOrOnASwitch(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		svc := v.serviceFor(t, nil)
		p, _ := v.newTestPlugin(svc)
		start := p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true})
		sdktest.LandTick(t, start)
		if _, cmd := p.Update(ui.TimerTickMsg{}); cmd == nil {
			t.Error("a tick during the run should return the next one")
		}

		p.Update(taintResultMsg{verb: v.id, done: []string{"a"}})
		if p.timer.Running() {
			t.Error("the timer still runs after the end")
		}

		p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true})
		p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})
		if p.timer.Running() || p.Status() != sdk.StatusIdle {
			t.Errorf("after a switch: timer runs = %t, status = %v; want a plugin at rest", p.timer.Running(), p.Status())
		}
	})
}

func TestPlugin_Update(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(&sdktest.MockService{})

		// A timer tick while idle starts nothing.
		if _, cmd := p.Update(ui.TimerTickMsg{}); cmd != nil {
			t.Error("idle timer tick should be handled with no cmd")
		}

		// Esc in idle deactivates.
		_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if cmd == nil {
			t.Fatal("esc should return a cmd")
		}
		if _, ok := cmd().(sdk.DeactivateMsg); !ok {
			t.Errorf("esc cmd = %T, want DeactivateMsg", cmd())
		}

		// Unknown messages are inert.
		if self, cmd := p.Update(struct{}{}); self.(*Plugin) != p || cmd != nil {
			t.Error("unknown msg should return same plugin and nil cmd")
		}
	})
}

func TestPlugin_View_GivenAnOpenQuestion_ShouldSayThatItWaits(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(&sdktest.MockService{})
		p.Activate(Input{Addrs: []string{"a"}}) // Idle view
		if !strings.Contains(p.View(80, 24), "Waiting for confirmation") {
			t.Errorf("View() = %q, want the idle text", p.View(80, 24))
		}
	})
}

func TestPlugin_HandleContextChanged(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		t.Run("resets and clears addresses", func(t *testing.T) {
			svc := &sdktest.MockService{}
			p, _ := v.newTestPlugin(svc)
			p.Activate(Input{Addrs: []string{"a", "b"}})
			cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})
			if cmd != nil {
				t.Error("HandleContextChanged should return nil cmd")
			}
			if p.addresses != nil {
				t.Errorf("addresses = %v, want nil", p.addresses)
			}
			if p.Status() != sdk.StatusIdle {
				t.Errorf("status = %v, want StatusIdle", p.Status())
			}
		})

		t.Run("nil Next is a no-op", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			p.addresses = []string{"keep"}
			if cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil}); cmd != nil {
				t.Error("nil Next should return nil cmd")
			}
			if len(p.addresses) != 1 {
				t.Errorf("addresses mutated on no-op: %v", p.addresses)
			}
		})
	})
}

// ask activates the plugin on addr and returns the confirmation it requests.
func ask(t *testing.T, p *Plugin, addr string) sdk.InputRequest {
	t.Helper()
	msg, ok := p.Activate(Input{Addrs: []string{addr}})().(sdk.RequestInputMsg)
	if !ok {
		t.Fatalf("Activate(%q) did not request confirmation", addr)
	}
	return msg.Request
}

func TestPlugin_Confirm_GivenAReplacedQuestion_ShouldRunOnlyTheLatest(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		var calls []string
		p, _ := v.newTestPlugin(v.serviceFor(t, func(_ context.Context, addr string) error {
			calls = append(calls, addr)
			return nil
		}))
		first := ask(t, p, "a")
		second := ask(t, p, "b")

		if cmd := first.Callback("y"); cmd != nil {
			t.Error("y to a replaced question should return nil")
		}
		if p.Busy() {
			t.Fatal("y to a replaced question should start nothing")
		}

		runHeadless(t, p, second.Callback("y"))
		if strings.Join(calls, ",") != "b" {
			t.Errorf("calls = %v, want [b]", calls)
		}
	})
}

func TestPlugin_Confirm_GivenAContextChange_ShouldRunNothing(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		ran := func(where string) func(context.Context, string) error {
			return func(_ context.Context, addr string) error {
				t.Errorf("%s ran on the %s service for %q", v.id, where, addr)
				return nil
			}
		}
		p, _ := v.newTestPlugin(v.serviceFor(t, ran("old")))
		req := ask(t, p, "a")
		p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: v.serviceFor(t, ran("new"))}})

		cmd := req.Callback("y")
		if p.Busy() {
			t.Error("y after a context change should start nothing")
		}
		if cmd != nil {
			t.Error("y after a context change should return nil")
			runHeadless(t, p, cmd)
		}
	})
}

func TestPlugin_Confirm_GivenAPinsOnlyChange_ShouldStillRunTheQuestion(t *testing.T) {
	reasons := map[string]sdk.ContextChangeReason{
		"pins changed": sdk.ContextPinsChanged,
	}
	forEachVerb(t, func(t *testing.T, v verbCase) {
		for name, reason := range reasons {
			t.Run(name, func(t *testing.T) {
				var calls []string
				svc := v.serviceFor(t, func(_ context.Context, addr string) error {
					calls = append(calls, addr)
					return nil
				})
				p, _ := v.newTestPlugin(svc)
				req := ask(t, p, "a")
				p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}, Reason: reason})

				cmd := req.Callback("y")
				if !p.Busy() {
					t.Fatal("y after a pins-only change should start the run")
				}
				running := v.name + "ing a"
				if got := p.View(80, 24); !strings.Contains(got, running) {
					t.Errorf("View() = %q, want %q", got, running)
				}
				runHeadless(t, p, cmd)
				if strings.Join(calls, ",") != "a" {
					t.Errorf("calls = %v, want [a]", calls)
				}
				if got, want := string(p.Stderr()), "✓ "+v.name+"ed a\n"; got != want {
					t.Errorf("Stderr() = %q, want %q", got, want)
				}
			})
		}
	})
}

func (v verbCase) recordingServiceFailingOn(t *testing.T, addr string, failures int, calls *[]string) *sdktest.MockService {
	t.Helper()
	return v.serviceFor(t, func(_ context.Context, got string) error {
		*calls = append(*calls, got)
		if got == addr && failures > 0 {
			failures--
			return errors.New("lock held")
		}
		return nil
	})
}

func pressRetryAndFinish(t *testing.T, p *Plugin) {
	t.Helper()
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	runHeadless(t, p, cmd)
}

func TestPlugin_Retry_GivenAPartialFailure_ShouldContinueWithTheFailedAddress(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		partial := "1 of 3 " + strings.ToLower(v.name) + "ed"

		t.Run("the retry succeeds", func(t *testing.T) {
			var calls []string
			p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 1, &calls))
			runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b", "c"}, AutoConfirm: true}))

			pressRetryAndFinish(t, p)

			if got := strings.Join(calls, ","); got != "a,b,b,c" {
				t.Errorf("calls = %s, want a,b,b,c", got)
			}
			if p.Status() != sdk.StatusDone {
				t.Fatalf("status = %v, want Done", p.Status())
			}
			if got := p.View(80, 24); !strings.Contains(got, v.doneMany) {
				t.Errorf("View() = %q, want %q", got, v.doneMany)
			}
		})

		t.Run("the follow-up runs only after the whole batch", func(t *testing.T) {
			var calls []string
			followUps := 0
			p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 1, &calls))
			type followed struct{}
			finish := func(start tea.Cmd) tea.Cmd {
				msg := start()
				if batch, ok := msg.(tea.BatchMsg); ok {
					msg = batch[0]()
				}
				_, cmd := p.Update(msg)
				return cmd
			}
			cmd := finish(p.Activate(Input{Addrs: []string{"a", "b"}, AutoConfirm: true, OnSuccess: func() tea.Cmd {
				followUps++
				return func() tea.Msg { return followed{} }
			}}))
			if cmd != nil || followUps != 0 {
				t.Errorf("after the failure: command = %t, %d follow-ups; want neither", cmd != nil, followUps)
			}

			_, retry := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
			cmd = finish(retry)

			if followUps != 1 || cmd == nil || cmd() != (followed{}) {
				t.Errorf("after the retry: %d follow-ups, want one and its command", followUps)
			}
		})

		t.Run("asking for no address leaves the retry as it was", func(t *testing.T) {
			var calls []string
			p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 1, &calls))
			runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b"}, AutoConfirm: true}))

			p.Activate(Input{})

			pressRetryAndFinish(t, p)
			if got := strings.Join(calls, ","); got != "a,b,b" {
				t.Errorf("calls = %s, want a,b,b", got)
			}
		})

		t.Run("the retry fails on the same address", func(t *testing.T) {
			var calls []string
			p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 2, &calls))
			runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b", "c"}, AutoConfirm: true}))

			pressRetryAndFinish(t, p)

			if got := p.View(80, 24); !strings.Contains(got, partial) {
				t.Errorf("View() = %q, want %q", got, partial)
			}
			pressRetryAndFinish(t, p)
			if got := strings.Join(calls, ","); got != "a,b,b,b,c" {
				t.Errorf("calls = %s, want a,b,b,b,c", got)
			}
		})

		t.Run("a new run after the failure starts from its own first address", func(t *testing.T) {
			var calls []string
			p, _ := v.newTestPlugin(v.recordingServiceFailingOn(t, "b", 1, &calls))
			runHeadless(t, p, p.Activate(Input{Addrs: []string{"a", "b", "c"}, AutoConfirm: true}))

			start := p.Activate(Input{Addrs: []string{"d", "e"}, AutoConfirm: true})

			if got := p.View(80, 24); strings.Contains(got, partial) {
				t.Errorf("View() = %q, want no count of the earlier run", got)
			}
			runHeadless(t, p, start)
			if got := strings.Join(calls, ","); got != "a,b,d,e" {
				t.Errorf("calls = %s, want a,b,d,e", got)
			}
		})
	})
}

func TestPlugin_GivenARun_ShouldNotHintEsc(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(&sdktest.MockService{})

		p.Activate(Input{Addrs: []string{"a"}, AutoConfirm: true})

		if hints := p.Hints(); !p.Busy() || !slices.Equal(hints, []sdk.KeyHint{sdk.HintQuit}) {
			t.Errorf("Busy() = %t, hints = %v; want only q", p.Busy(), hints)
		}
	})
}
