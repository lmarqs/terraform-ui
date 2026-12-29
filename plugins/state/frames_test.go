package state

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

func TestListFrame_CtrlR_GivenPannedList_ShouldKeepThePan(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})
	f := &listFrame{plugin: p}
	f.Update(keyMsg("right"))
	f.Update(keyMsg("ctrl+r"))
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: wideText}}, read: p.reads})

	if got := hiddenColumns(t, p.View(40, 20), "[ ] "+wideText); got != 10 {
		t.Errorf("hidden columns after ctrl+r = %d, want 10", got)
	}
}

func TestDetailFrame_Update_WhenEsc_ShouldReturnNilAndResetState(t *testing.T) {
	text := strings.Repeat(wideText+"\n", 50)
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", text)
	f := &detailFrame{plugin: p}
	f.Update(keyMsg("down"))
	f.Update(keyMsg("right"))

	result, _ := f.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if result != nil {
		t.Error("expected nil result on esc (pop frame)")
	}
	if p.status != sdk.StatusDone {
		t.Errorf("expected status=Done after esc, got %v", p.status)
	}
	if view := f.View(80, 20); strings.Contains(view, "<020>") {
		t.Errorf("expected detail cleared after esc, got:\n%s", view)
	}
	if p.detail.Address() != "" {
		t.Error("expected detail address cleared after esc")
	}
	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: text, read: p.reads})
	view := p.View(80, 20)
	if !strings.Contains(view, "[1/36]") {
		t.Errorf("expected the top of the text on reopen after esc, got:\n%s", view)
	}
	if got := hiddenColumns(t, view, wideText); got != 0 {
		t.Errorf("hidden columns on reopen after esc = %d, want 0", got)
	}
}

func TestListFrame_WhenEKeyOnBranchRow_ShouldRequestEditForModulePath(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.vpc.aws_subnet.private[0]", Type: "aws_subnet"},
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	node := p.list.CursorNode()
	if node == nil || node.Kind != tree.KindBranch {
		t.Fatalf("cursor row = %+v, want a branch row", node)
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("'e' on a module row: cmd = nil, want an edit request")
	}
	msg, ok := cmd().(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("msg = %T, want EditRequestMsg", cmd())
	}
	if !slices.Equal(msg.Addresses, []string{"module.vpc"}) {
		t.Errorf("EditRequestMsg.Addresses = %v, want [module.vpc]", msg.Addresses)
	}
}

func TestListFrame_Update_WhenEsc_ShouldReturnDeactivateCmd(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for esc in list frame")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("expected DeactivateMsg, got %T", msg)
	}
}

// An edit that changes the source invalidates the plan while State is open,
// which resets State to Idle on screen; ^r is still shown, so it must load.
func TestListFrame_Update_WhenCtrlRAfterInvalidationWhileOpen_ShouldLoadState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if p.status != sdk.StatusIdle {
		t.Fatalf("status after PlanInvalidatedEvent = %v, want StatusIdle", p.status)
	}
	f := &listFrame{plugin: p}
	if !slices.Contains(f.Hints(), sdk.HintSetRefresh.Hints()[0]) {
		t.Fatalf("Hints() = %v, want ^r refresh", f.Hints())
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil || p.status != sdk.StatusLoading {
		t.Errorf("ctrl+r in Idle: cmd = %v, status = %v, want a load and StatusLoading", cmd, p.status)
	}
}

// A load still in flight when an invalidation resets State to Idle is
// superseded by the ctrl+r load: its late result must not overwrite the newer one.
func TestListFrame_Update_WhenSupersededLoadLandsLast_ShouldKeepRefreshResult(t *testing.T) {
	fresh := []sdk.Resource{{Address: "aws_instance.fresh", Type: "aws_instance"}}
	tests := []struct {
		name  string
		first func(context.Context) ([]sdk.Resource, error)
	}{
		{name: "WhenOlderData", first: func(context.Context) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: "aws_instance.old", Type: "aws_instance"}}, nil
		}},
		{name: "WhenCancelled", first: func(ctx context.Context) ([]sdk.Resource, error) {
			return nil, ctx.Err()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{StateListFn: func(ctx context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
				if len(opts) == 0 { // Activate's load; Refresh passes SkipCache
					return tt.first(ctx)
				}
				return fresh, nil
			}}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			first := p.Activate(Input{})
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			f := &listFrame{plugin: p}
			_, refresh := f.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

			p.Update(stateListMsgIn(t, refresh))
			p.Update(stateListMsgIn(t, first))

			if p.status != sdk.StatusDone || len(p.resources) != 1 || p.resources[0].Address != "aws_instance.fresh" {
				t.Errorf("status = %v, resources = %v, want StatusDone with the refresh's result", p.status, p.resources)
			}
		})
	}
}

func stateListMsgIn(t *testing.T, cmd tea.Cmd) StateListMsg {
	t.Helper()
	msg := cmd()
	if m, ok := msg.(StateListMsg); ok {
		return m
	}
	batch, _ := msg.(tea.BatchMsg)
	for _, c := range batch {
		if c == nil {
			continue
		}
		if m, ok := c().(StateListMsg); ok {
			return m
		}
	}
	t.Fatal("load cmd emits no StateListMsg")
	return StateListMsg{}
}

func TestListFrame_Slash_GivenNoLoadedList_ShouldNotOpenFilter(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusIdle, sdk.StatusLoading, sdk.StatusError} {
		p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
		p.status = status

		p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

		if p.Filtering() || p.CapturesKeys() {
			t.Errorf("status %v: / opened a filter that is not drawn", status)
		}
	}
}

func TestPlugin_CapturesKeys_GivenFilterOpen_WhenStateInvalidated_ShouldKeepTheFilter(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.CapturesKeys() {
		t.Fatal("an open filter should capture keys")
	}

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if !p.CapturesKeys() || p.Status() != sdk.StatusLoading {
		t.Errorf("CapturesKeys() = %t, status = %v; want the filter kept over a reload", p.CapturesKeys(), p.Status())
	}
}

func TestPlugin_Update_GivenFilterOpen_WhenMutationFails_ShouldShowTheErrorAndAllowRetry(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	p.Update(StateListMsg{Err: errors.New("state rm failed")})

	if p.CapturesKeys() || p.Filtering() {
		t.Errorf("CapturesKeys() = %t, Filtering() = %t, want the filter closed", p.CapturesKeys(), p.Filtering())
	}
	if view := p.View(80, 24); !strings.Contains(view, "state rm failed") {
		t.Errorf("View() should show the error, got %q", view)
	}

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

	if cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("ctrl+r should retry: cmd = %v, status = %v", cmd, p.Status())
	}
}

// showDetail puts the details on top, as a loaded ResourceDetailMsg does.
func showDetail(p *Plugin) {
	p.status = sdk.StatusDone
	p.stack.Push(&detailFrame{plugin: p})
}

// wideText is wider than any pane here, and each part of it occurs once.
var wideText = func() string {
	var b strings.Builder
	for column := 0; column < 300; column += 5 {
		fmt.Fprintf(&b, "<%03d>", column)
	}
	return b.String()
}()

// hiddenColumns returns how far view has panned over text, the only wide line in it.
func hiddenColumns(t *testing.T, view, text string) int {
	t.Helper()
	view = sdktest.StripANSI(view)
	for column := range len(text) - 10 {
		if strings.Contains(view, text[column:column+10]) {
			return column
		}
	}
	t.Fatalf("view has no part of %q:\n%s", text, view)
	return 0
}

// openDetails loads two resources and opens the first one's details.
func openDetails(t *testing.T, detail string) *Plugin {
	t.Helper()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(StateListMsg{Resources: []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}})
	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: detail, read: p.reads})
	return p
}

func assertListDrawn(t *testing.T, view string) {
	t.Helper()
	for _, address := range []string{"aws_instance.web", "aws_s3_bucket.data"} {
		if !strings.Contains(view, address) {
			t.Errorf("view lacks %s, want the list, got %q", address, view)
		}
	}
}

func TestView_GivenDetailsClearedFromStack_ShouldDrawList(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.Stack().Clear()

	assertListDrawn(t, p.View(80, 20))
	if !p.Ready() {
		t.Error("Ready() = false after details are cleared, want true")
	}
}

func TestView_GivenActionMenuOpen_ShouldDrawMenu(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)
	p.Stack().Clear()
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	view := p.View(80, 20)
	for _, label := range []string{"move", "import"} {
		if !strings.Contains(view, label) {
			t.Errorf("view lacks %q, want the action menu, got %q", label, view)
		}
	}
}

func TestUpdate_GivenDetailsOpen_WhenStateListFails_ShouldShowErrorAndAllowRetry(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.Update(StateListMsg{Err: errors.New("state rm failed")})

	if view := p.View(80, 20); !strings.Contains(view, "state rm failed") {
		t.Errorf("view = %q, want the error", view)
	}
	if depth, top := p.Stack().Depth(), p.Stack().Peek().ID(); depth != 1 || top != "list" {
		t.Errorf("stack depth = %d, top = %q, want only the list", depth, top)
	}
	if _, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR}); cmd == nil {
		t.Error("expected ^r to retry")
	}
}

func TestUpdate_GivenScrolledDetailsCleared_WhenAnotherOpens_ShouldStartAtTop(t *testing.T) {
	long := strings.Repeat("old "+strings.Repeat("x", 200)+"\n", 50)
	p := openDetails(t, long)
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.Update(tea.KeyMsg{Type: tea.KeyRight})
	p.Stack().Clear()

	p.Update(ResourceDetailMsg{Address: "aws_s3_bucket.data", Detail: "first line\n" + long, read: p.reads})

	if view := p.View(80, 20); !strings.Contains(view, "first line") {
		t.Errorf("view = %q, want the first line of the new details", view)
	}
}

func TestView_GivenDetailsOpen_WhenPlanInvalidated_ShouldShowLoadingThenList(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if view := p.View(80, 20); !strings.Contains(view, "Loading state...") {
		t.Errorf("view = %q, want the loading text", view)
	}
	p.Update(StateListMsg{Resources: []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}})
	assertListDrawn(t, p.View(80, 20))
}

func TestListFrame_RowActions_GivenListNotDrawn_ShouldDoNothing(t *testing.T) {
	hide := map[string]func(p *Plugin){
		"failed mutation": func(p *Plugin) { p.Update(StateListMsg{Err: errors.New("state rm failed")}) },
		"loading details": func(p *Plugin) { p.InspectSelected() },
	}
	for name, hideList := range hide {
		for _, key := range []string{"enter", "i", " ", "d", "e", "m", "t", "T", "n", "u", "!"} {
			t.Run(name+" "+key, func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
				p.GetCtx().Pins = sdk.Pins{"aws_instance.web"} // "!" acts on pins
				hideList(p)
				status := p.Status()

				msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
				if key == "enter" {
					msg = tea.KeyMsg{Type: tea.KeyEnter}
				}
				_, cmd := p.Update(msg)

				if cmd != nil || p.Stack().Depth() != 1 || p.Status() != status {
					t.Errorf("cmd = %v, stack depth = %d, status = %v; want nothing to happen", cmd != nil, p.Stack().Depth(), p.Status())
				}
			})
		}
	}
}

func TestUpdate_GivenDetailsLoading_WhenSuperseded_ShouldDropThem(t *testing.T) {
	list := StateListMsg{Resources: []sdk.Resource{{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"}}}
	tests := []struct {
		name      string
		supersede func(p *Plugin)
		want      sdk.Status
	}{
		{"plan invalidated", func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) }, sdk.StatusIdle},
		{"lock cleared", func(p *Plugin) { p.HandleLockCleared(sdk.LockClearedEvent{}) }, sdk.StatusIdle},
		{"context switched", func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		}, sdk.StatusIdle},
		{"refreshed", func(p *Plugin) { p.Refresh(); p.Update(list) }, sdk.StatusDone},
		{"mutation failed", func(p *Plugin) { p.Update(StateListMsg{Err: errors.New("state rm failed")}) }, sdk.StatusError},
		{"removal running", func(p *Plugin) { confirm(t, p.requestDelete("aws_instance.web")) }, sdk.StatusLoading},
		{"batch removal running", func(p *Plugin) { confirm(t, p.batchDelete([]string{"aws_instance.web"}, nil)) }, sdk.StatusLoading},
	}
	for _, tt := range tests {
		for _, err := range []error{nil, context.Canceled} {
			t.Run(fmt.Sprintf("%s/err=%v", tt.name, err), func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
				p.Svc = &sdktest.MockService{ShowFn: func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
					return sdk.ResourceDetail{Text: "old detail"}, err
				}}
				p.InspectSelected()
				late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
				tt.supersede(p)

				p.Update(late())

				if p.Status() != tt.want || p.Stack().Depth() != 1 {
					t.Errorf("status = %v, stack depth = %d; want status %v with the list frame alone", p.Status(), p.Stack().Depth(), tt.want)
				}
			})
		}
	}
}

func confirm(t *testing.T, request tea.Cmd) {
	t.Helper()
	if request().(sdk.RequestInputMsg).Request.Callback("y") == nil {
		t.Fatal("setup: confirming starts nothing")
	}
}

func TestActivate_GivenDetailsArrivedAfterInvalidation_ShouldReload(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	p.Update(late())

	cmd := p.Activate(Input{})

	if cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("cmd = %v, status = %v; want State to load again", cmd != nil, p.Status())
	}
}

func TestUpdate_GivenListLoading_WhenContextSwitched_ShouldDropTheOldList(t *testing.T) {
	p := newTestPlugin(nil)
	p.Svc = &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "aws_instance.old_workspace"}}, nil
	}}
	late := p.loadState()
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})

	p.Update(late())

	if p.Status() != sdk.StatusIdle || len(p.resources) != 0 {
		t.Errorf("status = %v with %d resources; want idle, so the next entry loads the new context", p.Status(), len(p.resources))
	}
}

var mutations = map[string]func(p *Plugin) tea.Cmd{
	"remove": func(p *Plugin) tea.Cmd { return answer(p.requestDelete("aws_instance.web"), "y") },
	"batch remove": func(p *Plugin) tea.Cmd {
		return answer(p.batchDelete([]string{"aws_instance.web", "aws_s3_bucket.data"}, nil), "y")
	},
	"move": func(p *Plugin) tea.Cmd {
		return answer(answer(p.requestMove("aws_instance.web", false), "aws_instance.new"), "y")
	},
}

func answer(request tea.Cmd, input string) tea.Cmd {
	return request().(sdk.RequestInputMsg).Request.Callback(input)
}

// newMutatingPlugin returns a loaded State and the command of a mutation started
// on it, which ends with err. ctx is the mutation's, once the command has run.
func newMutatingPlugin(t *testing.T, name string, err error) (p *Plugin, run tea.Cmd, ctx *context.Context) {
	t.Helper()
	p = newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	ctx = new(context.Context)
	p.Svc = &sdktest.MockService{
		StateRmFn:   func(c context.Context, _ string) error { *ctx = c; return err },
		StateMoveFn: func(c context.Context, _, _ string) error { *ctx = c; return err },
	}
	mutation := mutations[name](p)
	return p, func() tea.Msg { return firstResult(mutation) }, ctx
}

// firstResult runs the first command of a batch, which does the work; the timer's
// tick follows it.
func firstResult(cmd tea.Cmd) tea.Msg {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return batch[0]()
	}
	return msg
}

var namedKeys = map[string]tea.KeyType{
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
	"enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"ctrl+p": tea.KeyCtrlP, "ctrl+r": tea.KeyCtrlR, "ctrl+t": tea.KeyCtrlT, "ctrl+w": tea.KeyCtrlW,
}

func keyMsg(key string) tea.KeyMsg {
	if keyType, ok := namedKeys[key]; ok {
		return tea.KeyMsg{Type: keyType}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func TestKeys_GivenMutationRunning_ShouldStartNoOtherTerraformCommand(t *testing.T) {
	views := map[string]struct {
		open func(p *Plugin)
		keys []string
	}{
		"list":    {func(*Plugin) {}, []string{"enter", "i", "ctrl+r", "d", "m", "t", "T", "n", "!"}},
		"filter":  {func(p *Plugin) { p.Update(keyMsg("/")) }, []string{"enter"}},
		"details": {func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) }, []string{"d", "m", "t", "T", "n"}},
	}
	for name := range mutations {
		for viewName, view := range views {
			for _, key := range view.keys {
				t.Run(name+"/"+viewName+"/"+key, func(t *testing.T) {
					p, run, ctx := newMutatingPlugin(t, name, nil)
					p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}
					run()
					view.open(p)
					depth := p.Stack().Depth()

					_, cmd := p.Update(keyMsg(key))

					if cmd != nil || p.Stack().Depth() != depth || p.Status() != sdk.StatusDone {
						t.Errorf("cmd = %t, stack depth = %d, status = %v; want the key ignored", cmd != nil, p.Stack().Depth(), p.Status())
					}
					if (*ctx).Err() != nil || !p.Busy() {
						t.Errorf("mutation context = %v, Busy() = %t; want it still running", (*ctx).Err(), p.Busy())
					}
				})
			}
		}
	}
}

func TestMutation_GivenAnotherRunning_WhenConfirmed_ShouldNotStart(t *testing.T) {
	for name, start := range mutations {
		t.Run(name, func(t *testing.T) {
			p, run, ctx := newMutatingPlugin(t, "remove", nil)
			run()

			if start(p) != nil || (*ctx).Err() != nil {
				t.Errorf("second mutation started or cancelled the first: context = %v", (*ctx).Err())
			}
		})
	}
}

func TestHints_GivenMutationRunning_ShouldOfferOnlyWorkingKeys(t *testing.T) {
	p, _, _ := newMutatingPlugin(t, "remove", nil)
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}

	for _, chips := range [][]ui.ActionChip{p.listActions(), p.detailActions()} {
		if want := []ui.ActionChip{{Key: "e", Label: "edit"}}; !slices.Equal(chips, want) {
			t.Errorf("actions = %v, want %v", chips, want)
		}
	}
	hints := p.Stack().Hints()
	p.Update(keyMsg("/"))
	hints = append(hints, p.Stack().Hints()...)
	for _, unwanted := range []sdk.KeyHint{sdk.HintSetRefresh.Hints()[0], sdk.HintSetInspect.Hints()[0]} {
		if slices.Contains(hints, unwanted) {
			t.Errorf("hints = %v, want no %v", hints, unwanted)
		}
	}

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if hints := p.Stack().Hints(); slices.Contains(hints, sdk.HintSetRefresh.Hints()[0]) {
		t.Errorf("hints after an invalidation = %v, want no refresh while the mutation runs", hints)
	}
}

func TestMutation_GivenSuperseded_WhenItEnds_ShouldLoadAFreshList(t *testing.T) {
	supersede := map[string]func(p *Plugin){
		"plan invalidated": func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) },
		"lock cleared":     func(p *Plugin) { p.HandleLockCleared(sdk.LockClearedEvent{}) },
		"context switched": func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		},
	}
	for name := range mutations {
		for cause, drop := range supersede {
			for _, err := range []error{nil, errors.New("state failed")} {
				t.Run(fmt.Sprintf("%s/%s/err=%v", name, cause, err), func(t *testing.T) {
					p, run, ctx := newMutatingPlugin(t, name, err)
					end := run()
					drop(p)
					if cmd := p.Activate(Input{}); cmd != nil || (*ctx).Err() != nil || !p.Busy() {
						t.Fatalf("re-entry: load = %t, mutation context = %v, Busy() = %t; want it to wait for the mutation", cmd != nil, (*ctx).Err(), p.Busy())
					}
					fresh := recordLoads(p)

					_, cmd := p.Update(end)

					if p.Busy() || p.Status() != sdk.StatusLoading || strings.Contains(p.View(80, 20), "state failed") {
						t.Fatalf("Busy() = %t, status = %v, view = %q; want a load without the old error", p.Busy(), p.Status(), p.View(80, 20))
					}
					p.Update(stateListMsgIn(t, cmd))
					if !slices.Equal(*fresh, []bool{true}) || p.Status() != sdk.StatusDone {
						t.Errorf("loads that skip the cache = %v, status = %v; want one fresh load", *fresh, p.Status())
					}
				})
			}
		}
	}
}

func recordLoads(p *Plugin) *[]bool {
	fresh := new([]bool)
	p.Svc = &sdktest.MockService{StateListFn: func(_ context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
		*fresh = append(*fresh, sdk.ApplyStateListOptions(opts).ShouldSkipCache())
		return nil, nil
	}}
	return fresh
}

// The list was loaded while the mutation ran, so it can lack its effect.
func TestActivate_GivenListOlderThanAMutation_ShouldLoadAFreshList(t *testing.T) {
	tests := map[string]func(p *Plugin){
		"superseded, list reloaded meanwhile": func(p *Plugin) {
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web"}}})
		},
		"failed": func(*Plugin) {},
	}
	for name, before := range tests {
		t.Run(name, func(t *testing.T) {
			p, run, _ := newMutatingPlugin(t, "batch remove", errors.New("state rm failed"))
			before(p)
			p.Update(run())
			fresh := recordLoads(p)

			cmd := p.Activate(Input{})
			if cmd == nil {
				t.Fatal("re-entry loads nothing")
			}
			p.Update(stateListMsgIn(t, cmd))

			if !slices.Equal(*fresh, []bool{true}) {
				t.Errorf("loads that skip the cache = %v, want one fresh load", *fresh)
			}
			if p.Activate(Input{}) != nil {
				t.Error("a second entry loads the fresh list again")
			}
		})
	}
}

func TestCursorPosition_GivenListNotDrawn_ShouldReportNone(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	p.Svc = &sdktest.MockService{}
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}
	p.InspectSelected()
	late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.Update(late())
	if cursor, total := p.CursorPosition(); cursor != 0 || total != 0 {
		t.Errorf("in the details of row 1: CursorPosition() = (%d, %d), want none", cursor, total)
	}

	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cursor, total := p.CursorPosition(); cursor != 2 || total != 2 {
		t.Errorf("back in the list: CursorPosition() = (%d, %d), want (2, 2)", cursor, total)
	}
	p.Update(keyMsg("!"))
	if cursor, total := p.CursorPosition(); cursor != 0 || total != 0 {
		t.Errorf("in the batch palette: CursorPosition() = (%d, %d), want none", cursor, total)
	}
}

func TestPinnedOnly_ShouldListOnlyPinsWhereverItIsDrawn(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}}
	for name, show := range map[string]func(p *Plugin){
		"filter opened": func(p *Plugin) { p.Update(keyMsg("/")) },
		"list reloaded": func(p *Plugin) { p.Refresh(); p.Update(StateListMsg{Resources: resources}) },
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin(resources)
			p.GetCtx().Pins = sdk.Pins{"aws_s3_bucket.data"}
			p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

			show(p)

			view := p.View(80, 20)
			if !strings.Contains(view, "[pinned]") || strings.Contains(view, "aws_instance.web") || p.SelectedResource().Address != "aws_s3_bucket.data" {
				t.Errorf("selected = %q, view = %q; want the pinned resource alone", p.SelectedResource().Address, view)
			}
		})
	}
}

func TestUpdate_GivenFailedMutationThenReset_WhenAnOldLoadLands_ShouldLoadNothing(t *testing.T) {
	p, run, _ := newMutatingPlugin(t, "remove", errors.New("state rm failed"))
	p.Update(run())
	old := p.loadState()
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if _, cmd := p.Update(old()); cmd != nil || p.Status() != sdk.StatusIdle {
		t.Errorf("cmd = %t, status = %v; want the old result dropped", cmd != nil, p.Status())
	}
}

func TestView_GivenMutationRunning_ShouldSayWhatRuns(t *testing.T) {
	running := map[string]string{
		"remove":       "Removing aws_instance.web from state... 0s",
		"batch remove": "Removing 2 resources from state... 0s",
		"move":         "Moving aws_instance.web → aws_instance.new... 0s",
	}
	views := map[string]func(p *Plugin){
		"list":        func(*Plugin) {},
		"filter":      func(p *Plugin) { p.Update(keyMsg("/")) },
		"details":     func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) },
		"invalidated": func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) },
		"invalidated under a filter": func(p *Plugin) {
			p.Update(keyMsg("/"))
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
		},
	}
	for name, want := range running {
		for viewName, open := range views {
			t.Run(name+"/"+viewName, func(t *testing.T) {
				p, run, ctx := newMutatingPlugin(t, name, nil)
				end := run()
				open(p)

				view := p.View(80, 12)
				if first, _, _ := strings.Cut(view, "\n"); !strings.Contains(first, want) || strings.Contains(view, "Loading") {
					t.Errorf("view = %q, want it to start with %q", view, want)
				}
				if height := strings.Count(view, "\n") + 1; height > 12 {
					t.Errorf("view takes %d lines of 12", height)
				}
				if (*ctx).Err() != nil {
					t.Error("the mutation was cancelled")
				}

				p.Update(end)
				if view := p.View(80, 12); strings.Contains(view, want) {
					t.Errorf("view after the end = %q, want no status", view)
				}
			})
		}
	}
}

func TestTimer_GivenMutationRunning_ShouldTickUntilItEnds(t *testing.T) {
	p, _, _ := newMutatingPlugin(t, "remove", nil)
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if !p.timer.Running() {
		t.Error("an invalidation stopped the running mutation's timer")
	}
	failed, run, _ := newMutatingPlugin(t, "remove", errors.New("state rm failed"))
	failed.Update(run())
	if failed.timer.Running() {
		t.Error("the timer runs on after the mutation ended")
	}
}

func TestEsc_GivenASubViewWhileAMutationRuns_ShouldCloseOnlyTheSubView(t *testing.T) {
	views := map[string]func(p *Plugin){
		"filter":  func(p *Plugin) { p.Update(keyMsg("/")) },
		"details": func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) },
		"palette": func(p *Plugin) { p.stack.Push(p.buildActionFrame("aws_instance.web", true)) },
	}
	for name := range mutations {
		for viewName, open := range views {
			t.Run(name+"/"+viewName, func(t *testing.T) {
				p, run, ctx := newMutatingPlugin(t, name, nil)
				run()
				open(p)

				if _, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil {
					t.Errorf("Esc returned %#v, want nothing", cmd())
				}

				if p.Stack().Depth() != 1 || (*ctx).Err() != nil || !p.Busy() {
					t.Errorf("stack depth = %d, mutation context = %v, Busy() = %t; want the list and the mutation running", p.Stack().Depth(), (*ctx).Err(), p.Busy())
				}
			})
		}
	}
}

func TestCancel_GivenWorkRunning_ShouldDropOnlyALoad(t *testing.T) {
	tests := []struct {
		name  string
		start func(p *Plugin)
		want  sdk.Status
	}{
		{"details loading", func(p *Plugin) { p.InspectSelected() }, sdk.StatusDone},
		{"list loading", func(p *Plugin) { p.Refresh() }, sdk.StatusIdle},
		{"subcommand running", func(p *Plugin) {
			p.Activate(Input{Subcommand: "taint", Targets: []string{"aws_instance.web"}})
		}, sdk.StatusLoading},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
			tt.start(p)

			p.Cancel()

			if p.Status() != tt.want {
				t.Errorf("status = %v, want %v", p.Status(), tt.want)
			}
		})
	}
}

func TestCtrlP_GivenNothingPinned_ShouldKeepTheCursor(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	p.Update(keyMsg("down"))

	p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

	if p.list.PinnedOnly() || p.SelectedResource().Address != "aws_s3_bucket.data" {
		t.Errorf("pinnedOnly = %t, selected = %q; want nothing to change", p.list.PinnedOnly(), p.SelectedResource().Address)
	}
}

func TestView_GivenMutationRunningInANarrowPane_ShouldKeepItsStatusOnOneLine(t *testing.T) {
	p, run, _ := newMutatingPlugin(t, "remove", nil)
	run()

	first, _, _ := strings.Cut(ansi.Strip(p.View(24, 12)), "\n")

	if want := "Removing aws_inst…... 0s"; first != want {
		t.Errorf("status = %q, want %q", first, want)
	}
}

func TestStateFilter_GivenPartOfASecret_ShouldNotMatch(t *testing.T) {
	filtered := func(text string) (view, log string) {
		p, out := newLoggedPlugin(&sdktest.MockService{})
		// The password, hunter2, is sensitive, so Values leaves it out.
		p.Update(StateListMsg{Resources: []sdk.Resource{{
			Address: "aws_db.x", Type: "aws_db", Values: []sdk.ResourceValue{{Path: "id", Folded: "db-1"}},
		}}})
		p.Update(keyMsg("/"))
		p.Update(keyMsg(text))
		return strings.ReplaceAll(ansi.Strip(p.View(80, 10)), text, "TEXT"), withoutTimes(out.String())
	}

	view, log := filtered("hunter")
	noMatch, noMatchLog := filtered("zzzzzz")

	if !strings.Contains(view, "No resources found.") {
		t.Errorf("part of a secret matches:\n%s", view)
	}
	if view != noMatch || log != noMatchLog {
		t.Errorf("part of a secret does not look like no match:\n%s\n%s\nwant\n%s\n%s", view, log, noMatch, noMatchLog)
	}
}

func withoutTimes(log string) string {
	return regexp.MustCompile(`time=\S+ `).ReplaceAllString(log, "")
}

func TestStateRow_GivenAValueMatch_ShouldNameTheAttribute(t *testing.T) {
	resource := sdk.Resource{Address: "module.db.aws_db.x", Type: "aws_db", Values: []sdk.ResourceValue{{Path: "id", Folded: "web-1"}}}
	tainted, odd := resource, resource
	tainted.Tainted = true
	odd.Values = []sdk.ResourceValue{{Path: "tags.a\x1b[2J", Folded: "web-1"}}
	for name, tt := range map[string]struct {
		resource sdk.Resource
		filter   string
		tree     bool
		want     string
	}{
		"list":              {resource, "web", false, "module.db.aws_db.x  aws_db (matches id)"},
		"tree":              {resource, "web", true, "aws_db.x  aws_db (matches id)"},
		"tainted":           {tainted, "web", false, "module.db.aws_db.x  aws_db [tainted] (matches id)"},
		"escape in a key":   {odd, "web", false, `module.db.aws_db.x  aws_db (matches tags.a\x1b[2J)`},
		"address match":     {resource, "aws_db.x", false, "module.db.aws_db.x  aws_db"},
		"no filter":         {resource, "", false, "module.db.aws_db.x  aws_db"},
		"shorter than that": {resource, "we", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{tt.resource})
			if tt.tree {
				p.Update(keyMsg("ctrl+t"))
			}
			p.list.SetFilter(tt.filter)

			last := ""
			if rows := p.list.Rows(); len(rows) > 0 {
				last = ansi.Strip(rows[len(rows)-1])
			}

			if !strings.HasSuffix(last, tt.want) || strings.Contains(last, "web-1") || tt.want == "" && last != "" {
				t.Errorf("row = %q, want it to end in %q", last, tt.want)
			}
		})
	}
}

func TestListFrame_Hints_GivenNoList_ShouldOfferWhatWorks(t *testing.T) {
	for status, want := range map[sdk.Status]sdk.HintSet{
		sdk.StatusIdle:    sdk.HintSetRefresh | sdk.HintSetQuit,
		sdk.StatusLoading: sdk.HintSetQuit,
		sdk.StatusError:   sdk.HintSetRetry | sdk.HintSetQuit,
	} {
		p := newTestPlugin(nil)
		p.status = status

		if hints := p.Stack().Hints(); !slices.Equal(hints, want.Hints()) {
			t.Errorf("status %v: Hints() = %v, want %v", status, hints, want.Hints())
		}
	}
}

func TestFrames_WhenTheMessageIsNoKey_ShouldIgnoreIt(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	for _, frame := range []sdk.Frame{&listFrame{plugin: p}, &detailFrame{plugin: p}} {
		if next, cmd := frame.Update(struct{}{}); next != frame || cmd != nil {
			t.Errorf("%s: stays = %t, command = %t; want nothing", frame.ID(), next == frame, cmd != nil)
		}
	}
}

// showsEnd reports whether view shows wideText up to its end, which only a wrapped line does.
func showsEnd(view string) bool { return strings.Contains(view, "<295>") }

func TestDetailFrame_Update_WhenCtrlW_ShouldToggleWrap(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat(wideText+"\n", 50))
	f := &detailFrame{plugin: p}

	for range 5 {
		f.Update(keyMsg("down"))
	}
	f.Update(keyMsg("right"))
	f.Update(keyMsg("ctrl+w"))
	if !slices.ContainsFunc(f.Hints(), func(h sdk.KeyHint) bool { return h.Description == "wrap(on)" }) {
		t.Errorf("hints after ctrl+w = %v, want wrap(on)", f.Hints())
	}
	if !slices.Contains(f.Hints(), sdk.HintBack) {
		t.Errorf("hints = %v, want Esc back", f.Hints())
	}
	view := f.View(40, 20)
	if !strings.Contains(view, "[1/") {
		t.Errorf("expected the top of the text after wrap toggle, got:\n%s", view)
	}
	if !showsEnd(view) {
		t.Error("expected the whole line after ctrl+w")
	}

	// Only the unwrapped view shows a pan.
	f.Update(keyMsg("ctrl+w"))
	view = f.View(40, 20)
	if showsEnd(view) {
		t.Error("expected a truncated line after the second ctrl+w")
	}
	if got := hiddenColumns(t, view, wideText); got != 0 {
		t.Errorf("hidden columns after wrap on and off = %d, want 0", got)
	}
}

func TestDetailFrame_Update_WhenLeft_ShouldPanLeft(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", wideText)
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("right"))
	f.Update(keyMsg("right"))
	f.Update(keyMsg("left"))
	if got := hiddenColumns(t, f.View(40, 20), wideText); got != 10 {
		t.Errorf("hidden columns after left = %d, want 10", got)
	}
}

func TestDetailFrame_Update_WhenUp_ShouldDecrementScroll(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat("line\n", 50))
	f := &detailFrame{plugin: p}

	for range 5 {
		f.Update(keyMsg("down"))
	}
	f.Update(keyMsg("up"))
	if view := f.View(80, 20); !strings.Contains(view, "[5/36]") {
		t.Errorf("view after up lacks [5/36]:\n%s", view)
	}
}

func TestListFrame_Hints_TreeMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	hints := p.stack.Hints()
	foundCollapse := false
	foundExpand := false
	for _, h := range hints {
		if h.Key == "[" {
			foundCollapse = true
		}
		if h.Key == "]" {
			foundExpand = true
		}
	}
	if !foundCollapse || !foundExpand {
		t.Error("list frame hints should include collapse/expand keys in tree mode")
	}
}

func TestDetailFrame_Update_WhenDown_ShouldIncrementScroll(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat("line\n", 50))
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("down"))
	if view := f.View(80, 20); !strings.Contains(view, "[2/36]") {
		t.Errorf("view after down lacks [2/36]:\n%s", view)
	}
}

func TestListFrame_GivenAKeyOfTheList_ShouldLeaveItToTheList(t *testing.T) {
	var resources []sdk.Resource
	for i := range 20 {
		resources = append(resources, sdk.Resource{Address: fmt.Sprintf("module.a.aws_instance.with_a_name_wider_than_the_view_%02d", i)})
	}
	for key, before := range map[string][]string{
		"down": nil, "j": nil, "pgdown": nil, "end": nil, "G": nil, "right": nil, "]": {"ctrl+t"},
		"up": {"G"}, "k": {"G"}, "pgup": {"G"}, "home": {"G"}, "g": {"G"}, "left": {"right"}, "[": {"ctrl+t", "]"},
	} {
		t.Run(key, func(t *testing.T) {
			p := newTestPlugin(resources)
			drawn := func() string { return fmt.Sprintln(p.CursorPosition()) + p.View(40, 10) }
			drawn()
			for _, key := range before {
				p.Update(keyMsg(key))
			}
			was := drawn()

			_, cmd := p.Update(keyMsg(key))

			if now := drawn(); now == was || cmd != nil {
				t.Errorf("command = %t, view =\n%s\nwant the list to move", cmd != nil, now)
			}
		})
	}
}
