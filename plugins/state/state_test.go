package state

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, nil
	}}
	p := New(svc)

	if p.ID() != "state" {
		t.Errorf("ID() = %q, want %q", p.ID(), "state")
	}
	if p.Name() != "State Browser" {
		t.Errorf("Name() = %q, want %q", p.Name(), "State Browser")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	h := sdktest.NewDeps(svc)
	if cmd := p.Init(h.Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before data loads")
	}
}

func TestCount_WhenResourcesFiltered_ShouldReturnFilteredAndTotal(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	var c sdk.Countable = p
	filtered, total := c.Count()
	if filtered != 0 || total != 0 {
		t.Errorf("Count() = (%d, %d), want (0, 0) when empty", filtered, total)
	}

	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("a")
	filtered, total = c.Count()
	if filtered != 1 || total != 3 {
		t.Errorf("Count() = (%d, %d), want (1, 3)", filtered, total)
	}
}

func TestUpdate_WhenQInDetailView_ShouldNotExitDetail(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", "some detail")

	// q is the app's key: the plugin leaves the details on top
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if top := p.stack.Peek().ID(); top != "inspect" {
		t.Errorf("after q in detail: top frame = %q, want inspect (q handled by app)", top)
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfAndNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestView_WhenUnknownStatus_ShouldReturnEmpty(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestHandleContextChanged_WhenPinsExist_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "a"}, {Address: "b"}}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}}
	h.Ctx.Pins = []string{"a"}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("ctrl+p"))
	if !p.list.PinnedOnly() {
		t.Fatal("precondition: ctrl+p should show pinned rows only")
	}

	if p.PinnedCount() != 1 {
		t.Fatalf("precondition: PinnedCount() = %d, want 1", p.PinnedCount())
	}
	p.detail.Open("a", "id = 1")

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc}})

	if got := p.detail.Address(); got != "" {
		t.Errorf("detail still holds %q after a context change", got)
	}

	// HandleContextChanged resets the plugin state; pinnedOnly should be cleared
	if p.list.PinnedOnly() {
		t.Error("expected pinnedOnly=false after context change")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle after HandleContextChanged", p.status)
	}
}

func TestActivate_WhenSameContextDone_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() same context done: want nil")
	}
}

func TestTogglePin_ShouldRequestPinToggle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}}
	p.list.SetItems(p.resources, 0)

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("space returned nil cmd, want non-nil")
	}
	cmd()
	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.web" {
		t.Errorf("PinRequests = %v, want [aws_instance.web]", h.PinRequests)
	}

	p.Update(keyMsg("down"))
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("second space returned nil cmd")
	}
	cmd()
	if len(h.PinRequests) != 2 || h.PinRequests[1] != "aws_s3_bucket.data" {
		t.Errorf("PinRequests = %v, want [aws_instance.web, aws_s3_bucket.data]", h.PinRequests)
	}
}

func TestInspectSelected_WhenLoading_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.resources = []sdk.Resource{{Address: "a"}}
	p.list.SetItems(p.resources, 0)

	cmd := p.InspectSelected()
	if cmd != nil {
		t.Error("InspectSelected during loading should return nil")
	}
}

func TestActivate_WhenLoadingAndTimerRunning_ShouldReturnTick(t *testing.T) {
	t.Parallel()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() when loading with running timer should return tick cmd")
	}
}

func TestOutput_WhenStateListFailed_ShouldWriteNothing(t *testing.T) {
	for name, input := range map[string]Input{"json": {JSON: true}, "text": {}} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.Activate(input)
			p.Update(StateListMsg{Err: errors.New("terraform failed"), read: p.reads})

			data, err := p.Stdout()
			if err != nil {
				t.Fatalf("Stdout() error = %v", err)
			}
			if len(data) != 0 {
				t.Errorf("Stdout() = %q, want empty", data)
			}
		})
	}
}

func TestView_GivenAPinnedOnlyViewWithoutRows_WhenInspectFails_ShouldSayWhy(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_instance.web"}})
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
	p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	p.InspectSelected()
	before := h.Ctx
	h.Ctx = before.WithPins(sdk.Pins{"aws_instance.gone"})
	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: before, Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Err: errors.New("not found"), read: p.reads})

	view := p.View(80, 10)
	for _, text := range []string{"Cannot inspect: not found", "No resources found."} {
		if !strings.Contains(view, text) {
			t.Errorf("view lacks %q:\n%s", text, view)
		}
	}
}

func TestOutput_GivenAnEmptyList_WhenARemovalFails_ShouldWriteAnEmptyArray(t *testing.T) {
	svc := &sdktest.MockService{StateRmFn: func(context.Context, string) error { return errors.New("locked") }}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	h.Ctx.Pins = sdk.Pins{"aws_instance.web[0]"}
	p.Activate(Input{JSON: true})
	p.Update(StateListMsg{read: p.reads})
	p.Update(firstResult(pressBatch(p, 'd').(sdk.RequestInputMsg).Request.Callback("y")))

	if data, err := p.Stdout(); err != nil || strings.TrimSpace(string(data)) != "[]" {
		t.Errorf("Stdout() = %q, %v, want []", data, err)
	}
	if p.ExitCode() != 1 {
		t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
	}
}

func TestOutput_WhenARemovalFailed_ShouldWriteTheLoadedList(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		want  string
	}{
		"json": {Input{JSON: true}, `"address": "aws_instance.web"`},
		"text": {Input{}, "aws_instance.web\n"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{StateRmFn: func(context.Context, string) error { return errors.New("locked") }}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.Activate(tc.input)
			p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web"}}, read: p.reads})
			_, ask := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
			p.Update(firstResult(ask().(sdk.RequestInputMsg).Request.Callback("y")))

			if data, err := p.Stdout(); err != nil || !strings.Contains(string(data), tc.want) {
				t.Errorf("Stdout() = %q, %v, want %q", data, err, tc.want)
			}
			if p.ExitCode() != 1 {
				t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
			}

			p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
			p.Update(StateListMsg{Err: errors.New("terraform failed"), read: p.reads})
			if data, err := p.Stdout(); err != nil || len(data) != 0 {
				t.Errorf("Stdout() after a failed listing = %q, %v, want nothing", data, err)
			}
		})
	}
}

func TestPlugin_WhenHandleLockCleared_ShouldClearLockAndReset(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "abc"}

	cmd := p.HandleLockCleared(sdk.LockClearedEvent{})
	if cmd != nil {
		t.Error("HandleLockCleared() should return nil")
	}
	if p.lockInfo != nil {
		t.Error("lockInfo should be nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
}

func TestUpdate_WhenTimerTickMsg_ShouldReturnTickCmd(t *testing.T) {
	t.Parallel()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd == nil {
		t.Error("Update(TimerTickMsg) with running timer should return tick cmd")
	}
}

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty = (%d, %d), want (0, 0)", pos, total)
	}
}

// A pin toggle (same chdir + workspace) must NOT wipe the loaded resource list
// or clear the pins — it should only reflect the new pin set in the tree.
func TestHandleContextChanged_WhenOnlyPinsChanged_ShouldPreserveListAndSyncTree(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_instance.b"}}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "aws_instance.a"}, {Address: "aws_instance.b"}}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("ctrl+t"))

	// Same chdir + workspace as Prev; a pin was just toggled on, so the live
	// snapshot (Next) now carries the new pin set.
	h.Ctx.WorkingDir = "/proj"
	h.Ctx.Workspace = "default"
	h.Ctx.Pins = []string{"aws_instance.a"}
	prev := &sdk.Context{Service: svc, WorkingDir: "/proj", Workspace: "default"}

	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: prev, Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone (list preserved) on pin-only change", p.status)
	}
	if len(p.resources) != 2 {
		t.Errorf("resources = %d, want 2 preserved on pin-only change", len(p.resources))
	}
	view := sdktest.StripANSI(p.View(120, 24))
	if !strings.Contains(view, "[*] aws_instance.a") {
		t.Errorf("pinned row not marked after a pin-only change; view:\n%s", view)
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
}

func TestActivate_WhenASubcommandFailsMidway_ShouldReportHowManyItChanged(t *testing.T) {
	for subcommand, changed := range map[string]string{"rm": "removed", "taint": "tainted", "untaint": "untainted"} {
		t.Run(subcommand, func(t *testing.T) {
			refuse := func(_ context.Context, address string) error {
				if address == "b" {
					return errors.New("refused")
				}
				return nil
			}
			svc := &sdktest.MockService{StateRmFn: refuse, TaintFn: refuse, UntaintFn: refuse}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			p.Update(p.Activate(Input{Subcommand: subcommand, Targets: []string{"a", "b", "c"}})())

			if got, want := string(p.Stderr()), "1 of 3 "+changed+"\nrefused\n"; got != want {
				t.Errorf("Stderr() = %q, want %q", got, want)
			}
			if p.ExitCode() != 1 {
				t.Errorf("ExitCode() = %d, want 1", p.ExitCode())
			}
		})
	}
}

func TestBatchDelete_WhenItFailsMidway_ShouldKeepTheResultThroughThePlanInvalidation(t *testing.T) {
	p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a"}, {Address: "b"}})

	_, cmd := p.Update(StateListMsg{Err: errors.New("refused"), partial: "1 of 2 removed\n"})
	event, ok := cmd().(sdk.PlanInvalidatedEvent)
	if !ok {
		t.Fatal("a delete that failed midway should invalidate the plan")
	}
	p.HandlePlanInvalidated(event)

	if view := p.View(80, 20); !strings.HasPrefix(view, "1 of 2 removed\n") || !strings.Contains(view, "Error: refused") {
		t.Errorf("view after the invalidation = %q, want the count and the error", view)
	}

	p.Update(StateListMsg{Err: errors.New("cannot read the state")})

	if view := p.View(80, 20); strings.Contains(view, "removed") {
		t.Errorf("a later error still shows the old count: %q", view)
	}
}

// Terraform changed the state whether or not anything superseded the delete here.
func TestDelete_WhenItEnds_ShouldInvalidateThePlanAndKeepItsOwnReload(t *testing.T) {
	refuseSecond := func(_ context.Context, address string) error {
		if address == "b" {
			return errors.New("refused")
		}
		return nil
	}
	switched := func(p *Plugin) {
		p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
	}
	for _, tc := range []struct {
		name      string
		rm        func(context.Context, string) error
		supersede func(*Plugin)
		status    sdk.Status
	}{
		{"done", nil, func(*Plugin) {}, sdk.StatusLoading},
		{"done, superseded", nil, switched, sdk.StatusLoading},
		{"failed midway", refuseSecond, func(*Plugin) {}, sdk.StatusError},
		{"failed midway, superseded", refuseSecond, switched, sdk.StatusLoading},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTrackingPlugin(&sdktest.MockService{StateRmFn: tc.rm}, []sdk.Resource{{Address: "a"}, {Address: "b"}})
			end := answer(p.batchDelete([]string{"a", "b"}, nil), "y")
			tc.supersede(p)

			_, cmd := p.Update(firstResult(end))

			if !emits[sdk.PlanInvalidatedEvent](cmd) {
				t.Fatal("no PlanInvalidatedEvent: Plan would keep the plan made before the delete")
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != tc.status {
				t.Errorf("status after the delete's own invalidation = %v, want %v", p.Status(), tc.status)
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != sdk.StatusIdle {
				t.Errorf("status after another invalidation = %v, want the list dropped", p.Status())
			}
		})
	}
}

func TestMove_WhenItEnds_ShouldInvalidateThePlanAndKeepItsOwnReload(t *testing.T) {
	for name, supersede := range map[string]func(*Plugin){
		"done": func(*Plugin) {},
		"done, superseded": func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a"}})
			end := answer(answer(p.requestMove("a", false), "b"), "y")
			supersede(p)

			_, cmd := p.Update(firstResult(end))

			if !emits[sdk.PlanInvalidatedEvent](cmd) {
				t.Fatal("no PlanInvalidatedEvent: Plan would keep the plan made before the move")
			}
			if p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}); p.Status() != sdk.StatusLoading {
				t.Errorf("status after the move's own invalidation = %v, want its reload kept", p.Status())
			}
		})
	}
}

func emits[M tea.Msg](cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return slices.ContainsFunc(batch, emits[M])
	}
	_, ok := msg.(M)
	return ok
}

func TestHandlePlanInvalidated_GivenTheListArrivedFirst_ShouldAnnounceItAgain(t *testing.T) {
	p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a"}})
	p.Update(StateDeletedMsg{Address: "a"})
	p.Update(StateListMsg{})

	if !emits[sdk.StateRefreshedEvent](p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})) || p.Status() != sdk.StatusDone {
		t.Errorf("status = %v without a StateRefreshedEvent; the App would keep marking the new list stale", p.Status())
	}
}

func TestPlugin_GivenAChange_WhenItsInvalidationIsPending_ShouldSaySoWithoutBeingBusy(t *testing.T) {
	for name, result := range map[string]tea.Msg{
		"delete":              StateDeletedMsg{Address: "aws_instance.web"},
		"move":                StateMovedMsg{Source: "aws_instance.web"},
		"batch failed midway": StateListMsg{Err: errors.New("refused"), partial: "1 of 2 removed\n"},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.Init(sdktest.NewDeps(p.Svc).Deps)

			p.Update(result)

			if !p.Invalidating() || p.Busy() {
				t.Fatalf("Invalidating() = %t, Busy() = %t; want only the invalidation pending", p.Invalidating(), p.Busy())
			}
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			if p.Invalidating() {
				t.Error("Invalidating() = true after the invalidation arrived")
			}
		})
	}
}

func TestActivate_ShouldLoadTheState(t *testing.T) {
	for name, tc := range map[string]struct {
		err       error
		status    sdk.Status
		view      string
		refreshed bool
	}{
		"listed": {nil, sdk.StatusDone, "aws_instance.web", true},
		"failed": {errors.New("load failed"), sdk.StatusError, "Error: load failed", false},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
				return []sdk.Resource{{Address: "aws_instance.web"}}, tc.err
			}}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			load := p.Activate(Input{})
			if p.Status() != sdk.StatusLoading {
				t.Errorf("status = %v, want loading", p.Status())
			}
			_, cmd := p.Update(firstResult(load))

			if p.Status() != tc.status || p.Ready() != tc.refreshed {
				t.Errorf("status = %v, Ready() = %t; want %v and %t", p.Status(), p.Ready(), tc.status, tc.refreshed)
			}
			if view := p.View(80, 20); !strings.Contains(view, tc.view) {
				t.Errorf("view = %q, want %q", view, tc.view)
			}
			if emits[sdk.StateRefreshedEvent](cmd) != tc.refreshed {
				t.Errorf("StateRefreshedEvent sent = %t, want %t", !tc.refreshed, tc.refreshed)
			}
		})
	}
}

func TestInspect_ShouldOpenTheDetailsOfTheRow(t *testing.T) {
	const address = "module.a.aws_instance.web"
	for name, keys := range map[string][]string{
		"enter":            {"enter"},
		"i":                {"i"},
		"in the filter":    {"/", "web", "enter"},
		"leaf of the tree": {"ctrl+t", "]", "down", "enter"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: address}})
			p.Svc = &sdktest.MockService{ShowFn: func(_ context.Context, key sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
				return sdk.ResourceDetail{Text: "details of " + key.Address}, nil
			}}

			var load tea.Cmd
			for _, key := range keys {
				_, load = p.Update(keyMsg(key))
			}
			if load == nil {
				t.Fatal("the key loads nothing")
			}
			if view := p.View(80, 20); p.Filtering() || !strings.Contains(view, "Loading "+address+"...") {
				t.Errorf("Filtering() = %t, view = %q; want the loading text alone", p.Filtering(), view)
			}
			p.Update(firstResult(load))

			if view := p.View(80, 20); p.stack.Peek().ID() != "inspect" || !strings.Contains(view, "details of "+address) || !p.Ready() {
				t.Errorf("Ready() = %t, view = %q; want the details", p.Ready(), view)
			}
		})
	}
}

func TestInspect_WhenItFails_ShouldSayWhyInTheList(t *testing.T) {
	for _, tc := range []struct{ name, filter, err, want string }{
		{"one line", "", "not found", "Cannot inspect: not found"},
		{
			"diagnostic under a filter", "web", "running terraform show: exit status 1\n\nError: No state\n\nRead the docs.",
			"Cannot inspect: Error: No state",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
			p.Svc = &sdktest.MockService{ShowFn: func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
				return sdk.ResourceDetail{}, errors.New(tc.err)
			}}
			p.list.SetFilter(tc.filter)

			_, cmd := p.Update(firstResult(p.InspectSelected()))

			if cmd != nil {
				t.Errorf("cmd = %T, want the error in State only", cmd())
			}
			if p.status != sdk.StatusDone {
				t.Errorf("status = %v, want sdk.StatusDone", p.status)
			}
			if view := p.View(80, 10); !strings.Contains(view, tc.want) {
				t.Errorf("view lacks %q:\n%s", tc.want, view)
			}
		})
	}
}

func TestCtrlR_ShouldLoadUnlessAListIsLoading(t *testing.T) {
	for status, loads := range map[sdk.Status]bool{sdk.StatusDone: true, sdk.StatusError: true, sdk.StatusLoading: false} {
		p := newTestPlugin(nil)
		p.status = status

		if _, cmd := p.Update(keyMsg("ctrl+r")); (cmd != nil) != loads {
			t.Errorf("status %v: loads = %t, want %t", status, cmd != nil, loads)
		}
	}
}

func TestRefresh_ShouldDropTheListAndItsFilter(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "x.a"}, {Address: "x.b"}})
	p.list.SetFilter("x")

	if cmd := p.Refresh(); cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("cmd = %t, status = %v; want a load", cmd != nil, p.Status())
	}
	if filtered, total := p.Count(); filtered != 0 || total != 0 || p.Filter() != "" {
		t.Errorf("Count() = (%d, %d), Filter() = %q; want nothing left", filtered, total, p.Filter())
	}
}

func TestFilter_ShouldTakeTheActionKeysAsTextAndIgnoreCase(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_rds_instance.db"}})

	for _, key := range []string{"/", "R", "d", "S"} {
		if _, cmd := p.Update(keyMsg(key)); cmd != nil {
			t.Errorf("%s started %T", key, cmd())
		}
	}

	if shown := p.list.Shown(); p.Filter() != "RdS" || len(shown) != 1 || shown[0].Address != "aws_rds_instance.db" {
		t.Errorf("Filter() = %q shows %v, want the rds instance", p.Filter(), shown)
	}
}

func TestRequestDelete_ShouldRemoveOnlyAfterAYes(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_instance.web"}})
	request := p.requestDelete("aws_instance.web")

	if request().(sdk.RequestInputMsg).Request.Mode != sdk.InputRequestBool || answer(request, "n") != nil || p.Busy() {
		t.Error("want a yes or no question, and nothing removed on n")
	}
	remove := answer(request, "y")
	if !p.Busy() {
		t.Error("Busy() = false during the removal")
	}

	if deleted, ok := firstResult(remove).(StateDeletedMsg); !ok || deleted.Address != "aws_instance.web" {
		t.Errorf("result = %+v, want aws_instance.web deleted", deleted)
	}
	if !slices.Equal(svc.StateRmCalls, []string{"aws_instance.web"}) {
		t.Errorf("StateRmCalls = %q, want one removal", svc.StateRmCalls)
	}
}

func TestStdout_ShouldWriteTheList(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance", Tainted: true}, {Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"}}
	for name, tc := range map[string]struct {
		input     Input
		resources []sdk.Resource
		want      string
	}{
		"text":          {Input{}, resources, "aws_instance.web\naws_s3_bucket.data\n"},
		"text, nothing": {Input{}, nil, ""},
		"json":          {Input{JSON: true}, resources, `[{"address":"aws_instance.web","type":"aws_instance","tainted":true},{"address":"aws_s3_bucket.data","type":"aws_s3_bucket"}]`},
		"json, nothing": {Input{JSON: true}, nil, "[]"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin(tc.resources)
			p.input = tc.input

			data, err := p.Stdout()
			if err != nil {
				t.Fatalf("Stdout() error = %v", err)
			}
			if tc.input.JSON {
				var compact bytes.Buffer
				if err := json.Compact(&compact, data); err != nil {
					t.Fatalf("Stdout() = %q: %v", data, err)
				}
				data = bytes.TrimSpace(compact.Bytes())
			}
			if string(data) != tc.want {
				t.Errorf("Stdout() = %q, want %q", data, tc.want)
			}
		})
	}
}

func TestUpdate_WhenAListFailsOnALock_ShouldAnnounceItAndLeadToForceUnlock(t *testing.T) {
	const id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
	p := newTestPlugin(nil)

	_, cmd := p.Update(StateListMsg{Err: errors.New("Error acquiring the state lock\n  ID:        " + id + "\n  Who:       user@machine\n  Operation: OperationTypePlan")})

	if event, ok := firstResult(cmd).(sdk.LockDetectedEvent); !ok || event.Lock.ID != id {
		t.Errorf("event = %+v, want the lock %s", event, id)
	}
	_, unlock := p.Update(keyMsg("u"))
	if unlock == nil {
		t.Fatal("u does nothing on a lock")
	}
	if msg, ok := unlock().(sdk.NavigateMsg); !ok || msg.PluginID != "forceunlock" {
		t.Errorf("u sends %+v, want to open forceunlock", msg)
	}
}

func TestActivate_WhenASubcommandSucceeds_ShouldRunItForEveryTarget(t *testing.T) {
	for subcommand, calls := range map[string]func(*sdktest.MockService) []string{
		"rm":      func(svc *sdktest.MockService) []string { return svc.StateRmCalls },
		"taint":   func(svc *sdktest.MockService) []string { return svc.TaintCalls },
		"untaint": func(svc *sdktest.MockService) []string { return svc.UntaintCalls },
		"mv": func(svc *sdktest.MockService) []string {
			return slices.Collect(func(yield func(string) bool) {
				for _, call := range svc.StateMoveCalls {
					if !yield(call[0]) || !yield(call[1]) {
						return
					}
				}
			})
		},
	} {
		t.Run(subcommand, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			deliver(p, p.Activate(Input{Subcommand: subcommand, Targets: []string{"a.one", "a.two"}}))

			if got := calls(svc); !slices.Equal(got, []string{"a.one", "a.two"}) {
				t.Errorf("calls = %q, want both targets", got)
			}
			if p.Status() != sdk.StatusDone || p.Busy() || p.ExitCode() != 0 || p.Stderr() != nil {
				t.Errorf("status = %v, Busy() = %t, ExitCode() = %d, Stderr() = %q; want success", p.Status(), p.Busy(), p.ExitCode(), p.Stderr())
			}
		})
	}
}

func TestActivate_GivenASubcommandThatCannotRun_ShouldSayWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		input Input
		want  string
	}{
		"unknown":      {Input{Subcommand: "bogus", Targets: []string{"a"}}, "unknown state subcommand: bogus\n"},
		"rm nothing":   {Input{Subcommand: "rm"}, "state rm requires at least one address\n"},
		"mv one place": {Input{Subcommand: "mv", Targets: []string{"a"}}, "state mv requires source and destination addresses\n"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)

			deliver(p, p.Activate(tc.input))

			if got := string(p.Stderr()); got != tc.want || p.ExitCode() != 1 {
				t.Errorf("Stderr() = %q, ExitCode() = %d; want %q and 1", got, p.ExitCode(), tc.want)
			}
			if len(svc.StateRmCalls) != 0 || len(svc.StateMoveCalls) != 0 {
				t.Errorf("terraform ran: rm %q, mv %q", svc.StateRmCalls, svc.StateMoveCalls)
			}
		})
	}
}

func TestRenderResources_WhenHeightVerySmall_ShouldClampMinVisible(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}
	p.list.SetItems(p.resources, 0)

	// Height = 1, no filter means maxVisible = 1-0 = 1, clamped to 3
	view := p.View(80, 1)
	if view == "" {
		t.Error("expected non-empty view with very small height")
	}
}

func TestSetFilter_WhenFuzzyMatching_ShouldRankBestMatchFirst(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster.this[0]", Type: "aws_rds_cluster", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"1\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_rds_cluster_instance.this[\"2\"]", Type: "aws_rds_cluster_instance", Name: "this", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.postgresql_aurora.aws_db_proxy.read_only", Type: "aws_db_proxy", Name: "read_only", Module: "module.postgresql_aurora"},
		{Address: "module.medprev_online_prd.module.redis.aws_elasticache_replication_group.this", Type: "aws_elasticache_replication_group", Name: "this", Module: "module.redis"},
		{Address: "module.medprev_online_prd.aws_security_group.web", Type: "aws_security_group", Name: "web", Module: ""},
		{Address: "module.medprev_online_prd.module.memorydb.aws_memorydb_cluster.this", Type: "aws_memorydb_cluster", Name: "this", Module: "module.memorydb"},
		{Address: "module.medprev_online_prd.aws_opensearch_domain.legacy", Type: "aws_opensearch_domain", Name: "legacy", Module: ""},
	}
	p.list.SetItems(p.resources, 0)

	// fzf ranks best matches first; validate ranking not exact counts
	t.Run("best match ranked first", func(t *testing.T) {
		cases := []struct {
			filter   string
			topMatch string
		}{
			{"aurora", "aurora"},
			{"redis", "redis"},
			{"memorydb", "memorydb"},
			{"opensearch", "opensearch"},
			{"read_only", "read_only"},
			{"readonly", "read_only"},
			{"proxy", "proxy"},
			{"memdb", "memorydb"},
			{"dbproxy", "db_proxy"},
			{"securityweb", "security_group.web"},
			{"aurorathis", "aurora"},
			{"auroracluster", "aurora"},
			{"aurorainstance", "cluster_instance"},
			{"proxyreadonly", "proxy.read_only"},
			{"rdscluster", "rds_cluster"},
			{"clusterinstance", "cluster_instance"},
			{"elasticache", "elasticache"},
		}
		for _, c := range cases {
			p.list.SetFilter(c.filter)
			if len(p.list.Shown()) == 0 {
				t.Errorf("SetFilter(%q): no results, expected match containing %q", c.filter, c.topMatch)
				continue
			}
			if !strings.Contains(p.list.Shown()[0].Address, c.topMatch) {
				t.Errorf("SetFilter(%q): top result %q doesn't contain %q", c.filter, p.list.Shown()[0].Address, c.topMatch)
			}
		}
	})

	t.Run("space treated as part of single pattern", func(t *testing.T) {
		p.list.SetFilter("aurora")
		auroraCount := len(p.list.Shown())
		p.list.SetFilter("aurora instance")
		// Single-pattern matching: "aurora instance" is one fuzzy pattern.
		// It matches fewer items than "aurora" alone because the pattern is longer/stricter.
		if len(p.list.Shown()) >= auroraCount {
			t.Errorf("'aurora instance' (%d) should be fewer than 'aurora' (%d)", len(p.list.Shown()), auroraCount)
		}
	})

	t.Run("case insensitive", func(t *testing.T) {
		p.list.SetFilter("aurora")
		lower := len(p.list.Shown())
		p.list.SetFilter("Aurora")
		upper := len(p.list.Shown())
		p.list.SetFilter("AURORA")
		allCaps := len(p.list.Shown())
		if lower != upper || lower != allCaps {
			t.Errorf("case mismatch: aurora=%d, Aurora=%d, AURORA=%d", lower, upper, allCaps)
		}
		if lower == 0 {
			t.Error("expected results for 'aurora'")
		}
	})

	t.Run("no match", func(t *testing.T) {
		p.list.SetFilter("zzz")
		if len(p.list.Shown()) != 0 {
			t.Errorf("'zzz': got %d results, want 0", len(p.list.Shown()))
		}
		p.list.SetFilter("aurora zzz")
		if len(p.list.Shown()) != 0 {
			t.Errorf("'aurora zzz': got %d results, want 0", len(p.list.Shown()))
		}
	})
}

func TestActivate_WhenServiceSucceeds_ShouldReturnStateListMsg(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) { return resources, nil }}
	p := New(svc)
	h := sdktest.NewDeps(svc)

	p.Init(h.Deps)
	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()

	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result StateListMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(StateListMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain StateListMsg")
	}
	if result.Err != nil {
		t.Errorf("StateListMsg.Err = %v, want nil", result.Err)
	}
	if len(result.Resources) != 2 {
		t.Errorf("len(Resources) = %d, want 2", len(result.Resources))
	}
}

func TestActivate_WhenSubcommandMv_WrongArity_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "mv", Targets: []string{"only.one"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for wrong arity, got nil")
	}
	if len(svc.StateMoveCalls) != 0 {
		t.Errorf("StateMoveCalls = %v, want empty", svc.StateMoveCalls)
	}
}

func TestActivate_WhenSubcommandRm_NoTargets_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "rm"})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for empty targets")
	}
	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
	if len(svc.StateRmCalls) != 0 {
		t.Errorf("StateRmCalls = %v, want empty", svc.StateRmCalls)
	}
}

func TestActivate_WhenSubcommandUnknown_ShouldReportError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	cmd := p.Activate(Input{Subcommand: "bogus", Targets: []string{"a"}})
	msg := cmd()
	done, ok := msg.(cliRmDoneMsg)
	if !ok {
		t.Fatalf("got %T, want cliRmDoneMsg", msg)
	}
	if done.Err == nil {
		t.Error("expected error for unknown subcommand")
	}
	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
}

func TestInspectSelected_WhenServiceSucceeds_ShouldReturnDetailMsg(t *testing.T) {
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "i-123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.resources = []sdk.Resource{
		{Address: "aws_instance.web"},
	}
	p.list.SetItems(p.resources, 0)

	cmd := p.InspectSelected()
	if cmd == nil {
		t.Error("InspectSelected() returned nil cmd")
	}

	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("InspectSelected cmd returned %T, want tea.BatchMsg", msg)
	}
	var detail ResourceDetailMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(ResourceDetailMsg); ok {
			detail = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain ResourceDetailMsg")
	}
	if detail.Address != "aws_instance.web" {
		t.Errorf("detail.Address = %q, want %q", detail.Address, "aws_instance.web")
	}
}

func TestUpdate_WhenCliRmDoneMsg_Error_ShouldRecordError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.mutating = true

	updated, _ := p.Update(cliRmDoneMsg{Err: errors.New("boom")})
	got := updated.(*Plugin)
	if got.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", got.status)
	}
	if got.errMsg != "boom" {
		t.Errorf("errMsg = %q, want %q", got.errMsg, "boom")
	}
}

func TestUpdate_WhenCliRmDoneMsg_Success_ShouldMarkDone(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusLoading
	p.mutating = true

	updated, _ := p.Update(cliRmDoneMsg{})
	got := updated.(*Plugin)
	if got.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone", got.status)
	}
	if got.mutating {
		t.Error("mutating should be cleared on rm done")
	}
}

func TestUpdate_WhenCtrlRPressed_ShouldRefreshInDoneOrError(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone

	// ctrl+r triggers refresh in normal mode
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusDone: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r works in error state too
	p.status = sdk.StatusError
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("after ctrl+r in sdk.StatusError: cmd = nil, want non-nil (refresh)")
	}

	// ctrl+r does nothing in Loading
	p.status = sdk.StatusLoading
	_, cmd = p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("after ctrl+r in sdk.StatusLoading: cmd != nil, want nil")
	}
}

func TestUpdate_WhenResourceDetailSuccess_ShouldShowDetail(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusDone

	result, cmd := p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: `{"id": "i-123"}`, read: pp.reads})
	if cmd != nil {
		t.Errorf("Update(ResourceDetailMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if top := updated.stack.Peek().ID(); top != "inspect" {
		t.Errorf("top frame = %q, want inspect", top)
	}
	if view := updated.View(80, 20); !strings.Contains(view, `{"id": "i-123"}`) {
		t.Errorf("view = %q, want it to show %q", view, `{"id": "i-123"}`)
	}
	if updated.detail.Address() != "aws_instance.web" {
		t.Errorf("detailAddr = %q, want %q", updated.detail.Address(), "aws_instance.web")
	}
	if !updated.Ready() {
		t.Error("Ready() = false with details open, want true")
	}
}

func TestUpdate_WhenStateListError_ShouldSetErrorStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	result, cmd := p.Update(StateListMsg{Resources: nil, Err: errors.New("load failed")})
	if cmd != nil {
		t.Errorf("Update(StateListMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "load failed" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "load failed")
	}
}

func TestUpdate_WhenStateListSuccess_ShouldSetDoneWithResources(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)
	p.Init(sdktest.NewDeps(svc).Deps)
	pp := p.(*Plugin)
	pp.status = sdk.StatusLoading

	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}

	result, cmd := p.Update(StateListMsg{Resources: resources, Err: nil})
	if cmd == nil {
		t.Fatal("Update(StateListMsg) cmd = nil, want StateRefreshedEvent cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.StateRefreshedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.StateRefreshedEvent", msg)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if len(updated.resources) != 1 {
		t.Errorf("len(resources) = %d, want 1", len(updated.resources))
	}
	if len(updated.list.Shown()) != 1 {
		t.Errorf("len(filtered) = %d, want 1", len(updated.list.Shown()))
	}
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
}
