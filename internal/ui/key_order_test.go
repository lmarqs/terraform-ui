package ui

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
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// A key's command runs on its own, so what it returns can reach the App before or
// after the next key. These tests deliver it in both orders.

// results runs cmd and returns every message it produced, clock ticks aside,
// without delivering any.
func results(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case nil, sdkui.TimerTickMsg:
		return nil
	case tea.BatchMsg:
		var msgs []tea.Msg
		for _, sub := range msg {
			msgs = append(msgs, results(sub)...)
		}
		return msgs
	default:
		return []tea.Msg{msg}
	}
}

// deliver sends the messages in order, each with what follows from it.
func (d *appDriver) deliver(msgs ...tea.Msg) {
	for _, msg := range msgs {
		d.drain(d.send(msg))
	}
}

// waits are the ways a key's command can lose to the next key: it has yet to run, or
// what it returned has yet to arrive.
var waits = map[string]func(d *appDriver, cmd tea.Cmd) (arrive func()){
	"yet to run": func(d *appDriver, cmd tea.Cmd) func() { return func() { d.drain(cmd) } },
	"yet to arrive": func(d *appDriver, cmd tea.Cmd) func() {
		msgs := results(cmd)
		return func() { d.deliver(msgs...) }
	},
}

func (d *appDriver) answer(text string) tea.Cmd {
	for _, r := range text {
		d.key(r)
	}
	return d.press(tea.KeyEnter)
}

// pickerChanges start a terraform command in the workspace picker, whose cursor is
// on staging.
var pickerChanges = map[string]func(d *appDriver) tea.Cmd{
	"enter": func(d *appDriver) tea.Cmd { return d.press(tea.KeyEnter) },
	"s":     func(d *appDriver) tea.Cmd { return d.key('s') },
	"n": func(d *appDriver) tea.Cmd {
		d.follow(d.key('n'))
		return d.answer("staging")
	},
	"d": func(d *appDriver) tea.Cmd {
		d.key('d')
		return d.key('y')
	},
}

// opensPlan are the keys that would start a plan, from the picker or after leaving it.
var opensPlan = map[string]func(d *appDriver) tea.Cmd{
	"R":     func(d *appDriver) tea.Cmd { return d.key('R') },
	":plan": func(d *appDriver) tea.Cmd { return d.open("plan") },
	"q p": func(d *appDriver) tea.Cmd {
		if d.app.nav.Active() != nil { // on Home, q quits
			d.key('q')
		}
		return d.key('p')
	},
}

func planCounter(svc *sdktest.MockService) *int {
	plans := 0
	plan := svc.PlanFn
	svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		plans++
		return plan(ctx, opts)
	}
	return &plans
}

func TestKeyOrder_GivenAWorkspaceSwitch_WhenItsMessagesArriveInAnyOrder_ShouldNotPlanBeforeTheContextFollows(t *testing.T) {
	for change, start := range pickerChanges {
		if change == "d" {
			continue // deletes the workspace, so no Context follows
		}
		for name, openPlan := range opensPlan {
			for _, reverse := range []bool{false, true} {
				t.Run(change+"/"+name+map[bool]string{true: "/reverse"}[reverse], func(t *testing.T) {
					t.Parallel() // each first clock tick takes a second
					svc := listService()
					plans := planCounter(svc)
					d := newRoutedApp(t, svc, "")
					d.visit("workspace")
					d.key('j')

					switched := results(start(d))
					var queued []tea.Msg
					for _, msg := range switched {
						queued = append(queued, results(d.send(msg))...)
					}
					if reverse {
						for i, j := 0, len(queued)-1; i < j; i, j = i+1, j-1 {
							queued[i], queued[j] = queued[j], queued[i]
						}
					}
					for i, msg := range queued {
						if d.app.holder.current == nil || d.app.holder.current.Workspace != "staging" {
							d.drain(openPlan(d))
							if *plans != 0 {
								t.Fatalf("a plan ran before message %d, %T", i, msg)
							}
							if !strings.Contains(d.app.commandError, "workspace is running") {
								t.Errorf("commandError = %q, want what runs", d.app.commandError)
							}
						}
						d.deliver(msg)
					}

					if got := d.app.holder.current.Workspace.String(); got != "staging" {
						t.Fatalf("Context workspace = %q, want the one terraform selected", got)
					}
					d.drain(openPlan(d))
					if *plans != 1 {
						t.Errorf("%d plans ran after the switch, want 1", *plans)
					}
				})
			}
		}
	}
}

func TestKeyOrder_GivenAPickerChangeRunning_WhenAPlanIsAsked_ShouldRefuseUntilItEnds(t *testing.T) {
	for change, start := range pickerChanges {
		for name, openPlan := range opensPlan {
			for _, err := range []error{nil, errors.New("refused by the backend")} {
				t.Run(change+"/"+name+map[bool]string{true: "/fails"}[err != nil], func(t *testing.T) {
					svc := listService()
					plans := planCounter(svc)
					svc.WorkspaceSelectFn = func(ctx context.Context, _ string) error { return errors.Join(ctx.Err(), err) }
					svc.WorkspaceNewFn = func(ctx context.Context, _ string) error {
						return errors.Join(ctx.Err(), err)
					}
					svc.WorkspaceDeleteFn = func(ctx context.Context, _ string, _ sdk.WorkspaceDeleteOptions) error {
						return errors.Join(ctx.Err(), err)
					}
					d := newRoutedApp(t, svc, "")
					d.visit("workspace")
					d.key('j')
					running := start(d)

					d.drain(d.press(tea.KeyEsc))
					d.expect(t, "workspace")
					d.drain(openPlan(d))

					if *plans != 0 || !strings.Contains(d.app.commandError, "workspace is running") {
						t.Fatalf("%d plans ran, commandError = %q; want none and what runs", *plans, d.app.commandError)
					}
					d.drain(running)
					d.drain(openPlan(d))
					if *plans != 1 {
						t.Errorf("%d plans ran once the change ended, want 1", *plans)
					}
				})
			}
		}
	}
}

func TestKeyOrder_GivenPinsAndAChangeTheUserLeft_WhenItFails_ShouldKeepThePins(t *testing.T) {
	svc := listService()
	svc.WorkspaceSelectFn = func(context.Context, string) error { return errors.New("refused by the backend") }
	d := newRoutedApp(t, svc, "")
	d.visit("state")
	d.pin(web)
	d.visit("workspace")
	d.key('j')
	running := d.key('s')

	d.drain(d.key('q'))
	d.drain(running)

	d.expect(t, "")
	if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
		t.Errorf("pins = %v on Home, want the pin kept", pins)
	}
}

func TestKeyOrder_GivenPinsAndAPlanTheUserLeft_WhenItFails_ShouldKeepThePins(t *testing.T) {
	svc := listService()
	d := newRoutedApp(t, svc, "")
	d.visit("plan")
	d.pin(web)
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return nil, errors.New("no credentials")
	}
	running := d.press(tea.KeyCtrlR)

	d.drain(d.key('q')) // closes the log
	d.drain(d.key('q'))
	d.drain(running)

	d.expect(t, "")
	if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
		t.Errorf("pins = %v on Home, want the pin kept", pins)
	}
}

// escapable are the views whose Esc asks the App to leave them.
var escapable = []string{"risk", "phantom", "blastradius", "workspace"}

func TestKeyOrder_GivenEsc_WhenAnotherViewOpensFirst_ShouldLeaveThatViewOpen(t *testing.T) {
	next := map[string]struct {
		press func(d *appDriver) tea.Cmd
		want  string
	}{
		"R":      {func(d *appDriver) tea.Cmd { return d.key('R') }, "risk"},
		"B":      {func(d *appDriver) tea.Cmd { return d.key('B') }, "blastradius"},
		"C":      {func(d *appDriver) tea.Cmd { return d.key('C') }, "context"},
		"q":      {func(d *appDriver) tea.Cmd { return d.key('q') }, ""},
		":state": {func(d *appDriver) tea.Cmd { return d.open("state") }, "state"},
	}
	for _, view := range escapable {
		for name, key := range next {
			if key.want == view {
				continue // its own key leaves the view as it is, and Esc then closes it
			}
			t.Run(view+"/"+name, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("state")
				d.visit(view)

				esc := results(d.press(tea.KeyEsc))
				d.drain(key.press(d))
				d.expect(t, key.want)
				d.deliver(esc...)

				d.expect(t, key.want)
			})
			t.Run(view+"/"+name+"/esc first", func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("state")
				d.visit(view)

				d.drain(d.press(tea.KeyEsc))
				d.expect(t, "state")
				d.drain(key.press(d))

				d.expect(t, key.want)
			})
		}
	}
}

func TestKeyOrder_GivenEsc_WhenTheSameViewOpensAgainFirst_ShouldLeaveItOpen(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.visit("risk")

	esc := results(d.press(tea.KeyEsc))
	d.drain(d.key('B'))
	d.drain(d.key('R'))
	d.deliver(esc...)

	d.expect(t, "risk")
}

func TestKeyOrder_GivenEscTwice_ShouldCloseOnlyTheViewThatGotIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.visit("risk")

	first, second := results(d.press(tea.KeyEsc)), results(d.press(tea.KeyEsc))
	d.deliver(first...)
	d.deliver(second...)

	d.expect(t, "state")
}

func TestKeyOrder_GivenARequestFromState_WhenRiskOpensFirst_ShouldNotOpenOverIt(t *testing.T) {
	for _, key := range []rune{'t', 'n', 'd', 'm'} {
		t.Run(string(key), func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")

			request := results(d.key(key))
			if len(request) != 1 {
				t.Fatalf("setup: %c returned %d messages", key, len(request))
			}
			d.key('R')
			d.deliver(request...)

			d.expect(t, "risk")
			if d.app.input.isOpen() {
				t.Errorf("the prompt %q opened over Risk", d.app.input.prompt)
			}
		})
		t.Run(string(key)+"/request first", func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")

			d.drain(d.key(key))
			d.key('R')

			if !d.app.input.isOpen() || d.app.nav.Active().ID() == "risk" {
				t.Errorf("prompt open = %t over %s, want it to take the key", d.app.input.isOpen(), d.app.nav.Active().ID())
			}
		})
	}
}

func TestKeyOrder_GivenTaintAskedTwice_WhenTheUserCancelsTheFirst_ShouldStayInState(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")

	first, second := results(d.key('t')), results(d.key('t'))
	d.deliver(first...)
	d.expect(t, "taint")
	d.press(tea.KeyEsc) // closes the prompt
	d.drain(d.press(tea.KeyEsc))
	d.expect(t, "state")
	d.deliver(second...)

	d.expect(t, "state")
}

func TestKeyOrder_GivenAPlanUnderReview_WhenRiskOpensBeforeApply_ShouldNotOpenApplyOverIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("plan")

	apply := results(d.key('a'))
	if len(apply) != 1 {
		t.Fatalf("setup: a returned %d messages", len(apply))
	}
	d.drain(d.key('R'))
	d.deliver(apply...)

	d.expect(t, "risk")
}

func TestKeyOrder_GivenInitAccepted_WhenAnotherKeyComesFirst_ShouldRunInitAlone(t *testing.T) {
	keys := map[string]func(d *appDriver) tea.Cmd{
		"enter": func(d *appDriver) tea.Cmd { return d.press(tea.KeyEnter) },
		"esc":   func(d *appDriver) tea.Cmd { return d.press(tea.KeyEsc) },
	}
	for name, openPlan := range opensPlan {
		keys[name] = openPlan
	}
	for name, press := range keys {
		for _, initFirst := range []bool{false, true} {
			t.Run(name+map[bool]string{true: "/init first"}[initFirst], func(t *testing.T) {
				svc := listService()
				plans, inits := planCounter(svc), 0
				svc.InitFn = func(context.Context, sdk.InitOptions) error { inits++; return errors.New("no backend") }
				d := newRoutedApp(t, svc, "")
				d.visit("init")

				submitted := d.press(tea.KeyEnter)
				if initFirst {
					// The command has ended; the App has yet to hear of it.
					done := results(submitted)
					submitted = func() tea.Msg {
						var batch tea.BatchMsg
						for _, msg := range done {
							batch = append(batch, func() tea.Msg { return msg })
						}
						return batch
					}
				}
				d.drain(press(d))
				d.drain(submitted)

				if inits != 1 || *plans != 0 {
					t.Errorf("%d inits and %d plans ran, want init alone, once", inits, *plans)
				}
			})
		}
	}
}

func TestKeyOrder_GivenForceUnlockConfirmed_WhenAPlanIsAskedFirst_ShouldRefuseIt(t *testing.T) {
	for name, openPlan := range opensPlan {
		if name == "R" {
			continue // not a key of this view
		}
		t.Run(name, func(t *testing.T) {
			svc := listService()
			plans, unlocks := planCounter(svc), 0
			svc.ForceUnlockFn = func(context.Context, string) error { unlocks++; return errors.New("not locked") }
			d := newRoutedApp(t, svc, "")
			d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
			d.visit("forceunlock")

			confirmed := d.key('y')
			d.drain(openPlan(d))
			if *plans != 0 {
				t.Errorf("%d plans ran beside the unlock", *plans)
			}
			d.drain(confirmed)

			if unlocks != 1 {
				t.Errorf("%d unlocks ran, want 1", unlocks)
			}
		})
	}
}

func TestKeyOrder_GivenAnImportIDEntered_WhenTheUserLeavesFirst_ShouldNotAskToConfirm(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.drain(d.key('n'))
	d.follow(d.press(tea.KeyEnter))

	confirm := results(d.answer("i-1"))
	d.drain(d.key('q'))
	d.deliver(confirm...)

	d.expect(t, "")
	if d.app.input.isOpen() {
		t.Errorf("the prompt %q opened on Home", d.app.input.prompt)
	}
}

func TestKeyOrder_GivenAPromptOrEscQueuedInThePicker_WhenAChangeStartsFirst_ShouldLetOnlyTheChangeRun(t *testing.T) {
	queued := map[string]func(d *appDriver) tea.Cmd{
		"n":   func(d *appDriver) tea.Cmd { return d.key('n') },
		"esc": func(d *appDriver) tea.Cmd { return d.press(tea.KeyEsc) },
	}
	for key, press := range queued {
		for change, start := range pickerChanges {
			if change == "n" {
				continue // its own prompt takes the keys
			}
			for wait, hold := range waits {
				t.Run(key+"/"+change+"/"+wait, func(t *testing.T) {
					t.Parallel()
					svc := listService()
					planned := []sdk.Workspace{}
					d := newRoutedApp(t, svc, "")
					svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
						planned = append(planned, d.app.holder.current.Workspace)
						return changes(web), nil
					}
					svc.WorkspaceSelectFn = func(ctx context.Context, _ string) error { return ctx.Err() }
					svc.WorkspaceDeleteFn = func(ctx context.Context, _ string, _ sdk.WorkspaceDeleteOptions) error { return ctx.Err() }
					svc.WorkspaceNewFn = func(context.Context, string) error {
						t.Error("the dropped prompt created a workspace")
						return nil
					}
					d.visit("workspace")
					d.key('j')

					arrive := hold(d, press(d))
					running := start(d)
					arrive()

					d.expect(t, "workspace")
					if d.app.input.isOpen() {
						t.Fatalf("the prompt %q opened during the change", d.app.input.prompt)
					}
					d.drain(d.key('R'))
					if len(planned) != 0 {
						t.Fatalf("a plan ran in %v before the change ended", planned)
					}
					d.drain(running)
					if strings.Contains(d.screen(), "Error") {
						t.Errorf("screen =\n%s\nwant the change done", d.screen())
					}
					d.drain(d.open("plan"))

					want := sdk.Workspace("staging")
					if change == "d" {
						want = sdk.WorkspaceDefault
					}
					if len(planned) != 1 || planned[0] != want {
						t.Errorf("plans ran in %v, want one in %s", planned, want)
					}
				})
			}
		}
	}
}

func TestKeyOrder_GivenAPromptQueuedBeforeARefresh_WhenItCreatesAWorkspace_ShouldIgnoreTheRefresh(t *testing.T) {
	svc := listService()
	svc.WorkspaceListFn = func(ctx context.Context) ([]string, error) { return []string{"default", "staging"}, ctx.Err() }
	plans := planCounter(svc)
	d := newRoutedApp(t, svc, "")
	d.visit("workspace")

	prompt := d.key('n')
	refresh := d.press(tea.KeyCtrlR)
	d.drain(prompt)
	creating := d.answer("feature")
	d.drain(refresh)

	if view := d.screen(); !strings.Contains(view, "Creating feature") {
		t.Errorf("screen =\n%s\nwant the creation that runs", view)
	}
	d.drain(d.key('R'))
	if *plans != 0 {
		t.Errorf("%d plans ran beside the creation", *plans)
	}
	d.drain(creating)
	if got := d.app.holder.current.Workspace.String(); got != "feature" {
		t.Errorf("Context workspace = %q, want the new one", got)
	}
}

func TestKeyOrder_GivenInitRunning_WhenQClosesItsLog_ShouldStillRunAlone(t *testing.T) {
	for name, openPlan := range opensPlan {
		for _, err := range []error{nil, errors.New("no backend")} {
			t.Run(name+map[bool]string{true: "/fails"}[err != nil], func(t *testing.T) {
				svc := listService()
				plans, inits := planCounter(svc), 0
				svc.InitFn = func(ctx context.Context, _ sdk.InitOptions) error { inits++; return errors.Join(ctx.Err(), err) }
				d := newRoutedApp(t, svc, "")
				d.visit("init")
				running := d.press(tea.KeyEnter)

				d.drain(d.key('q'))
				d.drain(openPlan(d))

				if *plans != 0 || !strings.Contains(d.app.commandError, "init is running") {
					t.Errorf("%d plans ran, commandError = %q; want none and what runs", *plans, d.app.commandError)
				}
				d.drain(running)
				d.drain(d.open("plan"))
				if inits != 1 || *plans != 1 {
					t.Errorf("%d inits and %d plans ran, want one of each", inits, *plans)
				}
			})
		}
	}
}

func TestKeyOrder_GivenInitRunningBehindItsForm_WhenEnterPressed_ShouldReturnToTheLog(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{{nil, "initialized successfully"}, {errors.New("no backend"), "Init failed"}} {
		for _, reopen := range []bool{false, true} {
			t.Run(tc.want+map[bool]string{true: "/reopened"}[reopen], func(t *testing.T) {
				svc := listService()
				inits := 0
				svc.InitFn = func(ctx context.Context, _ sdk.InitOptions) error { inits++; return errors.Join(ctx.Err(), tc.err) }
				d := newRoutedApp(t, svc, "")
				d.visit("init")
				running := d.press(tea.KeyEnter)

				d.key('q')
				if reopen {
					d.drain(d.press(tea.KeyEnter))
					if !strings.Contains(d.screen(), "terraform init") || strings.Contains(d.screen(), "force-copy") {
						t.Errorf("screen =\n%s\nwant the log of the running init", d.screen())
					}
				}
				d.drain(running)

				if inits != 1 {
					t.Errorf("%d inits ran, want 1", inits)
				}
				if !strings.Contains(d.screen(), tc.want) {
					t.Errorf("screen =\n%s\nwant %q", d.screen(), tc.want)
				}
			})
		}
	}
}

// openDetails shows the details of the row under the cursor.
func (d *appDriver) openDetails(t *testing.T, address string) {
	t.Helper()
	d.drain(d.press(tea.KeyEnter))
	if view := d.screen(); !strings.Contains(view, address) || strings.Contains(view, "/2") {
		t.Fatalf("setup: screen =\n%s\nwant the details of %s", view, address)
	}
}

// detailRequests are the keys of the details that make a request, by view.
var detailRequests = map[string]string{"plan": "e", "state": "etTnmd"}

func TestKeyOrder_GivenAKeyInDetails_WhenOtherDetailsOpenBeforeItRuns_ShouldTargetTheOneItWasPressedOn(t *testing.T) {
	for view, keys := range detailRequests {
		for _, key := range keys {
			t.Run(view+"/"+string(key), func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit(view)
				d.openDetails(t, web)

				cmd := d.key(key)
				d.press(tea.KeyEsc)
				d.key('j')
				d.openDetails(t, "aws_s3_bucket.data")

				var got string
				switch msg := requested(cmd()).(type) {
				case sdk.EditRequestMsg:
					got = strings.Join(msg.Addresses, " ")
				case sdk.TaintRequestMsg:
					got = strings.Join(msg.Addresses, " ")
				case sdk.UntaintRequestMsg:
					got = strings.Join(msg.Addresses, " ")
				case sdk.ImportRequestMsg:
					got = msg.Address
				case sdk.RequestInputMsg:
					got = msg.Request.Prompt + msg.Request.Default
				}
				if !strings.Contains(got, web) {
					t.Errorf("%c targets %q, want %s", key, got, web)
				}
			})
		}
	}
}

func TestKeyOrder_GivenAKeyInDetails_WhenTheDetailsCloseFirst_ShouldDropItsRequest(t *testing.T) {
	leave := map[string]func(t *testing.T, d *appDriver){
		"list": func(_ *testing.T, d *appDriver) { d.press(tea.KeyEsc); d.key('j') },
		"other details": func(t *testing.T, d *appDriver) {
			d.press(tea.KeyEsc)
			d.key('j')
			d.openDetails(t, "aws_s3_bucket.data")
		},
		"same details": func(t *testing.T, d *appDriver) { d.press(tea.KeyEsc); d.openDetails(t, web) },
	}
	for view, keys := range detailRequests {
		for _, key := range keys {
			if key == 'e' {
				continue // shows nothing; see the next test
			}
			for next, move := range leave {
				for wait, hold := range waits {
					t.Run(view+"/"+string(key)+"/"+next+"/"+wait, func(t *testing.T) {
						d := newRoutedApp(t, listService(), "")
						d.visit(view)
						d.openDetails(t, web)

						arrive := hold(d, d.key(key))
						move(t, d)
						before := d.screen()
						arrive()

						d.expect(t, view)
						if d.app.input.isOpen() || d.screen() != before {
							t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
						}
					})
				}
			}
		}
	}
}

func TestKeyOrder_GivenEInDetails_WhenTheDetailsCloseFirst_ShouldNotOpenTheEditor(t *testing.T) {
	for view := range detailRequests {
		for _, closed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/closed=%t", view, closed), func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.app.sourceIndex = indexSources(t)
				d.visit(view)
				d.openDetails(t, web)

				edit := d.key('e')
				if closed {
					d.press(tea.KeyEsc)
				}

				if opened := d.follow(edit) != nil; opened == closed {
					t.Errorf("editor opened = %t, want %t", opened, !closed)
				}
			})
		}
	}
}

func TestKeyOrder_GivenTwoPromptsAsked_WhenTheFirstOpens_ShouldKeepIt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")

	first := d.key('d')
	d.key('j')
	second := d.key('d')
	d.drain(first)
	d.drain(second)

	if !strings.Contains(d.app.input.prompt, web) {
		t.Errorf("prompt = %q, want the one that opened first", d.app.input.prompt)
	}
}

func TestKeyOrder_GivenADetectedLock_WhenATaintSucceeds_ShouldKeepTheLockForForceUnlock(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
	d.drain(d.key('t'))
	d.drain(d.key('y'))

	d.visit("forceunlock")

	if !strings.Contains(d.app.input.prompt, "lock-1") {
		t.Errorf("prompt = %q, want the detected lock", d.app.input.prompt)
	}
}

func TestKeyOrder_GivenAWorkspaceSelected_WhenTheContextHasYetToFollow_ShouldOfferOnlyKeysThatWork(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("workspace")
	d.key('j')
	offered := hintedKeys(d.app)
	queued := results(d.follow(d.key('s')))
	if len(queued) != 1 {
		t.Fatalf("setup: the selection returned %d messages, want the Context alone", len(queued))
	}

	if !strings.Contains(d.screen(), "Current:") {
		t.Fatalf("setup: screen =\n%s\nwant the list", d.screen())
	}
	if got := hintedKeys(d.app); len(got) != 1 || got[0].Key != "q" {
		t.Errorf("hints = %v, want only q while the App has yet to follow", got)
	}
	d.deliver(queued[0])
	d.visit("workspace")
	if got := hintedKeys(d.app); len(got) != len(offered)-1 { // the current workspace has no delete
		t.Errorf("hints = %v, want them back", got)
	}
}

// memberServices returns the services of the members "." and "next".
func memberServices() (current, next *sdktest.MockService) {
	current, next = listService(), listService()
	current.WithDirFn = func(dir string) sdk.Service {
		if strings.HasSuffix(dir, "/next") {
			return next
		}
		return current
	}
	return current, next
}

// chooseNext opens the chdir picker and selects next.
func (d *appDriver) chooseNext() tea.Cmd {
	d.visit("chdir")
	d.key('j')
	return d.press(tea.KeyEnter)
}

func TestKeyOrder_GivenAChdirChosen_WhenEscComesFirst_ShouldKeepTheDirectory(t *testing.T) {
	for wait, hold := range waits {
		t.Run(wait, func(t *testing.T) {
			svc, _ := memberServices()
			d := newRoutedApp(t, svc, "")
			d.visit("state")
			before := d.app.holder.current

			arrive := hold(d, d.chooseNext())
			d.drain(d.press(tea.KeyEsc))
			arrive()

			d.expect(t, "state")
			if d.app.holder.current != before {
				t.Errorf("Context = %+v, want it unchanged after Esc", d.app.holder.current)
			}
		})
	}
}

func TestKeyOrder_GivenAPromptOfTheOldContext_WhenTheContextSwitches_ShouldDropIt(t *testing.T) {
	for _, selected := range []bool{false, true} {
		for _, open := range []bool{false, true} {
			t.Run(fmt.Sprintf("selected=%t/open=%t", selected, open), func(t *testing.T) {
				svc, _ := memberServices()
				d := newRoutedApp(t, svc, "")
				d.visit("state")
				move := d.key('m')
				if open {
					d.drain(move)
					move = nil
				}

				d.drain(d.send(sdk.ContextSwitchRequestMsg{Chdir: "next", Workspace: "default", Selected: selected}))
				d.drain(move)

				if got := d.app.holder.current.Chdir; (got == "next") == selected {
					t.Fatalf("chdir = %q; only a pick changes it", got)
				}
				if d.app.input.isOpen() {
					t.Errorf("the prompt %q of the old directory is open", d.app.input.prompt)
				}
			})
		}
	}
}

func TestKeyOrder_GivenAPinRequested_WhenTheContextSwitchesFirst_ShouldNotPin(t *testing.T) {
	svc, _ := memberServices()
	d := newRoutedApp(t, svc, "")
	d.visit("state")

	pin := d.press(tea.KeySpace)
	d.drain(d.chooseNext())
	d.drain(pin)

	if pins := d.app.holder.current.Pins; pins.HasAny() {
		t.Errorf("pins = %v, want none", pins)
	}
}

func TestKeyOrder_GivenAPinRequested_WhenTheUserGoesHomeFirst_ShouldPin(t *testing.T) {
	for wait, hold := range waits {
		for name, comeBack := range map[string]func(d *appDriver){
			"home":          func(*appDriver) {},
			"home and back": func(d *appDriver) { d.visit("state") },
		} {
			t.Run(name+"/"+wait, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("state")

				arrive := hold(d, d.press(tea.KeySpace))
				d.drain(d.key('q'))
				d.expect(t, "")
				comeBack(d)
				arrive()

				if pins := d.app.holder.current.Pins; !slices.Equal(pins, sdk.Pins{web}) {
					t.Errorf("pins = %v, want the row that Space was pressed on", pins)
				}
			})
		}
	}
}

func TestKeyOrder_GivenAPinRequested_WhenDetailsOpenFirst_ShouldPin(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")

	pin := d.press(tea.KeySpace)
	d.openDetails(t, web)
	d.drain(pin)

	if pins := d.app.holder.current.Pins; !pins.Contains(web) {
		t.Errorf("pins = %v, want the row that Space was pressed on", pins)
	}
}

func TestKeyOrder_GivenAStateRequest_WhenDetailsOpenAndCloseFirst_ShouldDropIt(t *testing.T) {
	for wait, hold := range waits {
		t.Run(wait, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")

			arrive := hold(d, d.key('m'))
			d.openDetails(t, web)
			d.press(tea.KeyEsc)
			arrive()

			if d.app.input.isOpen() {
				t.Errorf("prompt = %q, want none", d.app.input.prompt)
			}
		})
	}
}

func TestKeyOrder_GivenAStateRequest_WhenTheCommandBarOpensFirst_ShouldLeaveItTheKeys(t *testing.T) {
	for _, key := range []rune{'d', 'm', 't', 'n'} {
		for wait, hold := range waits {
			t.Run(string(key)+"/"+wait, func(t *testing.T) {
				d := newRoutedApp(t, listService(), "")
				d.visit("state")

				arrive := hold(d, d.key(key))
				d.key(':')
				d.key('p')
				arrive()
				d.key('l')

				d.expect(t, "state")
				if d.app.input.isOpen() || d.app.commandInput != "pl" {
					t.Errorf("prompt = %q, command = %q; want only the command bar", d.app.input.prompt, d.app.commandInput)
				}
			})
		}
	}
}

func TestKeyOrder_GivenAWorkspaceListLoading_WhenTheDirectoryChangesFirst_ShouldNotFillThePicker(t *testing.T) {
	t.Parallel()
	for wait, hold := range waits {
		for _, arrives := range []string{"on Home", "in the picker"} {
			t.Run(wait+"/"+arrives, func(t *testing.T) {
				svc, next := memberServices()
				svc.WorkspaceListFn = func(context.Context) ([]string, error) { return []string{"default", "staging"}, nil }
				next.WorkspaceListFn = func(context.Context) ([]string, error) { return []string{"default", "next-workspace"}, nil }
				d := newRoutedApp(t, svc, "")

				arrive := hold(d, d.open("workspace"))
				d.drain(d.press(tea.KeyEsc))
				d.drain(d.chooseNext())
				if arrives == "on Home" {
					arrive()
				}
				d.visit("workspace")
				if arrives == "in the picker" {
					arrive()
				}

				if view := d.screen(); strings.Contains(view, "staging") || !strings.Contains(view, "next-workspace") {
					t.Errorf("screen =\n%s\nwant the workspaces of next", view)
				}
			})
		}
	}
}

func TestKeyOrder_GivenAWorkspaceDeleteAsked_ShouldDrawTheQuestionUntilItIsAnswered(t *testing.T) {
	leave := map[string]func(d *appDriver){
		"stay":         func(*appDriver) {},
		"risk and esc": func(d *appDriver) { d.drain(d.key('R')); d.drain(d.press(tea.KeyEsc)) },
	}
	for name, move := range leave {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("workspace")
			d.key('j')
			d.key('d')
			move(d)
			if view := d.screen(); !strings.Contains(view, `Delete workspace "staging"?`) {
				t.Fatalf("screen =\n%s\nwant the question with its target", view)
			}

			d.drain(d.key('y'))

			if len(svc.WorkspaceDeleteCalls) != 1 || svc.WorkspaceDeleteCalls[0] != "staging" {
				t.Errorf("deleted %v, want staging", svc.WorkspaceDeleteCalls)
			}
		})
	}
}

func TestKeyOrder_GivenAWorkspaceDeleteAsked_WhenItsQuestionIsGone_ShouldNotTakeY(t *testing.T) {
	leave := map[string]func(d *appDriver){
		"home":         func(d *appDriver) { d.key('q'); d.drain(d.key('q')) },
		"context":      func(d *appDriver) { d.drain(d.key('C')) },
		"other member": func(d *appDriver) { d.drain(d.key('R')); d.drain(d.chooseNext()); d.drain(d.press(tea.KeyEsc)) },
	}
	for name, move := range leave {
		t.Run(name, func(t *testing.T) {
			svc, next := memberServices()
			d := newRoutedApp(t, svc, "")
			d.visit("workspace")
			d.key('j')
			d.key('d')

			move(d)
			d.visit("workspace")
			d.drain(d.key('y'))

			if deleted := append(svc.WorkspaceDeleteCalls, next.WorkspaceDeleteCalls...); len(deleted) != 0 {
				t.Errorf("y deleted %v on\n%s", deleted, d.screen())
			}
		})
	}
}

func TestKeyOrder_GivenAPromptOpen_WhenALateRequestIsRefused_ShouldStillDrawThePrompt(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	pin := d.press(tea.KeySpace)
	d.drain(d.key('d'))
	plan, _ := d.app.registry.ByID("plan")
	d.app.activate(plan) // a run that the user left

	d.drain(pin)

	if view := d.screen(); !strings.Contains(view, "Remove "+web) {
		t.Errorf("screen =\n%s\nwant the question that y answers", view)
	}
}

func TestKeyOrder_GivenAWorkspaceSelectedWithS_WhenThePickerIsReopened_ShouldLoadTheList(t *testing.T) {
	t.Parallel()
	for _, contextFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("context first=%t", contextFirst), func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("workspace")
			d.key('j')

			var follow []tea.Msg
			for _, msg := range results(d.key('s')) {
				follow = append(follow, results(d.send(msg))...)
			}
			if contextFirst {
				slices.Reverse(follow)
			}
			for _, msg := range follow {
				d.drain(d.send(msg))
			}

			if got := d.app.holder.current.Workspace; got != "staging" {
				t.Fatalf("workspace = %q, want staging", got)
			}
			d.visit("workspace")
			d.expect(t, "workspace")
			if view := d.screen(); !strings.Contains(view, "2 workspace(s)") {
				t.Errorf("screen =\n%s\nwant the list", view)
			}
		})
	}
}

// A refusal names resources, so it must not appear over what the user opened meanwhile.
func TestKeyOrder_GivenABatchRefused_WhenTheUserMovesOnFirst_ShouldNotReportItThere(t *testing.T) {
	const refusal = "Nothing tainted"
	moves := map[string]struct {
		on       func(d *appDriver)
		reported bool
	}{
		"nowhere":     {func(*appDriver) {}, true},
		"another row": {func(d *appDriver) { d.key('j') }, true},
		"Home":        {func(d *appDriver) { d.key('q') }, false},
		"Risk":        {func(d *appDriver) { d.key('R') }, false},
		"command bar": {func(d *appDriver) { d.key(':') }, false},
		"Context":     {func(d *appDriver) { d.switchContext(listService()) }, false},
	}
	for name, move := range moves {
		t.Run(name, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.visit("state")
			d.deliver(sdk.PinToggleRequestMsg{Addresses: []string{web, "aws_s3_bucket.data"}})
			d.send(tea.WindowSizeMsg{Width: 120, Height: 5})
			d.key('!')
			refused := d.key('t')

			move.on(d)
			d.drain(refused)

			if got := strings.Contains(d.app.commandError, refusal); got != move.reported {
				t.Errorf("commandError = %q, want the refusal in it: %t", d.app.commandError, move.reported)
			}
		})
	}
}

type linesFrame struct {
	sdk.Frame
	lines []string
}

func TestApp_GivenAFrameThatCannotBeCompared_WhenTheWindowIsResized_ShouldNotPanic(t *testing.T) {
	app := setupTestApp()
	view := &mockStackablePlugin{mockPlugin: mockPlugin{id: "lines"}, stack: sdk.NewStack()}
	view.stack.Push(linesFrame{lines: []string{"a"}})
	app.show(view)

	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

	if got := model.(App).width; got != 120 {
		t.Errorf("width = %d, want 120", got)
	}
}
