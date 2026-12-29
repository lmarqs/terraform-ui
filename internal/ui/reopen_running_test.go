package ui

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

// heldCall is a service call that waits until the test releases it.
type heldCall struct {
	started chan context.Context
	release chan struct{}
	err     error // what the call ends with
}

func (h *heldCall) run(ctx context.Context) error {
	h.started <- ctx
	select {
	case <-h.release:
	case <-ctx.Done():
	}
	return errors.Join(ctx.Err(), h.err)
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

func holdPlan(svc *sdktest.MockService, h *heldCall) {
	svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return changes(web), h.run(ctx)
	}
}

func fromState(key rune) func(d *appDriver) tea.Cmd {
	return func(d *appDriver) tea.Cmd {
		d.visit("state")
		d.drain(d.key(key))
		return d.key('y')
	}
}

type terraformRun struct {
	id, key string
	hold    func(svc *sdktest.MockService, h *heldCall)
	start   func(d *appDriver) tea.Cmd
	want    string
}

// terraformRuns are the operations of the views that run terraform themselves.
var terraformRuns = []terraformRun{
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
		svc.ForceUnlockFn = func(ctx context.Context, _ string, _ sdk.ForceUnlockOptions) error { return h.run(ctx) }
	}, func(d *appDriver) tea.Cmd {
		d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
		d.visit("forceunlock")
		return d.key('y')
	}, "Force-unlocking lock-1"},
}

func TestReopen_GivenAViewThatRunsTerraform_WhenOpenedFromHome_ShouldShowItsProgress(t *testing.T) {
	for _, tc := range append(slices.Clone(terraformRuns), []terraformRun{
		{"state", "s", func(svc *sdktest.MockService, h *heldCall) {
			svc.StateListFn = func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) { return nil, h.run(ctx) }
		}, func(d *appDriver) tea.Cmd { return d.key('s') }, "Loading terraform state..."},
		{"output", "o", func(svc *sdktest.MockService, h *heldCall) {
			svc.OutputFn = func(ctx context.Context) (map[string]sdk.OutputValue, error) { return nil, h.run(ctx) }
		}, func(d *appDriver) tea.Cmd { return d.key('o') }, "Loading terraform outputs..."},
		{"validate", "v", func(svc *sdktest.MockService, h *heldCall) {
			svc.ValidateFn = func(ctx context.Context) ([]sdk.Diagnostic, error) { return nil, h.run(ctx) }
		}, func(d *appDriver) tea.Cmd { return d.key('v') }, "Running terraform validate..."},
		{"risk", "R", holdPlan, func(d *appDriver) tea.Cmd { return d.key('R') }, "Loading risk assessment..."},
		{"phantom", "P", holdPlan, func(d *appDriver) tea.Cmd { return d.key('P') }, "Loading plan..."},
		{"blastradius", "B", holdPlan, func(d *appDriver) tea.Cmd { return d.key('B') }, "Loading risk assessment..."},
	}...) {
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
			for isBusy(view) || hasStatus(view, sdk.StatusLoading) {
				d.waitFor(t, "end of the run", func(tea.Msg) bool { return true })
			}
			if again := len(call.started); again != 0 {
				t.Errorf("terraform ran %d more times", again)
			}
		})
	}
}

func TestReopen_GivenARunThatFailedWhileTheUserWasAway_WhenOpened_ShouldShowTheErrorAndNotRunAgain(t *testing.T) {
	for _, tc := range terraformRuns {
		t.Run(tc.id+"/"+tc.key, func(t *testing.T) {
			svc := listService()
			call := &heldCall{started: make(chan context.Context, 8), release: make(chan struct{}), err: errors.New("quota exceeded")}
			tc.hold(svc, call)
			d := &liveDriver{newRoutedApp(t, svc, ""), make(chan tea.Msg, 64)}
			view, _ := d.app.registry.ByID(tc.id)
			d.launch(tc.start(d.appDriver))
			d.leaveForHome()
			close(call.release)
			for isBusy(view) {
				d.waitFor(t, "end of the run", func(tea.Msg) bool { return true })
			}

			d.launch(d.reopenKey(tc.key))

			d.expect(t, tc.id)
			if screen := d.screen(); !strings.Contains(screen, "quota exceeded") {
				t.Errorf("screen =\n%s\nwant the error", screen)
			}
			if runs := len(call.started); runs != 1 {
				t.Errorf("terraform ran %d times, want once", runs)
			}
		})
	}
}

func TestReopen_GivenAFailedRemoval_WhenOpenedAgainAndAgain_ShouldShowTheErrorUntilARefresh(t *testing.T) {
	svc := listService()
	svc.StateRmFn = func(context.Context, string) error { return errors.New("quota exceeded") }
	d := newRoutedApp(t, svc, "")
	removal := fromState('d')(d)
	d.leaveForHome()
	d.drain(removal)

	for range 2 {
		d.visit("state")
		if screen := d.screen(); !strings.Contains(screen, "quota exceeded") {
			t.Fatalf("screen =\n%s\nwant the error", screen)
		}
		d.leaveForHome()
	}
	d.visit("state")
	d.drain(d.press(tea.KeyCtrlR))
	if screen := d.screen(); !strings.Contains(screen, web) {
		t.Errorf("screen =\n%s\nwant the list", screen)
	}
}

func TestReopen_GivenAListThatFailedToLoad_WhenOpenedAgain_ShouldLoadIt(t *testing.T) {
	svc := listService()
	lists := svc.StateListFn
	svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, errors.New("no network")
	}
	d := newRoutedApp(t, svc, "")
	load := d.open("state")
	d.leaveForHome()
	d.drain(load)
	svc.StateListFn = lists

	d.visit("state")

	if screen := d.screen(); !strings.Contains(screen, web) {
		t.Errorf("screen =\n%s\nwant the list", screen)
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

func TestReopen_GivenARunOnHome_WhenAnotherViewIsAsked_ShouldOpenIt(t *testing.T) {
	for _, run := range loggedRuns {
		for other, id := range map[string]string{
			"C": "context", "s": "state", "o": "output", "v": "validate", "R": "risk", "P": "phantom", "B": "blastradius",
			":context": "context", ":state": "state", ":output": "output", ":validate": "validate", ":version": "version", ":chdir": "chdir",
		} {
			t.Run(run.id+"/"+other, func(t *testing.T) {
				d, ended := newLoggedRun(t)
				running := run.start(d)
				d.leaveForHome()

				d.reopenKey(other)

				d.expect(t, id)
				d.drain(running)
				if len(*ended) == 0 || slices.ContainsFunc(*ended, func(err error) bool { return err != nil }) {
					t.Errorf("runs ended with %v, want none cancelled", *ended)
				}
			})
		}
	}
}

// The picker selects at once, and the App does not switch while terraform runs.
func TestReopen_GivenARunOnHome_WhenTheWorkspacePickerIsAsked_ShouldRefuse(t *testing.T) {
	d, _ := newLoggedRun(t)
	d.key('p')
	d.leaveForHome()

	d.key('w')

	d.expect(t, "")
	if !strings.Contains(d.app.commandError, "plan is running") {
		t.Errorf("commandError = %q, want what runs", d.app.commandError)
	}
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

func TestReopen_GivenTwoRuns_WhenOneIsAskedFor_ShouldShowItAndCancelNeither(t *testing.T) {
	for _, id := range []string{"plan", "taint"} {
		t.Run(id, func(t *testing.T) {
			svc, taints := listService(), newHeldCall(t)
			svc.TaintFn = func(ctx context.Context, _ string) error { return taints.run(ctx) }
			d, plan := newReplan(t, svc)
			d.drain(d.send(sdk.TaintRequestMsg{Addresses: []string{web}}))
			d.launch(d.key('y'))
			taint := <-taints.started
			d.leaveForHome()

			d.open(id)

			d.expect(t, id)
			if plan.Err() != nil || taint.Err() != nil {
				t.Errorf("plan = %v, taint = %v; want both to go on", plan.Err(), taint.Err())
			}
		})
	}
}

func TestQuit_GivenAPlanRunning_WhenQIsPressedOnAnotherViewsWayOut_ShouldNameThePlan(t *testing.T) {
	d, plan := newReplan(t, listService())
	d.drain(d.open("state"))
	d.leaveForHome()

	d.key('q')

	if d.app.quitting || plan.Err() != nil || !strings.Contains(d.app.commandError, "plan is running") {
		t.Errorf("quitting = %t, plan = %v, commandError = %q; want the plan to keep tfui open", d.app.quitting, plan.Err(), d.app.commandError)
	}
}

// heldRequests ask for a change, and hold its terraform command.
var heldRequests = map[string]struct {
	request tea.Msg
	hold    func(svc *sdktest.MockService, h *heldCall)
	confirm func(d *appDriver) tea.Cmd
}{
	"taint": {sdk.TaintRequestMsg{Addresses: []string{web}}, func(svc *sdktest.MockService, h *heldCall) {
		svc.TaintFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
	}, func(d *appDriver) tea.Cmd { return d.key('y') }},
	"untaint": {sdk.UntaintRequestMsg{Addresses: []string{web}}, func(svc *sdktest.MockService, h *heldCall) {
		svc.UntaintFn = func(ctx context.Context, _ string) error { return h.run(ctx) }
	}, func(d *appDriver) tea.Cmd { return d.key('y') }},
	"import": {sdk.ImportRequestMsg{Address: web}, func(svc *sdktest.MockService, h *heldCall) {
		svc.ImportFn = func(ctx context.Context, _, _ string) error { return h.run(ctx) }
	}, func(d *appDriver) tea.Cmd {
		d.follow(d.press(tea.KeyEnter))
		d.drain(d.answer("i-1"))
		return d.key('y')
	}},
}

func TestActionRequest_GivenAPlanRunning_WhenAChangeIsAsked_ShouldRunBothAndTheChangeOnce(t *testing.T) {
	for id, tc := range heldRequests {
		t.Run(id, func(t *testing.T) {
			svc, call := listService(), newHeldCall(t)
			tc.hold(svc, call)
			d, plan := newReplan(t, svc)

			d.drain(d.send(tc.request))
			d.expect(t, id)
			d.launch(tc.confirm(d.appDriver))
			change := <-call.started
			d.drain(d.open("state"))
			d.send(tc.request)

			d.expect(t, id)
			if want := "Nothing started: this " + id + " still runs"; !strings.Contains(d.screen(), want) || d.app.input.isOpen() {
				t.Errorf("prompt open = %t, screen =\n%s\nwant %q", d.app.input.isOpen(), d.screen(), want)
			}
			if plan.Err() != nil || change.Err() != nil || len(call.started) != 0 {
				t.Errorf("plan = %v, change = %v, %d more changes; want both to go on", plan.Err(), change.Err(), len(call.started))
			}
		})
	}
}

func TestReopen_GivenAnInitThatEndedElsewhere_WhenTheWorkspaceChangedSince_ShouldShowTheForm(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("init")
	run := d.press(tea.KeyEnter)
	d.leaveForHome()
	d.drain(run)
	d.visit("workspace")
	d.drain(d.key('n'))
	d.drain(d.answer("feature"))
	d.leaveForHome()

	d.drain(d.key('i'))

	d.expect(t, "init")
	if screen := d.screen(); !strings.Contains(strings.ToLower(screen), "upgrade") {
		t.Errorf("screen =\n%s\nwant the form", screen)
	}
}

func TestPlan_GivenAReplanDuringAnApply_WhenTheApplyEnds_ShouldFinishItsPlanButNotApplyIt(t *testing.T) {
	for name, wantErr := range map[string]error{"succeeds": nil, "fails": errors.New("quota exceeded")} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			apply := &heldCall{started: make(chan context.Context, 1), release: make(chan struct{})}
			svc.ApplyFn = func(ctx context.Context, _ sdk.ApplyOptions) error { return apply.run(ctx) }
			d := &liveDriver{newRoutedApp(t, svc, ""), make(chan tea.Msg, 64)}
			d.visit("plan")
			d.drain(d.key('a'))
			d.launch(d.key('y'))
			d.drain(d.press(tea.KeyEsc))
			d.expect(t, "plan")
			planning := svc.PlanFn
			var written string
			svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
				if err := os.WriteFile(opts.PlanFile, []byte("plan"), 0o600); err != nil {
					return nil, err
				}
				written = opts.PlanFile
				if wantErr != nil {
					return nil, wantErr
				}
				return planning(ctx, opts)
			}
			replan := d.press(tea.KeyCtrlR)
			close(apply.release)
			view, _ := d.app.registry.ByID("apply")
			for isBusy(view) {
				d.waitFor(t, "end of the apply", func(tea.Msg) bool { return true })
			}

			d.drain(replan)

			screen := d.screen()
			if wantErr != nil {
				if !strings.Contains(screen, wantErr.Error()) {
					t.Errorf("screen =\n%s\nwant terraform's error", screen)
				}
				return
			}
			if !strings.Contains(screen, web) {
				t.Errorf("screen =\n%s\nwant the plan", screen)
			}
			if _, err := os.Stat(written); err != nil {
				t.Errorf("the plan file is gone: %v", err)
			}
			d.key('a')
			d.expect(t, "plan")
			if plan, _ := d.app.registry.ByID("plan"); !isBusy(plan) {
				t.Error("a offered the plan that the apply overtook")
			}
		})
	}
}

// otherAddress is in the state, and in no plan of listService.
const otherAddress = "aws_iam_role.other"

func (d *appDriver) pinnedDuring(t *testing.T, end tea.Cmd) {
	t.Helper()
	d.drain(d.send(sdk.PinToggleRequestMsg{Addresses: []string{otherAddress}}))
	d.drain(end)
	if pins := d.app.holder.current.Pins; d.app.commandError != "" || !slices.Equal(pins, sdk.Pins{otherAddress}) {
		t.Errorf("pins = %v, commandError = %q; want the pin made during the run", pins, d.app.commandError)
	}
}

func TestPins_GivenAPinMadeDuringAnApply_WhenItEnds_ShouldKeepIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")
	d.drain(d.key('a'))

	d.pinnedDuring(t, d.key('y'))
}

func TestPins_GivenAPinMadeDuringOrAfterAPlan_WhenPlanIsUsed_ShouldKeepItAndApplyOnlyAPlanWithThePin(t *testing.T) {
	for when, plan := range map[string]func(d *appDriver){
		"during": func(d *appDriver) { d.pinnedDuring(t, d.press(tea.KeyCtrlR)) },
		"after":  func(d *appDriver) { d.pinnedDuring(t, nil) },
	} {
		for _, key := range "aA" {
			t.Run(when+"/"+string(key), func(t *testing.T) {
				svc := listService()
				d := newRoutedApp(t, svc, "")
				d.visit("plan")
				plan(d)
				d.visit("risk")
				before := len(svc.PlanCalls)

				d.visit("plan") // goes back to it
				if got := len(svc.PlanCalls); got != before || !strings.Contains(d.screen(), web) {
					t.Errorf("%d plans ran on the way back, screen =\n%s\nwant the plan kept", got-before, d.screen())
				}
				d.drain(d.key(key))

				d.expect(t, "plan")
				if len(svc.ApplyCalls) != 0 {
					t.Error("applied the plan from before the pin")
				}
				if planned := svc.PlanCalls[before:]; len(planned) != 1 || !slices.Equal(planned[0].Targets, []string{otherAddress}) {
					t.Errorf("planned %+v, want one plan with the pin", planned)
				}
			})
		}
	}
}

func TestHeader_GivenALockThatWasMet_WhenAnotherRunEnds_ShouldClearIt(t *testing.T) {
	for name, tc := range map[string]struct {
		start func(d *appDriver) tea.Cmd
		fail  bool
	}{
		"a plan":                   {start: func(d *appDriver) tea.Cmd { return d.open("plan") }},
		"a change":                 {start: fromState('t')},
		"an apply":                 {start: func(d *appDriver) tea.Cmd { d.visit("plan"); d.drain(d.key('a')); return d.key('y') }},
		"an apply without success": {start: func(d *appDriver) tea.Cmd { d.visit("plan"); d.drain(d.key('a')); return d.key('y') }, fail: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			if tc.fail {
				svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { return errors.New("quota exceeded") }
			}
			d := newRoutedApp(t, svc, "")
			run := tc.start(d)
			d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1", Who: "a@b"}})
			if !strings.Contains(d.screen(), "locked") {
				t.Fatalf("setup: screen =\n%s\nwant the lock in the header", d.screen())
			}

			d.drain(run)

			if strings.Contains(d.screen(), "locked") {
				t.Errorf("screen =\n%s\nwant no lock in the header", d.screen())
			}
		})
	}
}

func TestLock_GivenARemovalThatMetIt_WhenTheOtherRunEnds_ShouldKeepTheErrorButOfferNoUnlock(t *testing.T) {
	for name, end := range map[string]func(d *appDriver) tea.Cmd{
		"a plan":   func(d *appDriver) tea.Cmd { return d.open("plan") },
		"an apply": func(d *appDriver) tea.Cmd { d.visit("plan"); d.drain(d.key('a')); return d.key('y') },
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			svc.StateRmFn = func(context.Context, string) error { return errors.New(lockError) }
			d := newRoutedApp(t, svc, "")
			run := end(d)
			d.drain(fromState('d')(d))
			if !strings.Contains(d.screen(), "u force-unlock") {
				t.Fatalf("setup: screen =\n%s\nwant the lock", d.screen())
			}
			d.leaveForHome()

			d.drain(run)

			d.leaveForHome()
			d.visit("state")
			if screen := d.screen(); strings.Contains(screen, "force-unlock") || !strings.Contains(screen, "Error acquiring the state lock") {
				t.Errorf("screen =\n%s\nwant the error of the removal without an unlock", screen)
			}
			d.visit("forceunlock")
			if strings.Contains(d.screen(), "3f1c") {
				t.Errorf("screen =\n%s\nwant no question about a lock that is gone", d.screen())
			}
		})
	}
}

func TestLock_GivenAPlanThatMetIt_WhenTheChangeEnds_ShouldPlanAgain(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	run := fromState('t')(d)
	plan := svc.PlanFn
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return nil, errors.New(lockError)
	}
	d.visit("plan")
	svc.PlanFn = plan

	d.drain(run)

	if strings.Contains(d.screen(), "force-unlock") {
		t.Errorf("screen =\n%s\nwant no unlock", d.screen())
	}
	d.leaveForHome()
	d.visit("plan")
	if !strings.Contains(d.screen(), web) {
		t.Errorf("screen =\n%s\nwant the plan", d.screen())
	}
}

func TestLock_GivenARemovalThatMetIt_WhenTheUserUnlocks_ShouldListTheStateAgain(t *testing.T) {
	svc := listService()
	svc.StateRmFn = func(context.Context, string) error { return errors.New(lockError) }
	d := newRoutedApp(t, svc, "")
	d.drain(fromState('d')(d))

	d.drain(d.key('u'))
	d.drain(d.key('y'))
	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "state")
	if screen := d.screen(); strings.Contains(screen, "Error") || !strings.Contains(screen, web) {
		t.Errorf("screen =\n%s\nwant the list", screen)
	}
}

func TestOutputs_GivenValuesFromBeforeAnApply_WhenOpenedAgain_ShouldReadThemAgain(t *testing.T) {
	for name, onScreen := range map[string]bool{"on the screen": true, "opened again": false} {
		t.Run(name, func(t *testing.T) {
			svc, fruit := listService(), "apple"
			svc.OutputFn = func(context.Context) (map[string]sdk.OutputValue, error) {
				return map[string]sdk.OutputValue{"fruit": {Type: "string", Value: fruit}}, nil
			}
			svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { fruit = "banana"; return nil }
			d := newRoutedApp(t, svc, "")
			d.visit("output")
			d.visit("plan")
			d.drain(d.key('a'))
			apply := d.key('y')
			if onScreen {
				d.visit("output")
			}

			d.drain(apply)

			if !onScreen {
				d.visit("output")
			}
			if screen := d.screen(); !strings.Contains(screen, "banana") {
				t.Errorf("screen =\n%s\nwant the output after the apply", screen)
			}
		})
	}
}

func TestLock_GivenAPlanThatMetIt_WhenPlanIsOpenedAgain_ShouldShowTheNewPlan(t *testing.T) {
	svc := listService()
	plan := svc.PlanFn
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return nil, errors.New(lockError) }
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	if !strings.Contains(d.screen(), "u force-unlock") {
		t.Fatalf("setup: screen =\n%s\nwant the lock", d.screen())
	}
	d.leaveForHome()
	svc.PlanFn = plan

	d.visit("plan")

	if screen := d.screen(); !strings.Contains(screen, web) || strings.Contains(screen, "locked") {
		t.Errorf("screen =\n%s\nwant the plan and no lock", screen)
	}
}
