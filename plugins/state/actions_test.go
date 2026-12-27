package state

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
)

func newTestPluginWithHarness(resources []sdk.Resource) (*Plugin, *sdktest.PluginDepsHarness) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	return p, h
}

func newTrackingPlugin(svc *sdktest.MockService, resources []sdk.Resource) (*Plugin, *sdktest.PluginDepsHarness) {
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	return p, h
}

func TestRequestMove_WhenCalledWithAddress_ShouldProduceTextInputThenConfirm(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, nil)

	t.Run("ShouldReturnRequestInputMsg", func(t *testing.T) {
		cmd := p.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg, ok := msg.(sdk.RequestInputMsg)
		if !ok {
			t.Fatalf("expected sdk.RequestInputMsg, got %T", msg)
		}
		if reqMsg.Request.Mode != sdk.InputRequestText {
			t.Errorf("expected InputRequestText, got %d", reqMsg.Request.Mode)
		}
		if reqMsg.Request.Prompt != "Move to:" {
			t.Errorf("expected prompt 'Move to:', got %q", reqMsg.Request.Prompt)
		}
		if reqMsg.Request.Default != "aws_instance.web" {
			t.Errorf("expected default 'aws_instance.web', got %q", reqMsg.Request.Default)
		}
	})

	t.Run("ShouldReturnNilWhenDestIsEmpty", func(t *testing.T) {
		cmd := p.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		result := reqMsg.Request.Callback("")
		if result != nil {
			t.Error("expected nil cmd for empty destination")
		}
	})

	t.Run("ShouldReturnNilWhenDestSameAsSource", func(t *testing.T) {
		cmd := p.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		result := reqMsg.Request.Callback("aws_instance.web")
		if result != nil {
			t.Error("expected nil cmd when dest equals source")
		}
	})

	t.Run("ShouldProduceConfirmAfterTextInput", func(t *testing.T) {
		cmd := p.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		nextCmd := reqMsg.Request.Callback("aws_instance.new_name")
		if nextCmd == nil {
			t.Fatal("expected non-nil cmd after providing destination")
		}
		nextMsg := nextCmd()
		confirmMsg, ok := nextMsg.(sdk.RequestInputMsg)
		if !ok {
			t.Fatalf("expected sdk.RequestInputMsg for confirm, got %T", nextMsg)
		}
		if confirmMsg.Request.Mode != sdk.InputRequestBool {
			t.Errorf("expected InputRequestBool, got %d", confirmMsg.Request.Mode)
		}
	})

	t.Run("ShouldExecuteMoveOnConfirmation", func(t *testing.T) {
		svc2 := &sdktest.MockService{}
		p2, _ := newTrackingPlugin(svc2, nil)
		cmd := p2.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		nextCmd := reqMsg.Request.Callback("aws_instance.new_name")
		nextMsg := nextCmd()
		confirmMsg := nextMsg.(sdk.RequestInputMsg)
		execCmd := confirmMsg.Request.Callback("y")
		if execCmd == nil {
			t.Fatal("expected non-nil cmd after confirmation")
		}
		result := firstResult(execCmd)
		if _, ok := result.(StateMovedMsg); !ok {
			t.Fatalf("expected StateMovedMsg, got %T", result)
		}
		moved := result.(StateMovedMsg)
		if moved.Source != "aws_instance.web" {
			t.Errorf("expected source 'aws_instance.web', got %q", moved.Source)
		}
		if len(svc2.StateMoveCalls) == 0 || svc2.StateMoveCalls[0][0] != "aws_instance.web" || svc2.StateMoveCalls[0][1] != "aws_instance.new_name" {
			t.Errorf("service.StateMove not called correctly: %v", svc2.StateMoveCalls)
		}
	})

	t.Run("ShouldReturnErrorOnMoveFailure", func(t *testing.T) {
		svc2 := &sdktest.MockService{StateMoveFn: func(_ context.Context, _, _ string) error { return errors.New("move failed") }}
		p2, _ := newTrackingPlugin(svc2, nil)
		cmd := p2.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		nextCmd := reqMsg.Request.Callback("aws_instance.new_name")
		nextMsg := nextCmd()
		confirmMsg := nextMsg.(sdk.RequestInputMsg)
		execCmd := confirmMsg.Request.Callback("y")
		result := firstResult(execCmd)
		listMsg, ok := result.(StateListMsg)
		if !ok {
			t.Fatalf("expected StateListMsg on error, got %T", result)
		}
		if listMsg.Err == nil {
			t.Error("expected non-nil error in StateListMsg")
		}
	})

	t.Run("ShouldReturnNilOnDecline", func(t *testing.T) {
		cmd := p.requestMove("aws_instance.web", false)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		nextCmd := reqMsg.Request.Callback("aws_instance.new_name")
		nextMsg := nextCmd()
		confirmMsg := nextMsg.(sdk.RequestInputMsg)
		result := confirmMsg.Request.Callback("n")
		if result != nil {
			t.Error("expected nil cmd on decline")
		}
	})
}

func TestBatchDelete_WhenCalledWithMultipleAddresses_ShouldConfirmThenDeleteAll(t *testing.T) {
	addresses := []string{"aws_instance.a", "aws_instance.b", "aws_instance.c"}

	t.Run("ShouldDeleteAllOnConfirmation", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTrackingPlugin(svc, nil)
		cmd := p.batchDelete(addresses, nil, nil)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		execCmd := reqMsg.Request.Callback("y")
		result := firstResult(execCmd)
		deleted, ok := result.(StateDeletedMsg)
		if !ok {
			t.Fatalf("expected StateDeletedMsg, got %T", result)
		}
		if deleted.Address != "3 resources" {
			t.Errorf("expected '3 resources', got %q", deleted.Address)
		}
		if len(svc.StateRmCalls) != 3 {
			t.Errorf("expected 3 stateRm calls, got %d", len(svc.StateRmCalls))
		}
	})

	t.Run("ShouldStopOnFirstError", func(t *testing.T) {
		svc := &sdktest.MockService{StateRmFn: func(_ context.Context, _ string) error { return errors.New("rm failed") }}
		p, _ := newTrackingPlugin(svc, nil)
		cmd := p.batchDelete(addresses, nil, nil)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		execCmd := reqMsg.Request.Callback("y")
		result := firstResult(execCmd)
		listMsg, ok := result.(StateListMsg)
		if !ok {
			t.Fatalf("expected StateListMsg on error, got %T", result)
		}
		if listMsg.Err == nil {
			t.Error("expected non-nil error")
		}
	})

	t.Run("ShouldListTheAddressesInThePrompt", func(t *testing.T) {
		p, _ := newTrackingPlugin(&sdktest.MockService{}, nil)
		reqMsg := p.batchDelete(addresses, nil, nil)().(sdk.RequestInputMsg)
		want := "Remove 3 resources from state?\n  aws_instance.a\n  aws_instance.b\n  aws_instance.c (y/n)"
		if reqMsg.Request.Prompt != want {
			t.Errorf("prompt = %q, want %q", reqMsg.Request.Prompt, want)
		}
	})

	t.Run("ShouldReturnNilOnDecline", func(t *testing.T) {
		svc := &sdktest.MockService{}
		p, _ := newTrackingPlugin(svc, nil)
		cmd := p.batchDelete(addresses, nil, nil)
		msg := cmd()
		reqMsg := msg.(sdk.RequestInputMsg)
		result := reqMsg.Request.Callback("n")
		if result != nil {
			t.Error("expected nil cmd on decline")
		}
	})
}

func TestActionTargets_WhenPinsExist_ShouldReturnPinnedAddresses(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
		{Address: "aws_instance.c", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, resources)

	t.Run("ShouldReturnCursorWhenNoPins", func(t *testing.T) {
		targets, _ := p.actionTargets()
		if len(targets) != 1 || targets[0] != "aws_instance.a" {
			t.Errorf("expected [aws_instance.a], got %v", targets)
		}
	})

	t.Run("ShouldReturnPinnedWhenPinsExist", func(t *testing.T) {
		h.Ctx.Pins = []string{"aws_instance.b", "aws_instance.c"}
		targets, _ := p.actionTargets()
		if len(targets) != 2 {
			t.Errorf("expected 2 pinned targets, got %d", len(targets))
		}
	})

	t.Run("ShouldReturnNilWhenNoSelectionAndNoPins", func(t *testing.T) {
		svc2 := &sdktest.MockService{}
		p2, _ := newTrackingPlugin(svc2, []sdk.Resource{})
		targets, _ := p2.actionTargets()
		if targets != nil {
			t.Errorf("expected nil targets for empty list, got %v", targets)
		}
	})
}

func TestBuildActionFrame_WhenSingleTarget_ShouldHaveAllActionsEnabled(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, resources)

	t.Run("ShouldUseAddressAsTitle", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		if frame.ID() != "actions" {
			t.Errorf("expected frame ID 'actions', got %q", frame.ID())
		}
	})

	t.Run("ShouldHaveMoveEnabled", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		hints := frame.Hints()
		found := false
		for _, h := range hints {
			if h.Key == "m" {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected 'm' (move) in hints for single target")
		}
	})

	t.Run("ShouldHaveImportEnabled", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		hints := frame.Hints()
		found := false
		for _, h := range hints {
			if h.Key == "n" {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected 'n' (import) in hints for single target")
		}
	})

	t.Run("ShouldExecuteDeleteHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from delete handler")
		}
	})

	t.Run("ShouldExecuteMoveHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from move handler")
		}
	})

	t.Run("ShouldExecuteTaintHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from taint handler")
		}
	})

	t.Run("ShouldExecuteUntaintHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from untaint handler")
		}
	})

	t.Run("ShouldExecuteImportHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from import handler")
		}
	})

	t.Run("ShouldExecuteEditHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.web", false)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from edit handler")
		}
	})
}

func TestBuildActionFrame_WhenMultiplePinned_ShouldDisableMoveAndImport(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, resources)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}

	t.Run("ShouldUsePinnedCountInTitle", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		view := frame.View(80, 24)
		if view == "" {
			t.Error("expected non-empty view")
		}
	})

	t.Run("ShouldDisableMoveForMultiTarget", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		hints := frame.Hints()
		for _, h := range hints {
			if h.Key == "m" {
				t.Error("'m' (move) should be disabled for multi-target")
			}
		}
	})

	t.Run("ShouldDisableImportForMultiTarget", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		hints := frame.Hints()
		for _, h := range hints {
			if h.Key == "n" {
				t.Error("'n' (import) should be disabled for multi-target")
			}
		}
	})

	t.Run("ShouldKeepTaintEnabledForMultiTarget", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		hints := frame.Hints()
		found := false
		for _, h := range hints {
			if h.Key == "t" {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected 't' (taint) in hints for multi-target")
		}
	})

	t.Run("ShouldExecuteBatchDeleteHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from batch delete handler")
		}
	})

	t.Run("ShouldExecuteBatchTaintHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from batch taint handler")
		}
	})

	t.Run("ShouldExecuteBatchUntaintHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
		if result != nil {
			t.Error("expected frame to pop after action key")
		}
		if cmd == nil {
			t.Error("expected non-nil cmd from batch untaint handler")
		}
	})

	t.Run("ShouldNotExecuteDisabledMoveHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		if result == nil {
			t.Error("expected frame to stay (disabled action should not pop)")
		}
		if cmd != nil {
			t.Error("expected nil cmd for disabled action")
		}
	})

	t.Run("ShouldNotExecuteDisabledImportHandler", func(t *testing.T) {
		frame := p.buildActionFrame("aws_instance.a", true)
		result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if result == nil {
			t.Error("expected frame to stay (disabled action should not pop)")
		}
		if cmd != nil {
			t.Error("expected nil cmd for disabled action")
		}
	})
}

func TestListFrame_WhenActionKeyPressed_ShouldPushActionFrame(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p, h := newTestPluginWithHarness(resources)

	t.Run("ShouldPushActionFrameOnBang", func(t *testing.T) {
		h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
		f := &listFrame{plugin: p}
		f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
		if p.stack.Peek().ID() != "actions" {
			t.Errorf("expected 'actions' frame on stack, got %q", p.stack.Peek().ID())
		}
		p.stack.Pop()
	})

	t.Run("ShouldReturnMoveCmdOnM", func(t *testing.T) {
		f := &listFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'm' key")
		}
	})

	t.Run("ShouldReturnTaintCmdOnT", func(t *testing.T) {
		f := &listFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 't' key")
		}
	})

	t.Run("ShouldReturnUntaintCmdOnShiftT", func(t *testing.T) {
		f := &listFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'T' key")
		}
	})

	t.Run("ShouldReturnImportCmdOnN", func(t *testing.T) {
		f := &listFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'n' key")
		}
	})

	t.Run("ShouldDoNothingWhenNoResourceSelected", func(t *testing.T) {
		emptyP := newTestPlugin([]sdk.Resource{})
		f := &listFrame{plugin: emptyP}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		if cmd != nil {
			t.Error("expected nil cmd when no resource selected")
		}
	})

	t.Run("ShouldPushActionFrameOnBang_WithPinnedOnBranchNode", func(t *testing.T) {
		treeResources := []sdk.Resource{
			{Address: "module.a.aws_instance.one", Type: "aws_instance"},
			{Address: "module.a.aws_instance.two", Type: "aws_instance"},
		}
		tp, th := newTestPluginWithHarness(treeResources)
		tp.Update(keyMsg("ctrl+t"))
		// Pin a resource
		th.Ctx.Pins = []string{"module.a.aws_instance.one"}
		// Cursor is on branch node "module.a" — SelectedResource() returns empty
		f := &listFrame{plugin: tp}
		f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
		if tp.stack.Peek().ID() != "actions" {
			t.Errorf("expected 'actions' frame on stack when pinned targets exist, got %q", tp.stack.Peek().ID())
		}
		tp.stack.Pop()
	})
}

func TestDetailFrame_WhenActionKeyPressed_ShouldTriggerAction(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p, _ := newTestPluginWithHarness(resources)
	showDetail(p)
	p.detail.Open("aws_instance.web", `{"id": "i-123"}`)

	t.Run("ShouldReturnMoveCmdOnM", func(t *testing.T) {
		f := &detailFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'm' in detail")
		}
	})

	t.Run("ShouldReturnTaintCmdOnT", func(t *testing.T) {
		f := &detailFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 't' in detail")
		}
	})

	t.Run("ShouldReturnUntaintCmdOnShiftT", func(t *testing.T) {
		f := &detailFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'T' in detail")
		}
	})

	t.Run("ShouldReturnImportCmdOnN", func(t *testing.T) {
		f := &detailFrame{plugin: p}
		_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if cmd == nil {
			t.Error("expected non-nil cmd for 'n' in detail")
		}
	})
}

func TestUpdate_WhenStateMovedMsg_ShouldTriggerRefresh(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{}, nil
	}}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	_, cmd := p.Update(StateMovedMsg{Source: "a"})
	if cmd == nil {
		t.Error("expected non-nil cmd (refresh) after StateMovedMsg")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("expected sdk.StatusLoading after refresh, got %v", p.status)
	}
}

func TestRequestEdit_GivenSeveralAddresses_ShouldProduceEditRequestMsgWithAll(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, nil)

	addresses := []string{"aws_instance.a", "aws_instance.b", "aws_instance.c"}
	cmd := p.requestEdit(addresses...)
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	editMsg, ok := msg.(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("expected EditRequestMsg, got %T", msg)
	}
	if len(editMsg.Addresses) != 3 {
		t.Errorf("expected 3 addresses, got %d", len(editMsg.Addresses))
	}
	if editMsg.Addresses[0] != "aws_instance.a" {
		t.Errorf("expected first address 'aws_instance.a', got %q", editMsg.Addresses[0])
	}
}

func TestBuildActionFrame_EditHandler_MultiTarget(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, resources)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}

	frame := p.buildActionFrame("aws_instance.a", true)
	result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if result != nil {
		t.Error("expected frame to pop after 'e'")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd from multi-target edit handler")
	}
	msg := cmd()
	editMsg, ok := msg.(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("expected EditRequestMsg, got %T", msg)
	}
	if len(editMsg.Addresses) != 2 {
		t.Errorf("expected 2 addresses in multi-target edit, got %d", len(editMsg.Addresses))
	}
}

func TestBuildActionFrame_WhenMultiTarget_ShouldDisableMoveAndImport(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}, {Address: "b"}})
	h.Ctx.Pins = []string{"a", "b"}

	frame := p.buildActionFrame("a", true)
	if frame == nil {
		t.Fatal("buildActionFrame returned nil")
	}
}

func TestBuildActionFrame_WhenSingleTarget_ShouldEnableAllActions(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	frame := p.buildActionFrame("a", false)
	if frame == nil {
		t.Fatal("buildActionFrame returned nil")
	}
}

func TestBuildActionFrame_WhenMultiTargetEditHandler_ShouldEditMultiple(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}, {Address: "b"}})
	h.Ctx.Pins = []string{"a", "b"}

	frame := p.buildActionFrame("a", true)
	if frame == nil {
		t.Fatal("buildActionFrame returned nil")
	}

	// Push the frame and trigger the 'e' action (edit)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for edit action in multi-target mode")
	}
}

func TestBuildActionFrame_WhenMultiTargetDeleteHandler_ShouldBatchDelete(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}, {Address: "b"}})
	h.Ctx.Pins = []string{"a", "b"}

	frame := p.buildActionFrame("a", true)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for delete action in multi-target mode")
	}
}

func TestBuildActionFrame_WhenSingleTargetTaintHandler_ShouldEmitTaintRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	frame := p.buildActionFrame("a", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for taint action")
	}
}

func TestBuildActionFrame_WhenSingleTargetUntaintHandler_ShouldEmitUntaintRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	frame := p.buildActionFrame("a", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for untaint action")
	}
}

func TestBuildActionFrame_WhenSingleTargetImportHandler_ShouldEmitImportRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	frame := p.buildActionFrame("a", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for import action")
	}
}

func TestBuildActionFrame_WhenSingleTargetMoveHandler_ShouldEmitMoveRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}})

	frame := p.buildActionFrame("a", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for move action")
	}
}

func TestBuildActionFrame_WhenSingleTargetTaintHandlerExecuted_ShouldProduceTaintMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_instance.web"}})

	frame := p.buildActionFrame("aws_instance.web", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for taint action")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil for taint action")
	}
}

func TestBuildActionFrame_WhenSingleTargetUntaintHandlerExecuted_ShouldProduceUntaintMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_instance.web"}})

	frame := p.buildActionFrame("aws_instance.web", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for untaint action")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil for untaint action")
	}
}

func TestBuildActionFrame_WhenSingleTargetImportHandlerExecuted_ShouldProduceImportMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_instance.web"}})

	frame := p.buildActionFrame("aws_instance.web", false)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for import action")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil for import action")
	}
}

func TestBuildActionFrame_WhenMultiTargetTaintHandlerExecuted_ShouldProduceTaintMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}, {Address: "b"}})
	h.Ctx.Pins = []string{"a", "b"}

	frame := p.buildActionFrame("a", true)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for multi-target taint action")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil for multi-target taint action")
	}
}

func TestBuildActionFrame_WhenMultiTargetUntaintHandlerExecuted_ShouldProduceUntaintMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "a"}, {Address: "b"}})
	h.Ctx.Pins = []string{"a", "b"}

	frame := p.buildActionFrame("a", true)
	p.stack.Push(frame)
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for multi-target untaint action")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil for multi-target untaint action")
	}
}

func TestStatePalette_GivenPins_ShouldConfirmExactlyWhatDeletePasses(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web[0]"}, {Address: "aws_instance.web[1]"}, {Address: "aws_instance.db"}}
	for _, tc := range []struct {
		name   string
		pins   sdk.Pins
		prompt string
		passed []string
	}{
		{
			"pin without its instance key", sdk.Pins{"aws_instance.web"},
			"Remove 2 resources from state?\n  aws_instance.web[0]\n  aws_instance.web[1]",
			[]string{"aws_instance.web[0]", "aws_instance.web[1]"},
		},
		{"one resource", sdk.Pins{"aws_instance.db"}, "Remove aws_instance.db from state?", []string{"aws_instance.db"}},
		{
			"unlisted instance", sdk.Pins{"aws_instance.gone[0]", "aws_instance.db"},
			"Remove 2 resources from state?\n  aws_instance.gone[0]\n  aws_instance.db",
			[]string{"aws_instance.db", "aws_instance.gone[0]"},
		},
		{
			"unlisted whole resource", sdk.Pins{"aws_instance.gone", "aws_instance.db"},
			"Not removed, matches no listed resource: aws_instance.gone\nRemove aws_instance.db from state?",
			[]string{"aws_instance.db"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var passed []string
			svc := &sdktest.MockService{StateRmFn: func(_ context.Context, address string) error {
				passed = append(passed, address)
				return nil
			}}
			p, h := newTrackingPlugin(svc, resources)
			h.Ctx.Pins = tc.pins
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

			req := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})().(sdk.RequestInputMsg)
			if req.Request.Prompt != tc.prompt+" (y/n)" {
				t.Errorf("prompt = %q, want %q and (y/n)", req.Request.Prompt, tc.prompt)
			}
			firstResult(req.Request.Callback("y"))

			if !slices.Equal(passed, tc.passed) {
				t.Errorf("passed to state rm = %q, want %q", passed, tc.passed)
			}
		})
	}
}

func TestStatePalette_GivenAnUnlistedInstanceOfAPinnedResource_ShouldLeaveItOut(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_x.web"}, {Address: "aws_x.web[0]"}})
	h.Ctx.Pins = sdk.Pins{"aws_x.web", "aws_x.web[7]"}

	req := pressBatch(p, 'd').(sdk.RequestInputMsg)

	if want := "Remove 2 resources from state?\n  aws_x.web\n  aws_x.web[0] (y/n)"; req.Request.Prompt != want {
		t.Errorf("prompt = %q, want %q", req.Request.Prompt, want)
	}
}

func TestDetailFrame_GivenMoreInstancesThanItsQuestionNames_ShouldSayToDeleteFromTheList(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_x.web"}}
	for i := range 30 {
		resources = append(resources, sdk.Resource{Address: fmt.Sprintf("aws_x.web[%d]", i)})
	}
	p, _ := newTestPluginWithHarness(resources)
	showDetail(p)
	p.detail.Open("aws_x.web", "")

	refused, ok := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})().(sdk.ActionRefusedMsg)

	if want := "Press Esc and delete from the list"; !ok || !strings.HasSuffix(refused.Reason, want) {
		t.Errorf("refusal = %q, want it to end with %q", refused.Reason, want)
	}
}

func TestStatePalette_GivenOnlyAnUnlistedWholeResource_ShouldRemoveNothingAndSaySo(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_instance.db"}})
	h.Ctx.Pins = sdk.Pins{"aws_instance.gone"}
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	msg := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})()

	want := sdk.ActionRefusedMsg{Reason: "Nothing removed: aws_instance.gone matches no listed resource"}
	if msg != want {
		t.Errorf("delete answered %#v, want %#v", msg, want)
	}
}

func TestRemovesOneAtMost(t *testing.T) {
	for address, want := range map[string]bool{
		"aws_instance.web[0]":                 true,
		`aws_instance.web["a b#/]"]`:          true,
		`aws_instance.web["say \"hi\""]`:      true,
		"data.aws_ami.x[1]":                   true,
		`module.a["k"].module.b.aws_x.web[2]`: true,
		"aws_instance.web":                    false,
		"aws_instance . web[0]":               false,
		"aws_instance.web #[0]":               false,
		"aws_instance.web//[0]":               false,
		"aws_instance.web/**/[0]":             false,
		"module.app[0]":                       false,
		"module.a.module.b[0]":                false,
		`module.app["k"].aws_instance.web`:    false,
	} {
		if got := removesOneAtMost(address); got != want {
			t.Errorf("removesOneAtMost(%q) = %v, want %v", address, got, want)
		}
	}
}

func TestRequestMove_GivenPinnedTargets_WhenThePinsChange_ShouldCloseTheConfirmation(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, nil)
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
	prompt := p.requestMove("aws_instance.web", true)().(sdk.RequestInputMsg)
	confirm := prompt.Request.Callback("aws_instance.new")().(sdk.RequestInputMsg).Request

	h.Ctx = h.Ctx.WithPins(nil)

	if _, closed := confirm.Reword(); closed != "the pinned resources are different now" {
		t.Errorf("closed = %q, want the changed pins", closed)
	}
}

func TestRequestDelete_GivenAnAddressWithInstances_ShouldAskAboutEachOrRefuse(t *testing.T) {
	const web = "aws_x.web"
	resources := []sdk.Resource{{Address: web}, {Address: web + "[0]"}, {Address: web + "2[0]"}}
	for _, tc := range []struct {
		name   string
		screen sdk.Screen
		want   string
	}{
		{"fits", sdk.DefaultScreen, "Remove 2 resources from state?\n  aws_x.web\n  aws_x.web[0] (y/n)"},
		{"too small", sdk.Screen{Width: 80, Height: 5}, "Nothing removed: the terminal is too small for the confirmation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTrackingPlugin(&sdktest.MockService{}, resources)
			p.Screen = func() sdk.Screen { return tc.screen }

			var got string
			switch msg := p.requestDelete(web)().(type) {
			case sdk.RequestInputMsg:
				got = msg.Request.Prompt
			case sdk.ActionRefusedMsg:
				got = msg.Reason
			}

			if got != tc.want {
				t.Errorf("answer = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStatePaletteDelete_GivenAnInstanceAnEarlierAddressRemoves_ShouldPassTheAddressOnly(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_x.web"}, {Address: "aws_x.web[0]"}, {Address: "aws_x.db"}})
	h.Ctx.Pins = sdk.Pins{"aws_x.web", "aws_x.db"}

	result := firstResult(pressBatch(p, 'd').(sdk.RequestInputMsg).Request.Callback("y"))

	if deleted, ok := result.(StateDeletedMsg); !ok || deleted.Address != "3 resources" {
		t.Errorf("result = %+v, want 3 resources deleted", result)
	}
	if want := []string{"aws_x.web", "aws_x.db"}; !slices.Equal(svc.StateRmCalls, want) {
		t.Errorf("passed to terraform = %q, want %q", svc.StateRmCalls, want)
	}
}

func TestStatePaletteMove_GivenASinglePin_ShouldAskOnlyWhenItSelectsAListedResource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		listed  string
		pin     string
		refusal string
		source  string
	}{
		{
			"unlisted resource", "aws_instance.db", "aws_instance.gone",
			"Nothing moved: aws_instance.gone matches no listed resource", "",
		},
		{
			"unlisted instance", "aws_instance.db", "aws_instance.gone[0]",
			"Nothing moved: aws_instance.gone[0] matches no listed resource", "",
		},
		{"pin without its instance key", "aws_instance.web[0]", "aws_instance.web", "", "aws_instance.web[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: tc.listed}})
			h.Ctx.Pins = sdk.Pins{tc.pin}

			var refusal, source string
			switch msg := pressBatch(p, 'm').(type) {
			case sdk.ActionRefusedMsg:
				refusal = msg.Reason
			case sdk.RequestInputMsg:
				if msg.Request.Prompt == "Move to:" {
					source = msg.Request.Default
				}
			}

			if refusal != tc.refusal || source != tc.source {
				t.Errorf("refusal = %q, source = %q; want %q and %q", refusal, source, tc.refusal, tc.source)
			}
		})
	}
}

func TestStateImport_WhenTheAddressComesFromThePins_ShouldMarkTheRequestAsBatch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		press func(p *Plugin) tea.Msg
		want  sdk.ImportRequestMsg
	}{
		{
			"palette", func(p *Plugin) tea.Msg { return pressBatch(p, 'n') },
			sdk.ImportRequestMsg{Address: "aws_instance.web", Batch: true},
		},
		{
			"row", func(p *Plugin) tea.Msg {
				_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
				return cmd()
			},
			sdk.ImportRequestMsg{Address: "aws_instance.web"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_instance.web"}})
			h.Ctx.Pins = sdk.Pins{"aws_instance.web"}

			if got := tc.press(p); got != tc.want {
				t.Errorf("request = %+v, want %+v", got, tc.want)
			}
		})
	}
}
