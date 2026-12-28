package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

// heldCall is a service call that waits until the test releases it.
type heldCall struct {
	started chan context.Context
	release chan struct{}
}

func (h *heldCall) run(ctx context.Context) error {
	h.started <- ctx
	select {
	case <-h.release:
	case <-ctx.Done():
	}
	return ctx.Err()
}

// liveDriver runs commands beside the App, as the program does, and delivers their
// messages only while the test waits.
type liveDriver struct {
	*appDriver
	msgs chan tea.Msg
}

func (d *liveDriver) launch(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		batch, ok := msg.(tea.BatchMsg)
		if !ok {
			d.msgs <- msg
			return
		}
		for _, sub := range batch {
			d.launch(sub)
		}
	}()
}

// waitFor delivers messages until reached returns true for the last one.
func (d *liveDriver) waitFor(t *testing.T, what string, reached func(tea.Msg) bool) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case msg := <-d.msgs:
			d.launch(d.send(msg))
			if reached(msg) {
				return
			}
		case <-timeout:
			t.Fatalf("no %s; screen =\n%s", what, d.screen())
		}
	}
}

func (d *appDriver) leaveForHome() {
	for d.app.nav.Active() != nil {
		d.key('q')
	}
}

// reopenKey opens a view by its Home key, or by its command when it has none.
func (d *appDriver) reopenKey(name string) tea.Cmd {
	if command, ok := strings.CutPrefix(name, ":"); ok {
		return d.open(command)
	}
	return d.key([]rune(name)[0])
}

func TestReopen_GivenAViewThatRunsTerraform_WhenOpenedFromHome_ShouldShowItsProgress(t *testing.T) {
	holdPlan := func(svc *sdktest.MockService, h *heldCall) {
		svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return changes(web), h.run(ctx)
		}
	}
	fromState := func(key rune) func(d *appDriver) tea.Cmd {
		return func(d *appDriver) tea.Cmd {
			d.visit("state")
			d.drain(d.key(key))
			return d.key('y')
		}
	}
	for _, tc := range []struct {
		id, key string
		hold    func(svc *sdktest.MockService, h *heldCall)
		start   func(d *appDriver) tea.Cmd
		want    string
	}{
		{"plan", "p", holdPlan, func(d *appDriver) tea.Cmd { return d.key('p') }, "│terraform plan..."},
		{"init", "i", func(svc *sdktest.MockService, h *heldCall) {
			svc.InitFn = func(ctx context.Context, _ sdk.InitOptions) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd { d.visit("init"); return d.press(tea.KeyEnter) }, "│terraform init..."},
		{"apply", "a", func(svc *sdktest.MockService, h *heldCall) {
			svc.ApplyFn = func(ctx context.Context, _ sdk.ApplyOptions) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd { d.visit("plan"); d.drain(d.key('a')); return d.key('y') }, "│terraform apply..."},
		{"state", "s", func(svc *sdktest.MockService, h *heldCall) {
			svc.StateRmFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
		}, fromState('d'), "Removing " + web},
		{"workspace", "w", func(svc *sdktest.MockService, h *heldCall) {
			svc.WorkspaceNewFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd {
			d.visit("workspace")
			d.follow(d.key('n'))
			return d.answer("feature")
		}, "Creating feature"},
		{"workspace", ":workspace", func(svc *sdktest.MockService, h *heldCall) {
			svc.WorkspaceDeleteFn = func(ctx context.Context, _ string, _ sdk.WorkspaceDeleteOptions) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd {
			d.visit("workspace")
			d.key('j')
			d.key('d')
			return d.key('y')
		}, "Deleting staging"},
		{"taint", ":taint", func(svc *sdktest.MockService, h *heldCall) {
			svc.TaintFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
		}, fromState('t'), "Tainting " + web},
		{"untaint", ":untaint", func(svc *sdktest.MockService, h *heldCall) {
			svc.UntaintFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
		}, fromState('T'), "Untainting " + web},
		{"import", ":import", func(svc *sdktest.MockService, h *heldCall) {
			svc.ImportFn = func(ctx context.Context, _, _ string) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd {
			d.visit("state")
			d.drain(d.key('n'))
			d.follow(d.press(tea.KeyEnter))
			d.drain(d.answer("i-1"))
			return d.key('y')
		}, "Importing " + web},
		{"forceunlock", ":forceunlock", func(svc *sdktest.MockService, h *heldCall) {
			svc.ForceUnlockFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
		}, func(d *appDriver) tea.Cmd {
			d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
			d.visit("forceunlock")
			return d.key('y')
		}, "Force-unlocking lock-1"},
		{"risk", "R", holdPlan, func(d *appDriver) tea.Cmd { return d.key('R') }, "Loading risk assessment..."},
		{"phantom", "P", holdPlan, func(d *appDriver) tea.Cmd { return d.key('P') }, "Loading plan..."},
		{"blastradius", "B", holdPlan, func(d *appDriver) tea.Cmd { return d.key('B') }, "Loading risk assessment..."},
	} {
		t.Run(tc.id+"/"+tc.key, func(t *testing.T) {
			t.Parallel() // the clock ticks once a second
			svc := listService()
			call := &heldCall{started: make(chan context.Context, 8), release: make(chan struct{})}
			tc.hold(svc, call)
			d := &liveDriver{newRoutedApp(t, svc, ""), make(chan tea.Msg, 64)}
			view, _ := d.app.registry.ByID(tc.id)

			d.launch(tc.start(d.appDriver))
			d.leaveForHome()
			d.waitFor(t, "tick on Home, which ends the clock", isTick)
			ctx := <-call.started

			reopened := d.reopenKey(tc.key)

			d.expect(t, tc.id)
			if d.app.commandError != "" || !strings.Contains(d.screen(), tc.want) {
				t.Errorf("commandError = %q, screen =\n%s\nwant %q", d.app.commandError, d.screen(), tc.want)
			}
			if reopened == nil {
				t.Fatal("reopening starts no clock")
			}
			d.launch(reopened)
			for range 2 { // the first restarts the clock, the second is the clock's own
				d.waitFor(t, "clock tick in the reopened view", isTick)
			}
			if ctx.Err() != nil {
				t.Error("reopening cancelled the run")
			}
			close(call.release)
			for isBusy(view) {
				d.waitFor(t, "end of the run", func(tea.Msg) bool { return true })
			}
			if again := len(call.started); again != 0 {
				t.Errorf("terraform ran %d more times", again)
			}
		})
	}
}

// loggedRuns are the views that stack the log of their run over a main screen.
var loggedRuns = []struct {
	id, header, main, result string
	start                    func(d *appDriver) tea.Cmd
}{
	{"plan", "│terraform plan...", "Running terraform plan", web, func(d *appDriver) tea.Cmd { return d.key('p') }},
	{"init", "│terraform init...", "force-copy", "initialized successfully", func(d *appDriver) tea.Cmd {
		d.visit("init")
		return d.press(tea.KeyEnter)
	}},
}

// newLoggedRun returns an App on Home, and reads the contexts of the runs that ended.
func newLoggedRun(t *testing.T) (d *appDriver, ended *[]error) {
	t.Helper()
	svc := listService()
	ended = new([]error)
	svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
		*ended = append(*ended, ctx.Err())
		return changes(web), ctx.Err()
	}
	svc.InitFn = func(ctx context.Context, _ sdk.InitOptions) error {
		*ended = append(*ended, ctx.Err())
		return ctx.Err()
	}
	return newRoutedApp(t, svc, ""), ended
}

func TestReopen_GivenARunningLog_WhenOpenedAgain_ShouldShowItOnceAndRunTerraformOnce(t *testing.T) {
	for _, run := range loggedRuns {
		for name, reopen := range map[string]func(d *appDriver){
			"on Home, key": func(d *appDriver) { d.leaveForHome(); d.key([]rune(run.id)[0]) },
			"on Home, command twice": func(d *appDriver) {
				d.leaveForHome()
				d.open(run.id)
				d.open(run.id)
			},
			"log on screen":   func(d *appDriver) { d.open(run.id) },
			"log closed by q": func(d *appDriver) { d.key('q'); d.open(run.id) },
		} {
			t.Run(run.id+"/"+name, func(t *testing.T) {
				d, ended := newLoggedRun(t)
				running := run.start(d)

				reopen(d)

				d.expect(t, run.id)
				if d.app.commandError != "" || !strings.Contains(d.screen(), run.header) {
					t.Fatalf("commandError = %q, screen =\n%s\nwant the log", d.app.commandError, d.screen())
				}
				d.key('q')
				d.expect(t, run.id)
				if strings.Contains(d.screen(), run.header) || !strings.Contains(d.screen(), run.main) {
					t.Errorf("screen after q =\n%s\nwant the main screen", d.screen())
				}
				d.key('q')
				d.expect(t, "")
				d.reopenKey(":" + run.id)
				d.drain(running)
				if len(*ended) != 1 || (*ended)[0] != nil {
					t.Errorf("runs ended with %v, want one that was not cancelled", *ended)
				}
				if !strings.Contains(d.screen(), run.result) {
					t.Errorf("screen =\n%s\nwant the result %q", d.screen(), run.result)
				}
			})
		}
	}
}

func TestReopen_GivenARunOnHome_WhenAnotherViewIsAsked_ShouldRefuse(t *testing.T) {
	for _, run := range loggedRuns {
		d, _ := newLoggedRun(t)
		run.start(d)
		d.leaveForHome()

		others := []string{}
		for _, key := range "CspawoviRPB" {
			if key != []rune(run.id)[0] {
				others = append(others, string(key))
			}
		}
		for _, p := range d.app.registry.All() {
			if p.ID() != run.id {
				others = append(others, ":"+p.ID())
			}
		}
		for _, other := range others {
			t.Run(run.id+"/"+other, func(t *testing.T) {
				d.app.commandError = ""

				cmd := d.reopenKey(other)

				d.expect(t, "")
				if cmd != nil || !strings.Contains(d.app.commandError, run.id+" is running") {
					t.Errorf("command = %t, commandError = %q; want the refusal", cmd != nil, d.app.commandError)
				}
			})
		}
	}
}

// holdUntilReleased ignores a cancelled context, as terraform does while it winds down.
func (h *heldCall) holdUntilReleased(ctx context.Context) error {
	h.started <- ctx
	<-h.release
	return ctx.Err()
}

func newHeldCall(t *testing.T) *heldCall {
	h := &heldCall{started: make(chan context.Context, 8), release: make(chan struct{})}
	t.Cleanup(func() { close(h.release) })
	return h
}

// newReplan returns an App on Plan's list, whose plan is done and runs again.
func newReplan(t *testing.T, svc *sdktest.MockService) (d *liveDriver, plan context.Context) {
	t.Helper()
	call := newHeldCall(t)
	d = &liveDriver{newRoutedApp(t, svc, ""), make(chan tea.Msg, 64)}
	d.visit("plan")
	d.pin(web)
	svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return changes(web), call.run(ctx)
	}
	d.launch(d.press(tea.KeyCtrlR))
	d.key('q')
	return d, <-call.started
}

func TestReopen_GivenTwoRuns_WhenOneIsAskedFor_ShouldRefuseAndCancelNeither(t *testing.T) {
	for _, id := range []string{"plan", "taint"} {
		t.Run(id, func(t *testing.T) {
			svc, taints := listService(), newHeldCall(t)
			svc.TaintFn = func(ctx context.Context, _ string) error { return taints.run(ctx) }
			d, plan := newReplan(t, svc)
			// The guard keeps a taint from starting beside a plan, so step past it.
			p, _ := d.app.registry.ByID("taint")
			d.app.nav.Step(p)
			d.launch(p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{web}, AutoConfirm: true}))
			taint := <-taints.started

			d.open(id)

			d.expect(t, "taint")
			other := map[string]string{"plan": "taint", "taint": "plan"}[id]
			if !strings.Contains(d.app.commandError, other+" is running") {
				t.Errorf("commandError = %q, want the refusal to name %s", d.app.commandError, other)
			}
			if plan.Err() != nil || taint.Err() != nil {
				t.Errorf("plan = %v, taint = %v; want both to go on", plan.Err(), taint.Err())
			}
		})
	}
}

func TestReopen_GivenAForceUnlockThatWindsDown_WhenAskedForOverARunningPlan_ShouldKeepThePlan(t *testing.T) {
	svc, unlocks, plans := listService(), newHeldCall(t), newHeldCall(t)
	svc.ForceUnlockFn = func(ctx context.Context, _ string) error { return unlocks.holdUntilReleased(ctx) }
	d := &liveDriver{newRoutedApp(t, svc, ""), make(chan tea.Msg, 64)}
	d.visit("plan")
	svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return changes(web), plans.run(ctx)
	}
	d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
	d.visit("forceunlock")
	d.launch(d.key('y'))
	<-unlocks.started
	d.follow(d.press(tea.KeyEsc))
	d.expect(t, "plan")
	d.launch(d.press(tea.KeyCtrlR))
	plan := <-plans.started

	d.open("forceunlock")

	d.expect(t, "plan")
	if plan.Err() != nil || !strings.Contains(d.app.commandError, "plan is running") {
		t.Errorf("plan = %v, commandError = %q; want the refusal and the plan to go on", plan.Err(), d.app.commandError)
	}
}

func TestActionRequest_GivenAPlanRunning_WhenAskedFromThePalette_ShouldRefuseItAndKeepThePlan(t *testing.T) {
	for _, key := range []rune{'t', 'T'} {
		t.Run(string(key), func(t *testing.T) {
			svc := listService()
			d, plan := newReplan(t, svc)
			d.key('!')

			d.drain(d.key(key))

			d.expect(t, "plan")
			if !strings.Contains(d.app.commandError, "plan is running") {
				t.Errorf("commandError = %q, want the refusal", d.app.commandError)
			}
			d.key('y')
			d.leaveForHome()
			d.open("plan")
			d.expect(t, "plan")
			if plan.Err() != nil || len(svc.TaintCalls)+len(svc.UntaintCalls) != 0 {
				t.Errorf("plan = %v, taints = %v, untaints = %v; want only the plan", plan.Err(), svc.TaintCalls, svc.UntaintCalls)
			}
		})
	}
}

func TestActionRequest_GivenATerraformRunning_WhenAnImportIsAsked_ShouldRefuse(t *testing.T) {
	d, _ := newReplan(t, listService())

	d.send(sdk.ImportRequestMsg{Address: web})

	d.expect(t, "plan")
	if !strings.Contains(d.app.commandError, "plan is running") {
		t.Errorf("commandError = %q, want the refusal", d.app.commandError)
	}
}
