package taint

import (
	"context"
	"errors"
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

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "taint" {
		t.Errorf("ID() = %q, want %q", p.ID(), "taint")
	}
	if p.Name() != "Taint" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Taint")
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

func TestPlugin_ImplementsCancellableAndBusy(t *testing.T) {
	p := New(&sdktest.MockService{})
	if _, ok := p.(sdk.Cancellable); !ok {
		t.Error("taint must implement sdk.Cancellable (promoted from ActionRunner)")
	}
	if _, ok := p.(sdk.Busy); !ok {
		t.Error("taint must implement sdk.Busy (promoted from ActionRunner)")
	}
}

// TestPlugin_DoesNotImplementStdoutEmitter pins the contract: taint emits no
// stdout content (success/failure flows through stderr + exit code).
func TestPlugin_DoesNotImplementStdoutEmitter(t *testing.T) {
	p := New(&sdktest.MockService{})
	if _, ok := p.(sdk.StdoutEmitter); ok {
		t.Error("taint must not implement sdk.StdoutEmitter (no stdout content)")
	}
}

func TestPlugin_Activate(t *testing.T) {
	t.Run("stores input and addresses, requests confirmation", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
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
		p, _ := newTestPlugin(&sdktest.MockService{})
		cmd := p.Activate(Input{Addrs: nil})
		if cmd == nil {
			t.Fatal("Activate() with no addresses should return a cmd")
		}
		if _, ok := cmd().(sdk.DeactivateMsg); !ok {
			t.Errorf("Activate cmd = %T, want sdk.DeactivateMsg", cmd())
		}
	})

	t.Run("while busy returns nil", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addrs: []string{"a"}})().(sdk.RequestInputMsg)
		req.Request.Callback("y") // → Start → Loading
		if !p.Busy() {
			t.Fatal("precondition: plugin should be Busy after confirm")
		}
		if cmd := p.Activate(Input{Addrs: []string{"b"}}); cmd != nil {
			t.Error("Activate() while busy should return nil")
		}
	})
}

// runHeadless walks the cmd chain returned by Activate, failing on any
// sdk.RequestInputMsg and feeding every other message back through Update
// until the runner reaches a terminal status.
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
	t.Run("runs without prompting and reports success on stderr", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		cmd := p.Activate(Input{Addrs: []string{"aws_instance.web"}, AutoConfirm: true})
		if cmd == nil {
			t.Fatal("Activate() with AutoConfirm should return a start cmd")
		}
		runHeadless(t, p, cmd)
		if p.Status() != sdk.StatusDone {
			t.Fatalf("status = %v, want Done", p.Status())
		}
		if got := string(p.Stderr()); got != "✓ Tainted aws_instance.web\n" {
			t.Errorf("Stderr() = %q, want the tainted line", got)
		}
		if p.ExitCode() != 0 {
			t.Errorf("ExitCode() = %d, want 0", p.ExitCode())
		}
	})

	t.Run("runs without prompting and reports failure on stderr", func(t *testing.T) {
		svc := &sdktest.MockService{TaintFn: func(context.Context, string) error {
			return errors.New("lock held")
		}}
		p, _ := newTestPlugin(svc)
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
}

func TestPlugin_Confirm(t *testing.T) {
	t.Run("single-address prompt and accept starts the run", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addrs: []string{"aws_instance.web"}})().(sdk.RequestInputMsg)
		if !strings.Contains(req.Request.Prompt, "aws_instance.web") {
			t.Errorf("prompt = %q, want the address", req.Request.Prompt)
		}
		if start := req.Request.Callback("y"); start == nil {
			t.Error("accepting confirmation should return a start cmd")
		}
		if !p.Busy() {
			t.Error("accepting confirmation should put the runner in Loading")
		}
	})

	t.Run("multi-address prompt lists count", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addrs: []string{"a", "b", "c"}})().(sdk.RequestInputMsg)
		if !strings.Contains(req.Request.Prompt, "3 resources") {
			t.Errorf("prompt = %q, want '3 resources'", req.Request.Prompt)
		}
	})

	t.Run("declining returns nil", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		req := p.Activate(Input{Addrs: []string{"a"}})().(sdk.RequestInputMsg)
		if req.Request.Callback("n") != nil {
			t.Error("declining confirmation should return nil")
		}
	})
}

func TestPlugin_Spec(t *testing.T) {
	t.Run("metadata wires terraform taint semantics", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.addresses = []string{"a"}
		spec := p.spec()
		if spec.Name != "taint" {
			t.Errorf("Name = %q, want taint", spec.Name)
		}
		if spec.OfferPlan {
			t.Error("taint should offer no plan shortcut unless Input.OfferPlan is set")
		}
		if spec.ErrorLabel != "Taint failed" {
			t.Errorf("ErrorLabel = %q", spec.ErrorLabel)
		}
		if len(spec.OnSuccess) != 1 {
			t.Fatalf("OnSuccess len = %d, want 1", len(spec.OnSuccess))
		}
		if _, ok := spec.OnSuccess[0].(sdk.PlanInvalidatedEvent); !ok {
			t.Errorf("OnSuccess[0] = %T, want PlanInvalidatedEvent", spec.OnSuccess[0])
		}
	})

	t.Run("Input.OfferPlan offers the plan shortcut on success", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.input = Input{OfferPlan: true}
		if !p.spec().OfferPlan {
			t.Error("spec.OfferPlan = false, want true when Input.OfferPlan is set")
		}
	})

	t.Run("Run taints every address in order", func(t *testing.T) {
		var calls []string
		svc := &sdktest.MockService{TaintFn: func(_ context.Context, addr string) error {
			calls = append(calls, addr)
			return nil
		}}
		p, _ := newTestPlugin(svc)
		p.addresses = []string{"a", "b"}
		done, err := p.spec().Run(context.Background())
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if strings.Join(done, ",") != "a,b" || strings.Join(calls, ",") != "a,b" {
			t.Errorf("done=%v calls=%v, want both [a b]", done, calls)
		}
	})

	t.Run("Run stops at the first failure, reporting prior successes", func(t *testing.T) {
		n := 0
		svc := &sdktest.MockService{TaintFn: func(_ context.Context, addr string) error {
			n++
			if n >= 2 {
				return errors.New("denied")
			}
			return nil
		}}
		p, _ := newTestPlugin(svc)
		p.addresses = []string{"a", "b", "c"}
		done, err := p.spec().Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "b") {
			t.Errorf("err = %v, want failure mentioning 'b'", err)
		}
		if len(done) != 1 || done[0] != "a" {
			t.Errorf("done = %v, want [a] (succeeded before failure)", done)
		}
	})

	t.Run("labels reflect single vs multiple addresses", func(t *testing.T) {
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.addresses = []string{"aws_instance.web"}
		if got := p.spec().Running(); got != "Tainting aws_instance.web" {
			t.Errorf("Running() = %q", got)
		}
		if got := p.spec().Done([]string{"aws_instance.web"}); got != "✓ Tainted aws_instance.web" {
			t.Errorf("Done(single) = %q", got)
		}
		p.addresses = []string{"a", "b", "c"}
		if got := p.spec().Running(); got != "Tainting 3 resources" {
			t.Errorf("Running(multi) = %q", got)
		}
		if got := p.spec().Done([]string{"a", "b", "c"}); got != "✓ Tainted 3 resources" {
			t.Errorf("Done(multi) = %q", got)
		}
		if p.spec().Idle == "" {
			t.Error("Idle text should be set")
		}
	})
}

func TestPlugin_Update(t *testing.T) {
	p, _ := newTestPlugin(&sdktest.MockService{})

	// Async messages are consumed by the runner (timer tick while idle → nil).
	if _, cmd := p.Update(ui.TimerTickMsg{}); cmd != nil {
		t.Error("idle timer tick should be handled with no cmd")
	}

	// Keys route to the runner's standard key handling (esc in idle deactivates).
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
}

func TestPlugin_View_DelegatesToRunner(t *testing.T) {
	p, _ := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{Addrs: []string{"a"}}) // arms → Idle view
	if !strings.Contains(p.View(80, 24), "Waiting for confirmation") {
		t.Errorf("View() = %q, want the armed idle text", p.View(80, 24))
	}
}

func TestPlugin_HandleContextChanged(t *testing.T) {
	t.Run("resets and clears addresses", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTestPlugin(svc)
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
		p, _ := newTestPlugin(&sdktest.MockService{})
		p.addresses = []string{"keep"}
		if cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil}); cmd != nil {
			t.Error("nil Next should return nil cmd")
		}
		if len(p.addresses) != 1 {
			t.Errorf("addresses mutated on no-op: %v", p.addresses)
		}
	})
}

func TestPlugin_GivenABatchQuestion_WhenThePinsChange_ShouldCloseIt(t *testing.T) {
	p, h := newTestPlugin(&sdktest.MockService{})
	h.Ctx.Pins = sdk.Pins{"a", "b"}
	req := p.Activate(Input{Addrs: []string{"a", "b"}, Batch: true})().(sdk.RequestInputMsg).Request

	h.Ctx = h.Ctx.WithPins(sdk.Pins{"a"})

	if _, closed := req.Reword(); closed != "the pinned resources are different now" {
		t.Errorf("closed = %q, want the changed pins", closed)
	}
}
