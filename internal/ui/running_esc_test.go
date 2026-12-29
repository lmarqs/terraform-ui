package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

// escRun is a run on the screen of the full TUI or of its standalone verb.
type escRun struct {
	id        string
	verb      string // the standalone verb; empty in the full TUI
	hold      func(svc *sdktest.MockService, h *heldCall)
	start     func(d *appDriver) tea.Cmd
	logClosed bool
}

// begin starts the run and returns its context.
func (r escRun) begin(t *testing.T) (*liveDriver, context.Context) {
	t.Helper()
	svc, call := listService(), newHeldCall(t)
	r.hold(svc, call)
	d := &liveDriver{newRoutedApp(t, svc, r.verb), make(chan tea.Msg, 64)}
	d.launch(r.start(d.appDriver))
	run := awaitTerraform(t, call.started)
	if r.logClosed {
		if !showsLog(d.app.nav.Active()) {
			t.Fatalf("setup: no log to close:\n%s", d.screen())
		}
		d.key('q')
	}
	d.expect(t, r.id)
	if showsLog(d.app.nav.Active()) && r.logClosed {
		t.Fatalf("setup: the log is still open:\n%s", d.screen())
	}
	return d, run
}

// holdReplan holds every plan but the first.
func holdReplan(svc *sdktest.MockService, h *heldCall) {
	first := true
	svc.PlanFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
		if first {
			first = false
			return changes(web), nil
		}
		return changes(web), h.run(ctx)
	}
}

// startVerb starts a standalone session, as the verb's command does.
func startVerb(activate func(sdk.Plugin) tea.Cmd) func(d *appDriver) tea.Cmd {
	return func(d *appDriver) tea.Cmd {
		d.app.standalone.Activate = activate
		return d.send(workspaceLoaded(d.app, sdk.WorkspaceDefault))
	}
}

var startTaintVerb = startVerb(func(p sdk.Plugin) tea.Cmd {
	return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{web}, AutoConfirm: true})
})

// startUnlock confirms the unlock that Activate asks about.
func startUnlock(p sdk.Plugin) tea.Cmd {
	ask := p.(*tfuiforceunlock.Plugin).Activate(tfuiforceunlock.Input{LockID: "lock-1"})
	return ask().(sdk.RequestInputMsg).Request.Callback("y")
}

// verbStarts run the terraform command of each standalone verb. Workspace has no
// standalone view.
var verbStarts = map[string]func(d *appDriver) tea.Cmd{
	"plan": startVerb(activatePlan),
	"init": startVerb(func(p sdk.Plugin) tea.Cmd { return p.(*tfuiinit.Plugin).Activate(tfuiinit.Input{Run: true}) }),
	"apply": startVerb(func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiapply.Plugin).Activate(tfuiapply.Input{AutoApprove: true})
	}),
	"state": func(d *appDriver) tea.Cmd {
		d.drain(startVerb(func(p sdk.Plugin) tea.Cmd { return p.(*tfuistate.Plugin).Activate(tfuistate.Input{}) })(d))
		d.drain(d.key('d'))
		return d.key('y')
	},
	"taint":   startTaintVerb,
	"untaint": startTaintVerb,
	"import": startVerb(func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: web, ID: "i-1", AutoConfirm: true})
	}),
	"forceunlock": startVerb(startUnlock),
}

// escRuns returns terraformRuns in the full TUI and as standalone verbs, also with the
// log closed where q shows the view under it.
func escRuns() map[string]escRun {
	runs := map[string]escRun{
		"re-plan": {id: "plan", hold: holdReplan, start: func(d *appDriver) tea.Cmd {
			d.visit("plan")
			return d.press(tea.KeyCtrlR)
		}},
		"standalone re-plan": {id: "plan", verb: "plan", hold: holdReplan, start: func(d *appDriver) tea.Cmd {
			d.drain(verbStarts["plan"](d))
			return d.press(tea.KeyCtrlR)
		}},
		"standalone plan -json": {id: "plan", verb: "plan", hold: func(svc *sdktest.MockService, h *heldCall) {
			svc.PlanJSONFn = func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
				return changes(web), nil, h.run(ctx)
			}
		}, start: startVerb(func(p sdk.Plugin) tea.Cmd { return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{JSON: true}) })},
	}
	for _, run := range terraformRuns {
		runs[run.id+" "+run.key] = escRun{id: run.id, hold: run.hold, start: run.start}
		if start, ok := verbStarts[run.id]; ok {
			runs["standalone "+run.id] = escRun{id: run.id, verb: run.id, hold: run.hold, start: start}
		}
	}
	closed := map[string]escRun{}
	for name, run := range runs {
		// plan -json draws no log.
		if name != "standalone plan -json" && (run.id == "plan" || run.id == "init") {
			run.logClosed = true
			closed[name+", log closed"] = run
		}
	}
	for name, run := range closed {
		runs[name] = run
	}
	return runs
}

func stackDepth(p sdk.Plugin) int {
	if s, ok := p.(sdk.Stackable); ok {
		return s.Stack().Depth()
	}
	return 0
}

func offersEsc(a App) bool {
	return slices.ContainsFunc(a.pluginHints(), func(h sdk.KeyHint) bool { return h.Key == "Esc" })
}

func TestEsc_GivenAViewThatRunsTerraform_WhenPressed_ShouldKeepTheViewAndTheRun(t *testing.T) {
	for name, tc := range escRuns() {
		t.Run(name, func(t *testing.T) {
			d, run := tc.begin(t)
			view := d.app.nav.Active()
			depth := stackDepth(view)
			if offersEsc(d.app) {
				t.Errorf("hints = %v, want no Esc", d.app.pluginHints())
			}

			d.drain(d.press(tea.KeyEsc))

			d.expect(t, tc.id)
			if d.app.quitting || d.app.commandError != "" {
				t.Errorf("quitting = %t, commandError = %q; want nothing to happen", d.app.quitting, d.app.commandError)
			}
			if got := stackDepth(view); got != depth || !isBusy(view) || run.Err() != nil {
				t.Errorf("stack depth = %d, busy = %t, run = %v; want depth %d and the run to go on", got, isBusy(view), run.Err(), depth)
			}
			if offersEsc(d.app) {
				t.Errorf("hints after Esc = %v, want no Esc", d.app.pluginHints())
			}
		})
	}
}

func TestCtrlC_GivenAStandaloneViewThatRunsTerraform_WhenPressed_ShouldStopItOrQuit(t *testing.T) {
	for name, tc := range escRuns() {
		if tc.verb == "" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			d, run := tc.begin(t)
			logged := showsLog(d.app.nav.Active())

			quit := quits(d.press(tea.KeyCtrlC))

			if quit == logged || (run.Err() != nil) != logged {
				t.Errorf("log on screen = %t, quit = %t, run = %v; want the run cancelled under its log, else the quit", logged, quit, run.Err())
			}
		})
	}
}

func TestEsc_GivenAForceUnlockThatEndsAsItIsPressed_ShouldNotOpenPlan(t *testing.T) {
	for name, deliver := range map[string]func(d *appDriver, esc, events tea.Cmd){
		"before the unlock's events": func(d *appDriver, esc, events tea.Cmd) { d.drain(esc); d.drain(events) },
		"after the unlock's events":  func(d *appDriver, esc, events tea.Cmd) { d.drain(events); d.drain(esc) },
	} {
		t.Run(name, func(t *testing.T) {
			svc := listService()
			d := newRoutedApp(t, svc, "")
			d.visit("plan")
			d.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "lock-1"}})
			d.visit("forceunlock")
			unlocked := firstResult(d.key('y'))

			esc := d.press(tea.KeyEsc)
			events := d.send(unlocked)
			deliver(d, esc, events)

			d.expect(t, "forceunlock")
			if len(svc.ForceUnlockCalls) != 1 || len(svc.PlanCalls) != 1 {
				t.Errorf("%d unlocks and %d plans, want 1 and only the first plan", len(svc.ForceUnlockCalls), len(svc.PlanCalls))
			}
		})
	}
}

func TestEsc_GivenTheQuitQuestionOverARunningApply_ShouldCloseOnlyTheQuestion(t *testing.T) {
	d, _ := newRunningLog(t, "apply")
	d.press(tea.KeyCtrlC)
	d.press(tea.KeyCtrlC)
	if !strings.Contains(d.screen(), stoppingQuestion) {
		t.Fatalf("setup: no question:\n%s", d.screen())
	}

	d.drain(d.press(tea.KeyEsc))

	d.expect(t, "apply")
	if screen := d.screen(); strings.Contains(screen, stoppingQuestion) || !strings.Contains(screen, "terraform apply...") {
		t.Errorf("want the log back:\n%s", screen)
	}
	if !isBusy(d.app.nav.Active()) {
		t.Error("apply is no longer busy")
	}
}
