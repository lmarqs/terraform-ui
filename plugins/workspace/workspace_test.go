package workspace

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
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func mockSvc(list []string, current string) *sdktest.MockService {
	return &sdktest.MockService{
		WorkspaceListFn: func(_ context.Context) ([]string, error) { return list, nil },
		WorkspaceFn:     func(_ context.Context) (string, error) { return current, nil },
	}
}

func TestPlugin_Lifecycle(t *testing.T) {
	svc := mockSvc([]string{"default"}, "default")
	p := New(svc)

	if p.ID() != "workspace" {
		t.Errorf("ID() = %q, want %q", p.ID(), "workspace")
	}
	if p.Name() != "Workspace" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Workspace")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.(*Plugin).Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(sdktest.NewDeps(svc).Deps); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.(*Plugin).Ready() {
		t.Error("Ready() should be false before activation")
	}
}

// listed returns a plugin that shows default, staging and temp, with the cursor on row selected.
func listed(t *testing.T, svc *sdktest.MockService, current string, selected int) *Plugin {
	t.Helper()
	p := New(svc).(*Plugin)
	p.Update(WorkspaceListMsg{Workspaces: []string{"default", "staging", "temp"}, Current: current})
	p.selected = selected
	return p
}

func press(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func TestActivate_ShouldLoadTheListAndTheCurrentWorkspace(t *testing.T) {
	failure := errors.New("network error")
	for name, tc := range map[string]struct {
		from                 sdk.Status
		listError, showError error
	}{
		"on the first entry": {from: sdk.StatusIdle},
		"after an error":     {from: sdk.StatusError},
		"list fails":         {listError: failure},
		"current name fails": {showError: failure},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{
				WorkspaceListFn: func(context.Context) ([]string, error) { return []string{"default", "staging"}, tc.listError },
				WorkspaceFn:     func(context.Context) (string, error) { return "staging", tc.showError },
			}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			p.status = tc.from

			cmd := p.Activate()

			if p.status != sdk.StatusLoading {
				t.Errorf("status = %v, want Loading", p.status)
			}
			got := cmd().(tea.BatchMsg)[0]().(WorkspaceListMsg)
			if tc.listError != nil || tc.showError != nil {
				if !errors.Is(got.Err, failure) {
					t.Errorf("Err = %v, want %v", got.Err, failure)
				}
				return
			}
			if got.Err != nil || !slices.Equal(got.Workspaces, []string{"default", "staging"}) || got.Current != "staging" {
				t.Errorf("message = %+v, want both workspaces and staging as the current one", got)
			}
		})
	}
}

func TestActivate_GivenDone_ShouldNotReload(t *testing.T) {
	svc := mockSvc([]string{"default"}, "default")
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone

	cmd := p.Activate()
	if cmd != nil {
		t.Error("Activate() from done should not reload")
	}
}

func TestUpdate_GivenSuccessfulList_ShouldPopulateWorkspaces(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading

	result, cmd := p.Update(WorkspaceListMsg{
		Workspaces: []string{"default", "staging", "production"},
		Current:    "staging",
	})
	if cmd != nil {
		t.Error("cmd should be nil on list success")
	}
	updated := result.(*Plugin)
	if updated.Status() != sdk.StatusDone {
		t.Errorf("status = %v, want Done", updated.Status())
	}
	if len(updated.Workspaces()) != 3 {
		t.Errorf("len(workspaces) = %d, want 3", len(updated.Workspaces()))
	}
	if updated.Current() != "staging" {
		t.Errorf("current = %q, want %q", updated.Current(), "staging")
	}
	if updated.Selected() != 1 {
		t.Errorf("selected = %d, want 1 (auto-select current)", updated.Selected())
	}
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
}

func TestUpdate_GivenAnError_ShouldShowIt(t *testing.T) {
	failure := errors.New("already exists")
	for name, msg := range map[string]tea.Msg{
		"list":   WorkspaceListMsg{Err: failure},
		"switch": WorkspaceSwitchMsg{Name: "x", Err: failure, PopBack: true},
		"create": WorkspaceCreateMsg{Name: "x", Err: failure},
		"delete": WorkspaceDeleteMsg{Err: failure},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.status = sdk.StatusLoading

			got, cmd := p.Update(msg)

			if got != p {
				t.Errorf("Update() = %v, want the plugin itself", got)
			}
			if cmd != nil || p.status != sdk.StatusError || p.errMsg != "already exists" {
				t.Errorf("command = %t, status = %v, errMsg = %q; want only the error", cmd != nil, p.status, p.errMsg)
			}
		})
	}
}

func TestFrame_GivenAnotherWorkspace_ShouldSwitchToItAndLeaveOnlyOnEnter(t *testing.T) {
	for name, tc := range map[string]struct {
		key     tea.KeyMsg
		message string
		leaves  bool
	}{
		"enter": {tea.KeyMsg{Type: tea.KeyEnter}, "Switching to staging...", true},
		"s":     {press('s'), "Selecting staging...", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := listed(t, &sdktest.MockService{}, "default", 1)

			cmd := p.stack.Update(tc.key)

			if p.status != sdk.StatusLoading || p.loadingMsg != tc.message {
				t.Errorf("status = %v, loadingMsg = %q; want Loading and %q", p.status, p.loadingMsg, tc.message)
			}
			got := cmd().(tea.BatchMsg)[0]().(WorkspaceSwitchMsg)
			if got.Name != "staging" || got.Err != nil || got.PopBack != tc.leaves {
				t.Errorf("message = %+v, want staging and PopBack %t", got, tc.leaves)
			}
		})
	}
}

func TestFrame_GivenNothingToActOn_ShouldIgnoreTheKey(t *testing.T) {
	loading := func(p *Plugin) { p.status = sdk.StatusLoading }
	empty := func(p *Plugin) { p.workspaces, p.selected = nil, 0 }
	current := func(p *Plugin) { p.current = "staging" }
	defaultRow := func(p *Plugin) { p.current, p.selected = "staging", 0 }
	enter, refresh := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyCtrlR}
	for name, tc := range map[string]struct {
		given func(*Plugin)
		key   tea.KeyMsg
	}{
		"enter while loading":  {loading, enter},
		"s while loading":      {loading, press('s')},
		"d while loading":      {loading, press('d')},
		"n while loading":      {loading, press('n')},
		"ctrl+r while loading": {loading, refresh},
		"enter without a row":  {empty, enter},
		"s without a row":      {empty, press('s')},
		"d without a row":      {empty, press('d')},
		"s on the current one": {current, press('s')},
		"d on the current one": {current, press('d')},
		"d on default":         {defaultRow, press('d')},
	} {
		t.Run(name, func(t *testing.T) {
			p := listed(t, &sdktest.MockService{}, "default", 1)
			tc.given(p)

			if cmd := p.stack.Update(tc.key); cmd != nil || p.stack.Depth() != 1 {
				t.Errorf("command = %t, %d frames; want the key ignored", cmd != nil, p.stack.Depth())
			}
		})
	}
}

func TestUpdate_GivenSwitchSuccess_WithPopBack_ShouldEmitContextSwitchRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.Chdir = "modules/vpc"
	p.Init(h.Deps)
	p.status = sdk.StatusLoading
	p.workspaces = []string{"default", "staging"}
	p.current = "default"

	_, cmd := p.Update(WorkspaceSwitchMsg{Name: "staging", PopBack: true})
	if cmd == nil {
		t.Fatal("successful switch should emit context switch request")
	}
	msg := cmd()
	req, ok := msg.(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want ContextSwitchRequestMsg", msg)
	}
	if req.Chdir != "modules/vpc" {
		t.Errorf("request Chdir = %q, want %q", req.Chdir, "modules/vpc")
	}
	if req.Workspace != "staging" {
		t.Errorf("request Workspace = %q, want %q", req.Workspace, "staging")
	}
	if req.Closes != "workspace" {
		t.Errorf("request Closes = %q, want %q", req.Closes, "workspace")
	}
}

func TestUpdate_GivenCreateSuccess_BatchContainsContextSwitchRequestMsg(t *testing.T) {
	svc := mockSvc([]string{"default", "new-ws"}, "new-ws")
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.Chdir = "modules/vpc"
	p.Init(h.Deps)
	p.status = sdk.StatusLoading

	got, cmd := p.Update(WorkspaceCreateMsg{Name: "new-ws", Err: nil})
	if cmd == nil {
		t.Fatal("expected batch command")
	}
	if got != p {
		t.Errorf("Update() = %v, want the plugin itself", got)
	}
	if p.current != "new-ws" || p.status != sdk.StatusLoading {
		t.Errorf("current = %q, status = %v; want new-ws and the list loading", p.current, p.status)
	}

	// tea.Batch returns a BatchMsg containing sub-commands.
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("expected tea.BatchMsg, got %T", msg)
	}

	// Execute each sub-command to find the ContextSwitchRequestMsg
	foundReq := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		subMsg := subCmd()
		if req, ok := subMsg.(sdk.ContextSwitchRequestMsg); ok {
			foundReq = true
			if req.Workspace != "new-ws" {
				t.Errorf("request Workspace = %q, want %q", req.Workspace, "new-ws")
			}
			if req.Closes != "workspace" {
				t.Errorf("request Closes = %q, want %q", req.Closes, "workspace")
			}
		}
	}
	if !foundReq {
		t.Error("batch should contain ContextSwitchRequestMsg")
	}
}

func TestDeleteWorkspace_GivenServiceSuccess_ShouldRefresh(t *testing.T) {
	svc := mockSvc([]string{"default"}, "default")
	p := New(svc).(*Plugin)
	p.Svc = svc
	p.status = sdk.StatusLoading
	p.workspaces = []string{"default", "temp"}
	p.current = "default"

	result, cmd := p.Update(WorkspaceDeleteMsg{Err: nil})
	updated := result.(*Plugin)
	if updated.status != sdk.StatusLoading {
		t.Errorf("status = %v, want Loading (refreshing)", updated.status)
	}
	if cmd == nil {
		t.Fatal("should return refresh command")
	}
}

func TestUpdate_GivenSelectSuccess_ShouldKeepTheListAndEmitContextSwitchRequest(t *testing.T) {
	svc := mockSvc([]string{"default", "staging"}, "staging")
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Ctx.Chdir = "modules/vpc"
	p.Init(h.Deps)
	p.status = sdk.StatusLoading
	p.changing = true
	p.workspaces = []string{"default", "staging"}
	p.current = "default"
	p.selected = 1

	_, cmd := p.Update(WorkspaceSwitchMsg{Name: "staging", PopBack: false})

	if p.status != sdk.StatusDone || !p.Busy() {
		t.Errorf("status = %v, Busy() = %t; want Done and busy until the Context follows", p.status, p.Busy())
	}
	if cmd == nil {
		t.Fatal("successful select should emit context switch request")
	}
	req, ok := cmd().(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want ContextSwitchRequestMsg alone", cmd())
	}
	if req.Chdir != "modules/vpc" || req.Workspace != "staging" || req.Closes != "" {
		t.Errorf("request = %+v, want modules/vpc, staging and no picker to close", req)
	}

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Chdir: "modules/vpc", Workspace: "staging"}})

	if p.Busy() {
		t.Error("still busy once the Context followed")
	}
	if p.status != sdk.StatusDone || len(p.workspaces) != 2 || p.selected != 1 || p.current != "staging" {
		t.Errorf("status = %v, workspaces = %v, selected = %d, current = %q; want the list kept",
			p.status, p.workspaces, p.selected, p.current)
	}

	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Chdir: "next", Workspace: "default"}})

	if p.status != sdk.StatusIdle || p.workspaces != nil {
		t.Errorf("status = %v, workspaces = %v; want the next switch to reset the list", p.status, p.workspaces)
	}
}

func TestFrame_CtrlR_ShouldLoadTheListAgain(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusDone, sdk.StatusError} {
		p := listed(t, &sdktest.MockService{}, "default", 0)
		p.status = status

		if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR}); cmd == nil || p.status != sdk.StatusLoading {
			t.Errorf("from %v: command = %t, status = %v; want Loading", status, cmd != nil, p.status)
		}
	}
}

func TestFrame_GivenConfirmFrame_WhenEnterThenY_ShouldDeleteOnceOnY(t *testing.T) {
	var deleted []string
	svc := &sdktest.MockService{WorkspaceDeleteFn: func(_ context.Context, name string, _ sdk.WorkspaceDeleteOptions) error {
		deleted = append(deleted, name)
		return nil
	}}
	p := listed(t, svc, "default", 2)

	p.stack.Update(press('d'))
	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || p.stack.Peek().ID() != "confirm" {
		t.Fatalf("after enter: command = %t, top = %q, want the confirm frame", cmd != nil, p.stack.Peek().ID())
	}
	cmd := p.stack.Update(press('y'))

	if p.stack.Depth() != 1 || p.status != sdk.StatusLoading || p.loadingMsg != "Deleting temp..." {
		t.Errorf("after y: %d frames, status = %v, loadingMsg = %q", p.stack.Depth(), p.status, p.loadingMsg)
	}
	if got := cmd().(tea.BatchMsg)[0]().(WorkspaceDeleteMsg); got.Err != nil || !slices.Equal(deleted, []string{"temp"}) {
		t.Errorf("deleted %q with error %v, want temp once", deleted, got.Err)
	}
}

func TestFrame_GivenConfirmFrame_NKey_ShouldCancelDelete(t *testing.T) {
	p := listed(t, &sdktest.MockService{}, "default", 2)

	p.stack.Update(press('d'))
	p.stack.Update(press('n'))

	if p.stack.Depth() != 1 || p.status != sdk.StatusDone {
		t.Errorf("%d frames, status = %v; want the list", p.stack.Depth(), p.status)
	}
}

func TestFrame_NKey_ShouldAskForANameAndCreateOnlyAValidOne(t *testing.T) {
	p := listed(t, &sdktest.MockService{}, "default", 0)

	request := p.stack.Update(press('n'))().(sdk.RequestInputMsg).Request

	if request.Prompt != "New workspace:" {
		t.Errorf("prompt = %q, want %q", request.Prompt, "New workspace:")
	}
	for _, name := range []string{"", "has space"} {
		if cmd := request.Callback(name); cmd != nil || p.status != sdk.StatusDone {
			t.Errorf("name %q: command = %t, status = %v; want nothing", name, cmd != nil, p.status)
		}
	}
	cmd := request.Callback("feature-x")
	if p.status != sdk.StatusLoading || p.loadingMsg != "Creating feature-x..." {
		t.Errorf("status = %v, loadingMsg = %q; want the creation running", p.status, p.loadingMsg)
	}
	if got := cmd().(tea.BatchMsg)[0]().(WorkspaceCreateMsg); got.Name != "feature-x" || got.Err != nil {
		t.Errorf("message = %+v, want feature-x", got)
	}
}

func TestFrame_GivenAKeyThatLeaves_ShouldEmitDeactivateMsg(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"esc":                      {Type: tea.KeyEsc},
		"enter on the current one": {Type: tea.KeyEnter},
	} {
		p := listed(t, &sdktest.MockService{}, "default", 0)

		if msg := p.stack.Update(key)(); msg != (sdk.DeactivateMsg{}) {
			t.Errorf("%s: message = %#v, want DeactivateMsg", name, msg)
		}
	}
}

func TestFrame_GivenAMoveKey_ShouldMoveTheCursor(t *testing.T) {
	for key, want := range map[string]int{
		"j": 2, "down": 2, "pgdown": 2, "end": 2, "G": 2, "k": 0, "up": 0, "pgup": 0, "home": 0, "g": 0,
	} {
		msg := map[string]tea.KeyMsg{
			"down": {Type: tea.KeyDown}, "pgdown": {Type: tea.KeyPgDown}, "end": {Type: tea.KeyEnd},
			"up": {Type: tea.KeyUp}, "pgup": {Type: tea.KeyPgUp}, "home": {Type: tea.KeyHome},
		}[key]
		if msg.Type == 0 {
			msg = press(rune(key[0]))
		}
		p := listed(t, &sdktest.MockService{}, "default", 1)

		p.stack.Update(msg)

		if p.Selected() != want {
			t.Errorf("after %s: Selected() = %d, want %d", key, p.Selected(), want)
		}
	}
}

func TestFrame_NonKeyMsg_ShouldBeIgnored(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone

	frame := p.stack.Peek()
	type customMsg struct{}
	result, cmd := frame.Update(customMsg{})
	if result != frame {
		t.Error("non-key msg should return same frame")
	}
	if cmd != nil {
		t.Error("non-key msg should return nil cmd")
	}
}

func TestHints_ShouldOfferWhatTheKeysDoNow(t *testing.T) {
	for status, want := range map[sdk.Status]sdk.HintSet{
		sdk.StatusLoading: sdk.HintSetQuit,
		sdk.StatusError:   sdk.HintSetRetry | sdk.HintSetQuit,
		sdk.StatusDone:    sdk.HintSetSelect | sdk.HintSetRefresh | sdk.HintSetQuit,
	} {
		for row, current := range []string{"staging", "default"} {
			p := listed(t, &sdktest.MockService{}, current, row)
			p.status = status

			if got := p.stack.Hints(); !slices.Equal(got, want.Hints()) {
				t.Errorf("status %v, row %d: Hints() = %v, want %v", status, row, got, want.Hints())
			}
		}
	}
}

func TestView_GivenMoreWorkspacesThanFit_ShouldShowTheSelectedOne(t *testing.T) {
	p := listed(t, &sdktest.MockService{}, "default", 0)
	p.workspaces = nil
	for i := range 50 {
		p.workspaces = append(p.workspaces, fmt.Sprintf("ws-%02d", i))
	}
	p.selected = 40

	if view := p.stack.Peek().View(80, 10); !strings.Contains(view, "ws-40") || strings.Contains(view, "ws-00") {
		t.Errorf("View() =\n%s\nwant the rows at ws-40", view)
	}
}

func TestView_GivenNoListYet_ShouldSayItLoads(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	if view := p.View(80, 24); !strings.Contains(view, "Loading workspaces...") {
		t.Errorf("View() = %q, want the list loading", view)
	}
}

func TestView_GivenUnknownStatus_ShouldReturnEmpty(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("unknown status should return empty, got %q", view)
	}
}

func TestIsValidWorkspaceName(t *testing.T) {
	tests := []struct {
		name  string
		valid bool
	}{
		{"default", true},
		{"my-workspace", true},
		{"my_workspace", true},
		{"my.workspace", true},
		{"MyWorkspace123", true},
		{"", false},
		{"has space", false},
		{"has/slash", false},
		{"has@at", false},
		{"has:colon", false},
		{"has!bang", false},
	}
	for _, tt := range tests {
		if got := isValidWorkspaceName(tt.name); got != tt.valid {
			t.Errorf("isValidWorkspaceName(%q) = %v, want %v", tt.name, got, tt.valid)
		}
	}
}

func TestPlugin_WhenCancelWithFn_ShouldCallAndClear(t *testing.T) {
	svc := mockSvc([]string{"default"}, "default")
	p := New(svc).(*Plugin)
	called := false
	p.cancelFn = func() { called = true }
	p.Cancel()
	if !called {
		t.Error("Cancel() should call cancelFn")
	}
	if p.cancelFn != nil {
		t.Error("Cancel() should set cancelFn to nil")
	}
}

func TestUpdate_WhenUnhandledMsg_ShouldReturnSelfAndNil(t *testing.T) {
	svc := mockSvc([]string{"default"}, "default")
	p := New(svc).(*Plugin)

	type customMsg struct{}
	result, cmd := p.Update(customMsg{})
	if cmd != nil {
		t.Error("unhandled msg should return nil cmd")
	}
	if result.(*Plugin) != p {
		t.Error("unhandled msg should return same plugin")
	}
}

func TestUpdate_WhenTimerTickMsgRunning_ShouldReturnTickCmd(t *testing.T) {
	t.Parallel()
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusLoading
	sdktest.LandTick(t, p.timer.Start())

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd == nil {
		t.Error("TimerTickMsg while timer running: cmd = nil, want non-nil")
	}
}

func TestCursorPosition_WhenDoneWithWorkspaces_ShouldReturnOneBasedPositionAndTotal(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.workspaces = []string{"default", "staging", "production"}
	p.selected = 0

	pos, total := p.CursorPosition()
	if pos != 1 || total != 3 {
		t.Errorf("CursorPosition() = (%d, %d), want (1, 3)", pos, total)
	}

	p.selected = 2
	pos, total = p.CursorPosition()
	if pos != 3 || total != 3 {
		t.Errorf("CursorPosition() after move = (%d, %d), want (3, 3)", pos, total)
	}
}

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.workspaces = []string{}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty = (%d, %d), want (0, 0)", pos, total)
	}
}

func TestHandleContextChanged_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusError
	p.workspaces = []string{"old"}
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{Service: svc, WorkingDir: "/x"}})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.status != sdk.StatusIdle || len(p.workspaces) != 0 {
		t.Errorf("state not reset: status=%v workspaces=%v", p.status, p.workspaces)
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
}

func TestFrame_GivenAChangeRunning_WhenAListArrives_ShouldStillIgnoreEveryAction(t *testing.T) {
	for name, list := range map[string]WorkspaceListMsg{
		"list":  {Workspaces: []string{"default", "staging", "dev"}, Current: "default"},
		"error": {Err: errors.New("canceled")},
	} {
		for _, key := range []tea.KeyMsg{
			{Type: tea.KeyEnter}, {Type: tea.KeyCtrlR},
			{Type: tea.KeyRunes, Runes: []rune{'s'}}, {Type: tea.KeyRunes, Runes: []rune{'n'}}, {Type: tea.KeyRunes, Runes: []rune{'d'}},
		} {
			t.Run(name+"/"+key.String(), func(t *testing.T) {
				var change context.Context
				svc := mockSvc([]string{"default", "staging", "dev"}, "default")
				svc.WorkspaceSelectFn = func(ctx context.Context, _ string) error { change = ctx; return nil }
				p := New(svc).(*Plugin)
				p.Init(sdktest.NewDeps(svc).Deps)
				p.Update(WorkspaceListMsg{Workspaces: []string{"default", "staging", "dev"}, Current: "default"})
				p.Move(ui.MoveDown)
				p.SelectCurrent()().(tea.BatchMsg)[0]()
				p.Update(list)
				p.selected = 2

				if cmd := p.Stack().Update(key); cmd != nil {
					t.Error("the key returned a command")
				}

				if change.Err() != nil || !p.Busy() || p.Stack().Depth() != 1 {
					t.Errorf("change = %v, Busy() = %t, %d frames; want the change to go on alone", change.Err(), p.Busy(), p.Stack().Depth())
				}
			})
		}
	}
}

func TestUpdate_GivenANewerChange_WhenAnEarlierOneEnds_ShouldIgnoreItsResult(t *testing.T) {
	for name, fails := range map[string]error{"succeeds": nil, "fails": errors.New("context canceled")} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{
				WorkspaceListFn:   func(context.Context) ([]string, error) { return []string{"default"}, fails },
				WorkspaceSelectFn: func(context.Context, string) error { return fails },
				WorkspaceDeleteFn: func(context.Context, string, sdk.WorkspaceDeleteOptions) error { return fails },
				WorkspaceNewFn:    func(context.Context, string) error { return fails },
			}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			for _, earlier := range []tea.Cmd{
				p.loadWorkspaces(),
				p.selectWorkspace("staging", false),
				p.createWorkspace("staging"),
				p.deleteWorkspace("staging")().(tea.BatchMsg)[0],
			} {
				p.startCreate("feature")

				msg := earlier()
				if _, cmd := p.Update(msg); cmd != nil {
					t.Errorf("%T asked for more", msg)
				}

				if !p.Busy() || p.status != sdk.StatusLoading || p.current != "" {
					t.Errorf("%T: Busy() = %t, status = %v, current = %q; want the newer change running", msg, p.Busy(), p.status, p.current)
				}
			}
		})
	}
}

func TestHints_GivenTheListShownBeforeAChangeEnds_ShouldOfferNoAction(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(WorkspaceListMsg{Workspaces: []string{"default", "staging"}, Current: "default"})
	p.Move(ui.MoveDown)
	p.changing = true

	if hints := p.stack.Hints(); !slices.Equal(hints, sdk.HintSetQuit.Hints()) {
		t.Errorf("Hints() = %v, want only quit", hints)
	}
	if actions := p.workspaceActions(); len(actions) != 0 {
		t.Errorf("workspaceActions() = %v, want none", actions)
	}
}

func TestUpdate_GivenAListLoading_WhenItIsCancelledOrTheContextSwitches_ShouldDropItsResult(t *testing.T) {
	ends := map[string]func(p *Plugin){
		"cancel": (*Plugin).Cancel,
		"context switch": func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{}, Reason: sdk.ContextSwitched})
		},
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			svc.WorkspaceListFn = func(context.Context) ([]string, error) { return []string{"default", "old"}, nil }
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			list := p.Refresh()().(tea.BatchMsg)[0]()

			end(p)
			p.Update(list)

			if p.status != sdk.StatusIdle || len(p.workspaces) != 0 {
				t.Errorf("status = %v, workspaces = %v; want an idle picker that loads on the next entry", p.status, p.workspaces)
			}
		})
	}
}

func TestView_GivenADeleteAsked_ShouldDrawTheQuestionWithItsTarget(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(WorkspaceListMsg{Workspaces: []string{"default", "staging"}, Current: "default"})
	p.Move(ui.MoveDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})

	if view := p.View(80, 20); !strings.Contains(view, `Delete workspace "staging"?`) {
		t.Errorf("View() =\n%s\nwant the question", view)
	}
}

func TestView_GivenADeleteOfANameWithAnInvisibleCharacter_ShouldShowItEscaped(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(WorkspaceListMsg{Workspaces: []string{"default", "sta\u034fging"}, Current: "default"})
	p.Move(ui.MoveDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})

	if view := p.View(80, 20); !strings.Contains(view, `Delete workspace "sta\x{34f}ging"?`) {
		t.Errorf("View() =\n%s\nwant the name escaped", view)
	}
}

func TestChange_GivenSettingsThatDoNotLoad_ShouldRefuseItAndKeepTheList(t *testing.T) {
	for name, change := range map[string]func(*Plugin) tea.Cmd{
		"switch": (*Plugin).SwitchToSelected,
		"select": (*Plugin).SelectCurrent,
		"create": func(p *Plugin) tea.Cmd { return p.startCreate("new") },
	} {
		t.Run(name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			h := sdktest.NewDeps(svc)
			h.SettingsError = errors.New("tfui.hcl:2: broken")
			p.Init(h.Deps)
			p.Update(WorkspaceListMsg{Workspaces: []string{"default", "prod"}, Current: "default"})
			p.selected = 1

			msg := change(p)()

			if got, ok := msg.(sdk.ActionRefusedMsg); !ok || got.Reason != "tfui.hcl:2: broken" {
				t.Errorf("message = %#v, want the refusal", msg)
			}
			if p.Busy() || p.status != sdk.StatusDone {
				t.Errorf("busy %t, status %v, want the list as it was", p.Busy(), p.status)
			}
		})
	}
}

func TestChange_GivenATerraformError_ShouldFollowOnlyWhenTheWorkspaceChanged(t *testing.T) {
	failure := errors.New("interrupted")
	for _, tc := range []struct {
		name, target, selected string
		showErr                error
		wantErr                bool
	}{
		{name: "changed in spite of it", target: "prod", selected: "prod"},
		{name: "not changed", target: "prod", selected: "default", wantErr: true},
		{name: "unknown", target: "prod", selected: "prod", showErr: failure, wantErr: true},
		{name: "already there", target: "default", selected: "default", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &sdktest.MockService{
				WorkspaceFn:       func(context.Context) (string, error) { return tc.selected, tc.showErr },
				WorkspaceSelectFn: func(context.Context, string) error { return failure },
				WorkspaceNewFn:    func(context.Context, string) error { return failure },
			}
			p := New(svc).(*Plugin)
			p.current = "default"

			selected := p.selectWorkspace(tc.target, true)().(WorkspaceSwitchMsg)
			created := p.createWorkspace(tc.target)().(WorkspaceCreateMsg)

			if (selected.Err != nil) != tc.wantErr || (created.Err != nil) != tc.wantErr {
				t.Errorf("select error %v, create error %v, want errors: %t", selected.Err, created.Err, tc.wantErr)
			}
		})
	}
}
