package taint

import (
	"context"
	"errors"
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
		manyPrompt: "Taint 3 resources? (will recreate on next apply)\n  a\n  b\n  c (y/n)",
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
		manyPrompt: "Untaint 3 resources?\n  a\n  b\n  c (y/n)",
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

func TestPlugin_ImplementsCancellableAndBusy(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p := v.newPlugin(&sdktest.MockService{})
		if _, ok := p.(sdk.Cancellable); !ok {
			t.Errorf("%s must implement sdk.Cancellable (promoted from ActionRunner)", v.id)
		}
		if _, ok := p.(sdk.Busy); !ok {
			t.Errorf("%s must implement sdk.Busy (promoted from ActionRunner)", v.id)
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
				t.Error("accepting confirmation should put the runner in Loading")
			}
		})

		t.Run("multi-address prompt lists count and addresses", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: []string{"a", "b", "c"}})().(sdk.RequestInputMsg)
			if req.Request.Prompt != v.manyPrompt {
				t.Errorf("prompt = %q, want %q", req.Request.Prompt, v.manyPrompt)
			}
		})

		t.Run("without a list to point to, every one of twelve addresses is named", func(t *testing.T) {
			addrs := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			req := p.Activate(Input{Addrs: addrs})().(sdk.RequestInputMsg)
			want := strings.Replace(v.manyPrompt, "3 resources", "12 resources", 1)
			want = strings.Replace(want, "  c (y/n)", "  c\n  d\n  e\n  f\n  g\n  h\n  i\n  j\n  k\n  l (y/n)", 1)
			if req.Request.Prompt != want {
				t.Errorf("prompt = %q, want %q", req.Request.Prompt, want)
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

func TestPlugin_Spec(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		t.Run("metadata wires the terraform verb", func(t *testing.T) {
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			p.addresses = []string{"a"}
			spec := p.spec()
			if spec.Name != v.id {
				t.Errorf("Name = %q, want %q", spec.Name, v.id)
			}
			if spec.OfferPlan {
				t.Error("no plan shortcut should be offered unless Input.OfferPlan is set")
			}
			if spec.ErrorLabel != v.errorLabel {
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
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			p.input = Input{OfferPlan: true}
			if !p.spec().OfferPlan {
				t.Error("spec.OfferPlan = false, want true when Input.OfferPlan is set")
			}
		})

		t.Run("Run calls the verb on every address in order", func(t *testing.T) {
			var calls []string
			svc := v.serviceFor(t, func(_ context.Context, addr string) error {
				calls = append(calls, addr)
				return nil
			})
			p, _ := v.newTestPlugin(svc)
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
			svc := v.serviceFor(t, func(_ context.Context, addr string) error {
				n++
				if n >= 2 {
					return errors.New("denied")
				}
				return nil
			})
			p, _ := v.newTestPlugin(svc)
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
			p, _ := v.newTestPlugin(&sdktest.MockService{})
			p.addresses = []string{"aws_instance.web"}
			if got := p.spec().Running(); got != v.running {
				t.Errorf("Running() = %q", got)
			}
			if got := p.spec().Done([]string{"aws_instance.web"}); got != v.doneOne {
				t.Errorf("Done(single) = %q", got)
			}
			p.addresses = []string{"a", "b", "c"}
			if got := p.spec().Running(); got != v.runningMany {
				t.Errorf("Running(multi) = %q", got)
			}
			if got := p.spec().Done([]string{"a", "b", "c"}); got != v.doneMany {
				t.Errorf("Done(multi) = %q", got)
			}
			if p.spec().Idle == "" {
				t.Error("Idle text should be set")
			}
		})
	})
}

func TestPlugin_Update(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(&sdktest.MockService{})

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
	})
}

func TestPlugin_View_DelegatesToRunner(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, _ := v.newTestPlugin(&sdktest.MockService{})
		p.Activate(Input{Addrs: []string{"a"}}) // arms → Idle view
		if !strings.Contains(p.View(80, 24), "Waiting for confirmation") {
			t.Errorf("View() = %q, want the armed idle text", p.View(80, 24))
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
		"pins pruned":  sdk.ContextPinsPruned,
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

func TestPlugin_GivenABatchQuestion_WhenThePinsChange_ShouldCloseIt(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		p, h := v.newTestPlugin(&sdktest.MockService{})
		h.Ctx.Pins = sdk.Pins{"a", "b"}
		req := p.Activate(Input{Addrs: []string{"a", "b"}, Batch: true})().(sdk.RequestInputMsg).Request

		h.Ctx = h.Ctx.WithPins(sdk.Pins{"a"})

		if _, closed := req.Reword(); closed != "the pinned resources are different now" {
			t.Errorf("closed = %q, want the changed pins", closed)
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
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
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

func runWithoutInvalidation(t *testing.T, p *Plugin) {
	t.Helper()
	request := p.Activate(Input{Addrs: []string{"a", "b"}})().(sdk.RequestInputMsg)
	run := request.Request.Callback("y")().(tea.BatchMsg)[0]
	p.Update(run())
}

func TestPlugin_GivenAChange_WhenItsInvalidationIsPending_ShouldNeitherHintNorTakeEsc(t *testing.T) {
	forEachVerb(t, func(t *testing.T, v verbCase) {
		refused := errors.New("refused")
		for name, tc := range map[string]struct {
			failOn  string
			pending bool
		}{
			"succeeds":           {"", true},
			"fails midway":       {"b", true},
			"fails at the first": {"a", false},
		} {
			t.Run(name, func(t *testing.T) {
				p, _ := v.newTestPlugin(v.serviceFor(t, func(_ context.Context, addr string) error {
					if addr == tc.failOn {
						return refused
					}
					return nil
				}))

				runWithoutInvalidation(t, p)

				if p.Busy() || p.Invalidating() != tc.pending {
					t.Fatalf("Busy() = %t, Invalidating() = %t; want false, %t", p.Busy(), p.Invalidating(), tc.pending)
				}
				hintsEsc := func() bool {
					return slices.ContainsFunc(p.Hints(), func(h sdk.KeyHint) bool { return h.Key == "Esc" })
				}
				if hintsEsc() == tc.pending {
					t.Errorf("hints = %v while pending = %t", p.Hints(), tc.pending)
				}
				if tc.pending {
					for _, key := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyCtrlR}} {
						if _, cmd := p.Update(key); cmd != nil {
							t.Errorf("%s acted while the invalidation was pending", key)
						}
					}
				}
				p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
				if p.Invalidating() || !hintsEsc() {
					t.Errorf("Invalidating() = %t, hints = %v after the invalidation arrived", p.Invalidating(), p.Hints())
				}
				if _, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd == nil {
					t.Error("esc does nothing after the invalidation arrived")
				}
			})
		}
	})
}
