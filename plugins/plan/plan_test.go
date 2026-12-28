package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

func TestNew(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	if p.ID() != "plan" {
		t.Errorf("ID() = %q, want %q", p.ID(), "plan")
	}
	if p.Name() != "Plan" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Plan")
	}
	if p.Description() != "Review terraform plan changes" {
		t.Errorf("Description() = %q, want %q", p.Description(), "Review terraform plan changes")
	}
	if p.Ready() {
		t.Error("Ready() = true before data loads, want false")
	}
}

func TestCountable(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	var c sdk.Countable = p
	filtered, total := c.Count()
	if filtered != 0 || total != 0 {
		t.Errorf("Count() = (%d, %d), want (0, 0) when no summary", filtered, total)
	}

	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}, {Resource: sdk.Resource{Address: "b"}}},
	}
	p.list.SetItems(p.summary.Changes, 0)
	filtered, total = c.Count()
	if filtered != 2 || total != 2 {
		t.Errorf("Count() = (%d, %d), want (2, 2)", filtered, total)
	}
}

func TestConfigure(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	if err := p.Configure(map[string]interface{}{"key": "value"}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
}

func TestInit(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{}, ToCreate: 0}, nil
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)

	cmd := p.Init(h.Deps)
	if cmd != nil {
		t.Error("Init() should return nil cmd (no auto-plan)")
	}

	pp := p.(*Plugin)
	if pp.status != sdk.StatusIdle {
		t.Errorf("status = %v, want sdk.StatusIdle", pp.status)
	}
}

func TestActivate(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{}}, nil
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	pp := p.(*Plugin)
	cmd := pp.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() returned nil cmd, want non-nil")
	}
	if pp.status != sdk.StatusLoading {
		t.Errorf("status = %v, want sdk.StatusLoading", pp.status)
	}
}

func TestActivateWhileLoadingRestartsTick(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{}}, nil
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	pp := p.(*Plugin)
	// JSON mode has no streaming WaitForLine Cmd for LandTick to block on
	sdktest.LandTick(t, pp.Activate(Input{JSON: true}))

	// Simulate re-entering the plugin while plan is still loading, after the
	// first tick landed elsewhere and left the timer without one
	cmd := pp.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() while loading returned nil cmd, want tick cmd")
	}
}

func TestActivate_GivenPlanSucceeds_ShouldReturnSummaryInCmd(t *testing.T) {
	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource: sdk.Resource{Address: "aws_instance.web", Type: "aws_instance"},
				Action:   sdk.ActionCreate,
				Risk:     sdk.RiskLow,
			},
		},
		ToCreate: 1,
	}
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return summary, nil
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result PlanResultMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(PlanResultMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain PlanResultMsg")
	}
	if result.Err != nil {
		t.Errorf("PlanResultMsg.Err = %v, want nil", result.Err)
	}
	if result.Summary == nil {
		t.Fatal("PlanResultMsg.Summary = nil, want non-nil")
	}
	if len(result.Summary.Changes) != 1 {
		t.Errorf("len(Summary.Changes) = %d, want 1", len(result.Summary.Changes))
	}
}

func TestActivate_GivenPlanFails_ShouldReturnErrorInCmd(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return nil, errors.New("plan failed")
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	cmd := p.(*Plugin).Activate(Input{})
	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	var result PlanResultMsg
	found := false
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		if r, ok := subCmd().(PlanResultMsg); ok {
			result = r
			found = true
		}
	}
	if !found {
		t.Fatal("batch did not contain PlanResultMsg")
	}
	if result.Err == nil {
		t.Error("PlanResultMsg.Err = nil, want error")
	}
}

func TestUpdatePlanResultSuccess(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusLoading

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.test"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	h.AssessmentEvent = sdk.RiskAssessedEvent{Summary: summary, Assessment: sdk.PolicyAssessment{Status: sdk.AssessmentComplete}}

	result, cmd := p.Update(PlanResultMsg{Summary: summary, Err: nil})
	if cmd == nil {
		t.Fatal("Update(PlanResultMsg) cmd = nil, want batched cmd")
	}

	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want tea.BatchMsg", msg)
	}
	foundPlanCompleted := false
	foundStateRefreshed := false
	var assessed []sdk.RiskAssessedEvent
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		subMsg := subCmd()
		switch evt := subMsg.(type) {
		case sdk.RiskAssessedEvent:
			assessed = append(assessed, evt)
		case sdk.PlanCompletedEvent:
			foundPlanCompleted = true
			if evt.ResourceCount != 1 {
				t.Errorf("event.ResourceCount = %d, want 1", evt.ResourceCount)
			}
			if evt.Summary != summary {
				t.Error("event.Summary does not match")
			}
		case sdk.StateRefreshedEvent:
			foundStateRefreshed = true
		}
	}
	if !foundPlanCompleted {
		t.Error("batched cmd should contain PlanCompletedEvent")
	}
	if !foundStateRefreshed {
		t.Error("batched cmd should contain StateRefreshedEvent")
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.summary == nil {
		t.Error("summary = nil, want non-nil")
	}
	if len(assessed) != 1 {
		t.Fatalf("batched cmd requested %d assessments, want 1", len(assessed))
	}
	updated.HandleRiskAssessed(assessed[0])
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
	if got := updated.Assessment(); got == nil || got.Status != sdk.AssessmentComplete {
		t.Errorf("Assessment() = %+v, want the delivered host assessment", got)
	}
}

func TestUpdatePlanResultError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	result, cmd := p.Update(PlanResultMsg{Summary: nil, Err: errors.New("terraform error")})
	if cmd != nil {
		t.Errorf("Update(PlanResultMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "terraform error" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "terraform error")
	}
}

func TestUpdateKeyMsgNavigation(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
			{Resource: sdk.Resource{Address: "c"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Move down
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if cursorOf(p) != 1 {
		t.Errorf("after j: cursor = %d, want 1", cursorOf(p))
	}

	// Move down again
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if cursorOf(p) != 2 {
		t.Errorf("after j,j: cursor = %d, want 2", cursorOf(p))
	}

	// Move down at boundary (should not go past last)
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if cursorOf(p) != 2 {
		t.Errorf("after j,j,j: cursor = %d, want 2 (boundary)", cursorOf(p))
	}

	// Move up
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if cursorOf(p) != 1 {
		t.Errorf("after k: cursor = %d, want 1", cursorOf(p))
	}

	// Move up to start
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if cursorOf(p) != 0 {
		t.Errorf("after k,k: cursor = %d, want 0", cursorOf(p))
	}

	// Move up at boundary
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if cursorOf(p) != 0 {
		t.Errorf("after k,k,k: cursor = %d, want 0 (boundary)", cursorOf(p))
	}
}

func TestUpdateKeyMsgMoveToEndAndStart(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
			{Resource: sdk.Resource{Address: "c"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// G moves to end
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if cursorOf(p) != 2 {
		t.Errorf("after G: cursor = %d, want 2", cursorOf(p))
	}

	// g moves to start
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if cursorOf(p) != 0 {
		t.Errorf("after g: cursor = %d, want 0", cursorOf(p))
	}
}

func TestUpdateKeyMsgInspect(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Enter opens inspect frame
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("after enter: top frame = %q, want %q", p.stack.Peek().ID(), "inspect")
	}
	if p.detail.Address() != "a" {
		t.Errorf("detail.Address() = %q, want %q", p.detail.Address(), "a")
	}

	// Esc closes inspect
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.stack.Peek().ID() != "list" {
		t.Errorf("after esc: top frame = %q, want %q", p.stack.Peek().ID(), "list")
	}
}

func TestUpdate_GivenAPlanWithoutSummary_WhenTreeToggled_ShouldListNothing(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.old"}}})

	p.Update(PlanResultMsg{})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})

	if change := p.SelectedChange(); change != nil {
		t.Errorf("selected = %q, want no change of the plan before", change.Resource.Address)
	}
}

func TestReset_GivenANarrowedAndPannedList_ShouldShowTheNextPlanFromTheLeft(t *testing.T) {
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a" + wideText}}, {Resource: sdk.Resource{Address: "aws_instance.b"}}}
	for name, reset := range map[string]func(p *Plugin){
		"replan": func(p *Plugin) { p.Refresh() },
		"chdir change": func(p *Plugin) {
			p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/other"}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newPlanPluginWithChanges(changes)
			h.Ctx.Pins = []string{"aws_instance.b"}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRight})
			if name == "chdir change" {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
			}
			pressKeys(p, "/b")

			reset(p)
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})

			if view := ansi.Strip(p.View(80, 20)); p.Filter() != "" || !strings.Contains(view, "[ ]   aws_instance.a") {
				t.Errorf("filter = %q, want none and every row from its start:\n%s", p.Filter(), view)
			}
		})
	}
}

func TestListActions_GivenCursorOnAnOutput_ShouldLeaveOutTheResourceActions(t *testing.T) {
	p := newOutputsPlugin(twoChanges(), "one")
	if view := ansi.Strip(p.View(80, 20)); !strings.Contains(view, "e edit") {
		t.Fatalf("setup: no resource actions on a resource:\n%s", view)
	}

	pressKeys(p, "G")

	view := ansi.Strip(p.View(80, 20))
	for _, chip := range []string{"e edit", "t taint", "T untaint"} {
		if strings.Contains(view, chip) {
			t.Errorf("view offers %q on an output:\n%s", chip, view)
		}
	}
}

func TestListActions_GivenCursorOnATreeRow_ShouldOfferResourceActionsOnlyOnAResource(t *testing.T) {
	tests := []struct {
		name string
		keys string
		kind tree.NodeKind
		want bool
	}{
		{name: "module row", kind: tree.KindBranch},
		{name: "resource", keys: "]j", kind: tree.KindLeaf, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := newPlanPluginWithChanges([]sdk.PlanChange{
				{Resource: sdk.Resource{Address: "module.net.aws_instance.a"}, Action: sdk.ActionCreate},
			})
			pressList(p, tea.KeyCtrlT)
			pressKeys(p, tt.keys)
			if node := p.list.CursorNode(); node == nil || node.Kind != tt.kind {
				t.Fatalf("setup: cursor node = %+v, want kind %v", node, tt.kind)
			}

			view := ansi.Strip(p.View(80, 20))

			for _, chip := range []string{"e edit", "t taint", "T untaint"} {
				if strings.Contains(view, chip) != tt.want {
					t.Errorf("offers %q = %t, want %t:\n%s", chip, !tt.want, tt.want, view)
				}
			}
			for _, chip := range []string{"a apply", "A auto-apply"} {
				if !strings.Contains(view, chip) {
					t.Errorf("view lacks %q:\n%s", chip, view)
				}
			}
		})
	}
}

func TestSlash_GivenAFailedReplan_ShouldNotOpenTheFilterOnTheHiddenRows(t *testing.T) {
	p, _ := newPlanPluginWithChanges(twoChanges())
	p.status = sdk.StatusError

	pressKeys(p, "/")

	if p.Filtering() {
		t.Error("/ opened a filter over the error")
	}
}

func TestCtrlR_GivenStatusDone_ShouldTriggerRefresh(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("ctrl+r when Done should trigger refresh")
	}
}

func TestCtrlR_GivenStatusError_ShouldTriggerRefresh(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusError

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Error("ctrl+r when Error should trigger refresh")
	}
}

func TestCtrlR_GivenStatusLoading_ShouldBeIgnored(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("ctrl+r during Loading should be ignored")
	}
}

func TestUpdateUnknownMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result.(*Plugin) != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestMoveUpDown(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	pressList(p, tea.KeyDown)
	if cursorOf(p) != 1 {
		t.Errorf("MoveDown: cursor = %d, want 1", cursorOf(p))
	}
	pressList(p, tea.KeyDown)
	if cursorOf(p) != 1 {
		t.Errorf("MoveDown (boundary): cursor = %d, want 1", cursorOf(p))
	}
	pressList(p, tea.KeyUp)
	if cursorOf(p) != 0 {
		t.Errorf("MoveUp: cursor = %d, want 0", cursorOf(p))
	}
	pressList(p, tea.KeyUp)
	if cursorOf(p) != 0 {
		t.Errorf("MoveUp (boundary): cursor = %d, want 0", cursorOf(p))
	}
}

func TestMoveDownNilSummary(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = nil
	pressList(p, tea.KeyDown)
	if cursorOf(p) != 0 {
		t.Errorf("MoveDown nil summary: cursor = %d, want 0", cursorOf(p))
	}
}

func TestMoveToStartEnd(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
			{Resource: sdk.Resource{Address: "c"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	pressList(p, tea.KeyEnd)
	if cursorOf(p) != 2 {
		t.Errorf("MoveToEnd: cursor = %d, want 2", cursorOf(p))
	}
	pressList(p, tea.KeyHome)
	if cursorOf(p) != 0 {
		t.Errorf("MoveToStart: cursor = %d, want 0", cursorOf(p))
	}
}

func TestMoveToEndNilSummary(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = nil
	pressList(p, tea.KeyEnd)
	if cursorOf(p) != 0 {
		t.Errorf("MoveToEnd nil summary: cursor = %d, want 0", cursorOf(p))
	}
}

func TestMoveToEndEmptyChanges(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	pressList(p, tea.KeyEnd)
	if cursorOf(p) != 0 {
		t.Errorf("MoveToEnd empty: cursor = %d, want 0", cursorOf(p))
	}
}

func TestSelectedChange(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	// empty tree
	if p.SelectedChange() != nil {
		t.Error("SelectedChange empty tree: want nil")
	}

	// valid selection
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyDown)
	sc := p.SelectedChange()
	if sc == nil {
		t.Fatal("SelectedChange: got nil")
	}
	if sc.Resource.Address != "b" {
		t.Errorf("SelectedChange.Resource.Address = %q, want %q", sc.Resource.Address, "b")
	}
}

func TestRefresh(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone

	cmd := p.Refresh()
	if cmd == nil {
		t.Error("Refresh() returned nil cmd")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("after Refresh: status = %v, want sdk.StatusLoading", p.status)
	}
	if cursorOf(p) != 0 {
		t.Errorf("after Refresh: cursor = %d, want 0", cursorOf(p))
	}
}

func TestViewIdle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusIdle) returned empty string")
	}
}

func TestViewLoading(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusLoading) returned empty string")
	}
}

func TestViewError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusError
	p.errMsg = "some error"

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusError) returned empty string")
	}
}

func TestViewDoneNoChanges(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, no changes) returned empty string")
	}
}

func TestViewDoneNilSummary(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = nil

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, nil summary) returned empty string")
	}
}

func TestViewDoneWithChanges(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "aws_instance.web", Type: "aws_instance"},
				Action:         sdk.ActionCreate,
				Risk:           sdk.RiskLow,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami", OldValue: "", NewValue: "ami-123"}},
			},
			{
				Resource:  sdk.Resource{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
				Action:    sdk.ActionDelete,
				Risk:      sdk.RiskCritical,
				IsPhantom: true,
			},
			{
				Resource: sdk.Resource{Address: "aws_vpc.main", Type: "aws_vpc"},
				Action:   sdk.ActionUpdate,
				Risk:     sdk.RiskMedium,
			},
			{
				Resource: sdk.Resource{Address: "aws_subnet.a", Type: "aws_subnet"},
				Action:   sdk.ActionDeleteThenCreate,
				Risk:     sdk.RiskHigh,
			},
			{
				Resource: sdk.Resource{Address: "aws_subnet.b", Type: "aws_subnet"},
				Action:   sdk.ActionCreateThenDelete,
				Risk:     sdk.RiskHigh,
			},
			{
				Resource: sdk.Resource{Address: "data.aws_ami.latest", Type: "aws_ami"},
				Action:   sdk.ActionRead,
				Risk:     sdk.RiskNone,
			},
		},
		ToCreate:  1,
		ToUpdate:  1,
		ToDelete:  1,
		ToReplace: 2,
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(sdk.StatusDone, with changes) returned empty string")
	}
}

func TestViewDoneWithInspectDetail(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource: sdk.Resource{Address: "aws_instance.web"},
				Action:   sdk.ActionUpdate,
				Risk:     sdk.RiskMedium,
				AttributeDiffs: []sdk.AttributeDiff{
					{Key: "ami", OldValue: "ami-old", NewValue: "ami-new"},
					{Key: "password", OldValue: "secret", NewValue: "newsecret", Sensitive: true},
				},
			},
		},
		ToUpdate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.inspectSelected()

	view := p.renderDetail(80, 24)
	if view == "" {
		t.Error("Inspect detail view returned empty string")
	}
	if !strings.Contains(view, "aws_instance.web") {
		t.Error("Inspect detail should contain resource address")
	}
}

func TestViewDoneScrolling(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone

	// Create many changes to trigger scrolling
	changes := make([]sdk.PlanChange, 50)
	for i := range changes {
		changes[i] = sdk.PlanChange{
			Resource: sdk.Resource{Address: fmt.Sprintf("aws_instance.web_%d", i)},
			Action:   sdk.ActionCreate,
			Risk:     sdk.RiskLow,
		}
	}
	p.summary = &sdk.PlanSummary{Changes: changes, ToCreate: 50}
	p.list.SetItems(p.summary.Changes, 0)
	for i := 0; i < 45; i++ {
		pressList(p, tea.KeyDown)
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("View with scrolling returned empty string")
	}
}

func TestViewDefaultStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.Status(99) // invalid status

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestRenderOverallRisk(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	// nil summary
	p.summary = nil
	if p.renderOverallRisk() != "" {
		t.Error("renderOverallRisk nil summary: want empty")
	}

	// empty changes
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	if p.renderOverallRisk() != "" {
		t.Error("renderOverallRisk empty changes: want empty")
	}

	// various risk levels
	tests := []struct {
		risk    sdk.RiskLevel
		wantNon bool
	}{
		{sdk.RiskCritical, true},
		{sdk.RiskHigh, true},
		{sdk.RiskMedium, true},
		{sdk.RiskLow, true},
		{sdk.RiskNone, false},
	}

	for _, tt := range tests {
		p.summary = &sdk.PlanSummary{
			Changes: []sdk.PlanChange{
				{Risk: tt.risk},
			},
		}
		classifyAsChangeRisk(p, p.summary.Changes...)
		result := p.renderOverallRisk()
		if tt.wantNon && result == "" {
			t.Errorf("renderOverallRisk(risk=%v): got empty, want non-empty", tt.risk)
		}
		if !tt.wantNon && result != "" {
			t.Errorf("renderOverallRisk(risk=%v): got %q, want empty", tt.risk, result)
		}
	}
}

func TestTruncateValue(t *testing.T) {
	tests := []struct {
		input  string
		maxLen int
		want   string
	}{
		{"short", 20, "short"},
		{"a long string that should be truncated", 15, "a long strin..."},
		{"test", 5, "te..."},
		{"hello", 10, "hello"},
		{"tiny", 3, "t..."}, // maxLen < 10 gets raised to 10
	}

	for _, tt := range tests {
		got := sdk.Truncate(tt.input, tt.maxLen)
		if tt.maxLen < 10 {
			// maxLen gets raised to 10
			if len(tt.input) <= 10 {
				if got != tt.input {
					t.Errorf("sdk.Truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.input)
				}
			}
		} else if len(tt.input) > tt.maxLen {
			if len(got) != tt.maxLen {
				t.Errorf("sdk.Truncate(%q, %d): len = %d, want %d", tt.input, tt.maxLen, len(got), tt.maxLen)
			}
		} else {
			if got != tt.input {
				t.Errorf("sdk.Truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.input)
			}
		}
	}
}

func TestActionSymbol(t *testing.T) {
	actions := []sdk.Action{
		sdk.ActionCreate,
		sdk.ActionUpdate,
		sdk.ActionDelete,
		sdk.ActionDeleteThenCreate,
		sdk.ActionCreateThenDelete,
		sdk.ActionRead,
		sdk.ActionNoOp,
	}

	for _, action := range actions {
		result := sdk.ActionSymbol(action)
		if result == "" {
			// Only NoOp should return a space
			if action != sdk.ActionNoOp {
				t.Errorf("sdk.ActionSymbol(%q) returned empty, want non-empty", action)
			}
		}
	}
}

func TestRiskBadge(t *testing.T) {
	tests := []struct {
		risk    sdk.RiskLevel
		wantNon bool
	}{
		{sdk.RiskLow, true},
		{sdk.RiskMedium, true},
		{sdk.RiskHigh, true},
		{sdk.RiskCritical, true},
		{sdk.RiskNone, false},
	}

	for _, tt := range tests {
		result := sdk.RiskBadge(tt.risk)
		if tt.wantNon && result == "" {
			t.Errorf("sdk.RiskBadge(%v): got empty, want non-empty", tt.risk)
		}
		if !tt.wantNon && result != "" {
			t.Errorf("sdk.RiskBadge(%v): got %q, want empty", tt.risk, result)
		}
	}
}

func TestStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want sdk.StatusIdle", p.Status())
	}
}

func TestTreeCursor(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyDown)

	if cursorOf(p) != 1 {
		t.Errorf("tree.Cursor() = %d, want 1", cursorOf(p))
	}
}

func TestSummary(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	if p.Summary() != nil {
		t.Error("Summary() = non-nil before plan, want nil")
	}

	p.summary = &sdk.PlanSummary{ToCreate: 3}
	if p.Summary().ToCreate != 3 {
		t.Errorf("Summary().ToCreate = %d, want 3", p.Summary().ToCreate)
	}
}

func TestViewSmallHeight(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Very small height
	view := p.View(80, 5)
	if view == "" {
		t.Error("View with small height returned empty string")
	}
}

func TestPlugin_GivenAShortPane_ShouldKeepTheReviewNotice(t *testing.T) {
	const (
		cursorRow = "aws_instance.c"
		summary   = "Plan: 3 to add"
		notice    = "press a or A again"
		chips     = "a apply"
	)
	for _, tc := range []struct {
		name          string
		width, height int
		filter        string
		replanned     bool
		want          []string
	}{
		{name: "4 rows", width: 80, height: 4, replanned: true, want: []string{cursorRow, summary, notice, chips}},
		{name: "3 rows", width: 80, height: 3, replanned: true, want: []string{cursorRow, summary, notice}},
		{name: "2 rows", width: 80, height: 2, replanned: true, want: []string{cursorRow, notice}},
		{name: "1 row", width: 80, height: 1, replanned: true, want: []string{cursorRow}},
		{name: "3 rows with a filter", width: 80, height: 3, filter: "aws", replanned: true, want: []string{"ᗊ: aws", cursorRow, notice}},
		{name: "wrapped notice", width: 30, height: 4, replanned: true, want: []string{cursorRow, "Nothing applied yet: review", "this plan, then press a or A", "again."}},
		{name: "2 rows without a notice", width: 80, height: 2, want: []string{cursorRow, chips}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newOutputsPlugin([]sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: cursorRow}, Action: sdk.ActionCreate},
			})
			p.summary.ToCreate = 3
			p.list.SetFilter(tc.filter)
			pressKeys(p, "jj")
			p.replanned = tc.replanned

			view := ansi.Strip(p.View(tc.width, tc.height))
			rows := strings.Split(view, "\n")

			if len(rows) != len(tc.want) {
				t.Fatalf("drew %d rows, want %d:\n%s", len(rows), len(tc.want), view)
			}
			for i, want := range tc.want {
				if !strings.Contains(strings.TrimRight(rows[i], " "), want) {
					t.Errorf("row %d: missing %q:\n%s", i+1, want, view)
				}
			}
		})
	}
}

func TestRequestApply_ShouldEmitApplyRequestMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}})

	cmd := p.requestApply()
	if cmd == nil {
		t.Fatal("requestApply() returned nil cmd")
	}
	msg := cmd()
	if _, ok := msg.(ApplyRequestMsg); !ok {
		t.Fatalf("cmd() = %T, want ApplyRequestMsg", msg)
	}
}

func newTestPluginWithHarness(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	return p, h
}

// classifyAsChangeRisk gives p the host assessment of a policy that classifies
// each change at its own Risk.
func classifyAsChangeRisk(p *Plugin, changes ...sdk.PlanChange) {
	assessment := sdk.PolicyAssessment{Status: sdk.AssessmentComplete}
	for _, change := range changes {
		level := change.Risk
		assessment.Resources = append(assessment.Resources, sdk.PolicyResourceAssessment{Address: change.Resource.Address, Deposed: change.Resource.Deposed, Status: sdk.ResourceClassified, Level: &level})
	}
	p.setAssessment(&assessment)
}

// pressList gives keys to the list, whatever the status is and whatever covers it.
func pressList(p *Plugin, keys ...tea.KeyType) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		cmd, _ = p.list.HandleKey(tea.KeyMsg{Type: key})
	}
	return cmd
}

func cursorOf(p *Plugin) int {
	pos, _ := p.list.Position()
	return pos
}

func hasScores(p *Plugin) bool {
	return slices.ContainsFunc(p.summary.Changes, func(c sdk.PlanChange) bool {
		_, ok := p.list.Score(c.Resource.Address)
		return ok
	})
}

func newTestPlugin(svc sdk.Service) *Plugin {
	p, _ := newTestPluginWithHarness(svc)
	return p
}

func TestPlugin_WhenCreated_ShouldExposeStack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	if p.Stack() == nil {
		t.Error("Stack() = nil, want non-nil")
	}
	if p.Stack().Depth() != 1 {
		t.Errorf("Stack().Depth() = %d, want 1", p.Stack().Depth())
	}
}

func TestPlugin_WhenCreated_ShouldReportNotBusy(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	if p.Busy() {
		t.Error("Busy() = true, want false when status is Idle")
	}
}

func TestPlugin_WhenLoading_ShouldReportBusy(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading
	if !p.Busy() {
		t.Error("Busy() = false, want true when status is Loading")
	}
}

func TestPlugin_WhenDone_ShouldReportNotBusy(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	if p.Busy() {
		t.Error("Busy() = true, want false when status is Done")
	}
}

func TestPlugin_WhenChdirChanged_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}}}
	p.list.SetItems(p.summary.Changes, 0)
	p.errMsg = "old error"

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{Service: svc, WorkingDir: "/projects/infra/modules/vpc"},
	})

	if cmd != nil {
		t.Error("HandleContextChanged() cmd != nil, want nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
	if p.summary != nil {
		t.Error("summary != nil after reset")
	}
	if cursorOf(p) != 0 {
		t.Error("cursor != 0 after reset")
	}
	if p.errMsg != "" {
		t.Errorf("errMsg = %q, want empty", p.errMsg)
	}
}

func TestPlugin_WhenPlanInvalidated_WhileDone_ShouldKeepTheResultsUntilThePlanRunsAgain(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}}}})

	h.InvalidatePlan()
	cmd := p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if cmd != nil {
		t.Error("HandlePlanInvalidated() cmd != nil, want nil")
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done (results preserved)", p.status)
	}
	if p.summary == nil {
		t.Error("summary = nil, want preserved")
	}
	if p.Activate(Input{}); !p.Busy() {
		t.Error("Activate() after the invalidation did not plan again")
	}
}

func TestPlugin_WhenPlanInvalidated_WhileNotDone_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading
	p.errMsg = "something"

	cmd := p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if cmd != nil {
		t.Error("HandlePlanInvalidated() cmd != nil, want nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
	if p.errMsg != "" {
		t.Errorf("errMsg = %q, want empty", p.errMsg)
	}
}

func TestPlugin_WhenActivatedWhileLoading_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() while loading returned non-nil cmd, want nil")
	}
}

func TestPlugin_WhenActivatedWhileDone_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() while done returned non-nil cmd, want nil")
	}
}

func TestPlugin_WhenActivatedWhileStale_ShouldReplan(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
	h.InvalidatePlan()

	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() while stale returned nil cmd, want re-plan")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want Loading", p.status)
	}
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
	if p.Activate(Input{}); p.Busy() {
		t.Error("Activate() on the replanned plan planned again, want that plan current")
	}
}

func TestPlugin_WhenActivatedWhileError_ShouldRetriggerPlan(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)
	p.status = sdk.StatusError

	cmd := p.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() while error returned nil cmd, want non-nil")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v, want Loading", p.status)
	}
}

func TestActivate_GivenPlanRuns_ShouldPassPlanFileToService(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)

	cmd := p.Activate(Input{})
	// Drain the batch so the underlying Plan call executes.
	if cmd == nil {
		t.Fatal("Activate() returned nil cmd")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				_ = sub()
			}
		}
	}

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	got := svc.PlanCalls[0]
	if got.PlanFile == "" {
		t.Error("PlanOptions.PlanFile = empty, want non-empty plan-file path")
	}
	if !strings.Contains(got.PlanFile, "tfui") || !strings.HasSuffix(got.PlanFile, ".tfplan") {
		t.Errorf("PlanOptions.PlanFile = %q, want path containing 'tfui' and ending in '.tfplan'", got.PlanFile)
	}
}

// TestActivate_WhenInputJSON_ShouldCallPlanJSONNotPlan verifies that JSON
// passthrough mode skips the typed Plan call and instead issues the raw-bytes
// PlanJSON variant. The captured bytes land on plugin state for Stdout to
// emit verbatim.
func TestActivate_WhenInputJSON_ShouldCallPlanJSONNotPlan(t *testing.T) {
	want := []byte(`{"format_version":"1.2","resource_changes":[{"address":"aws_instance.web"}]}`)
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{}, want, nil
		},
	}
	p := newTestPlugin(svc)

	cmd := p.Activate(Input{JSON: true})
	if cmd == nil {
		t.Fatal("Activate(Input{JSON:true}) returned nil cmd")
	}
	// Drain the batch so the goroutine fires.
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			if jm, ok := sub().(planJSONMsg); ok {
				p.Update(jm)
			}
		}
	}

	if len(svc.PlanCalls) != 0 {
		t.Errorf("PlanCalls = %d, want 0 (JSON path must not call typed Plan)", len(svc.PlanCalls))
	}
	if len(svc.PlanJSONCalls) != 1 {
		t.Errorf("PlanJSONCalls = %d, want 1", len(svc.PlanJSONCalls))
	}
	if string(p.jsonBytes) != string(want) {
		t.Errorf("jsonBytes = %q, want %q", p.jsonBytes, want)
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want StatusDone", p.status)
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if string(data) != string(want) {
		t.Errorf("Stdout() = %q, want %q (verbatim passthrough)", data, want)
	}
	if code := p.ExitCode(); code != 0 {
		t.Errorf("ExitCode() in JSON mode = %d, want 0", code)
	}
}

// TestActivate_WhenInputJSONAndServiceFails_ShouldSetError verifies the
// passthrough path's error handling: a failed PlanJSON puts the plugin in
// StatusError just like the typed path.
func TestActivate_WhenInputJSONAndServiceFails_ShouldSetError(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return nil, nil, errors.New("plan-json failed")
		},
	}
	p := newTestPlugin(svc)

	cmd := p.Activate(Input{JSON: true})
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			if jm, ok := sub().(planJSONMsg); ok {
				p.Update(jm)
			}
		}
	}

	if p.status != sdk.StatusError {
		t.Errorf("status = %v, want StatusError", p.status)
	}
	if p.errMsg == "" {
		t.Error("errMsg should be set on error")
	}
}

// jsonMsgFrom runs cmd and returns the planJSONMsg it (or a batched sub-cmd)
// produces, without delivering it to the plugin.
func jsonMsgFrom(t *testing.T, cmd tea.Cmd) planJSONMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("cmd = nil, want a plan --json cmd")
	}
	msg := cmd()
	if jm, ok := msg.(planJSONMsg); ok {
		return jm
	}
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want planJSONMsg or tea.BatchMsg", msg)
	}
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if jm, ok := sub().(planJSONMsg); ok {
			return jm
		}
	}
	t.Fatal("batch carried no planJSONMsg")
	return planJSONMsg{}
}

// TestUpdate_GivenCancelledJSONRun_WhenItsResultArrivesLate_ShouldIgnoreIt
// verifies that a planJSONMsg from a run Cancel() aborted leaves the plugin
// state as Cancel() left it.
func TestUpdate_GivenCancelledJSONRun_WhenItsResultArrivesLate_ShouldIgnoreIt(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{}, []byte(`{"format_version":"1.2","resource_changes":[]}`), nil
		},
	}
	p := newTestPlugin(svc)
	stale := jsonMsgFrom(t, p.Activate(Input{JSON: true}))

	p.Cancel()
	wantStatus, wantJSON, wantErr := p.status, p.jsonBytes, p.errMsg

	p.Update(stale)

	if p.status != wantStatus {
		t.Errorf("status = %v, want %v (late result of a cancelled run must be ignored)", p.status, wantStatus)
	}
	if string(p.jsonBytes) != string(wantJSON) {
		t.Errorf("jsonBytes = %q, want %q (late result of a cancelled run must be ignored)", p.jsonBytes, wantJSON)
	}
	if p.errMsg != wantErr {
		t.Errorf("errMsg = %q, want %q (late result of a cancelled run must be ignored)", p.errMsg, wantErr)
	}
}

// TestUpdate_GivenReplacedJSONRun_WhenBothResultsArrive_ShouldApplyOnlyTheCurrentRun
// verifies that once Refresh() starts a new run, the old run's planJSONMsg is
// ignored and the new run's is applied.
func TestUpdate_GivenReplacedJSONRun_WhenBothResultsArrive_ShouldApplyOnlyTheCurrentRun(t *testing.T) {
	calls := 0
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			calls++
			return &sdk.PlanSummary{}, []byte(fmt.Sprintf(`{"format_version":"1.2","resource_changes":[],"run":%d}`, calls)), nil
		},
	}
	p := newTestPlugin(svc)
	old := jsonMsgFrom(t, p.Activate(Input{JSON: true}))
	current := jsonMsgFrom(t, p.Refresh())

	p.Update(old)

	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v after the old run's result, want StatusLoading (old run must be ignored)", p.status)
	}
	if p.jsonBytes != nil {
		t.Errorf("jsonBytes = %q after the old run's result, want nil (old run must be ignored)", p.jsonBytes)
	}

	p.Update(current)

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v after the new run's result, want StatusDone", p.status)
	}
	if string(p.jsonBytes) != string(current.Data) {
		t.Errorf("jsonBytes = %q, want the new run's %q", p.jsonBytes, current.Data)
	}
}

// --- CLI --target scoping ---

func TestRunPlan_WhenInputCarriesTargets_ShouldScopeThePlan(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)

	drainActivate(t, p, Input{Targets: []string{"aws_instance.web", "module.db"}})

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	assertTargets(t, svc.PlanCalls[0].Targets, []string{"aws_instance.web", "module.db"})
}

// TestRunPlan_WhenInputTargetsAndContextPins_ShouldPlanTheUnion pins the
// resolution order: Context pins (TUI selection) first, CLI --target appended.
// Both are terraform -target values, so the plan covers both sets.
func TestRunPlan_WhenInputTargetsAndContextPins_ShouldPlanTheUnion(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Pins = sdk.Pins{"aws_s3_bucket.logs"}

	drainActivate(t, p, Input{Targets: []string{"aws_instance.web"}})

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	assertTargets(t, svc.PlanCalls[0].Targets, []string{"aws_s3_bucket.logs", "aws_instance.web"})
}

func TestRunPlan_WhenInputTargetRepeatsAPin_ShouldNotDuplicateIt(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}

	drainActivate(t, p, Input{Targets: []string{"aws_instance.web", "aws_instance.web"}})

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	assertTargets(t, svc.PlanCalls[0].Targets, []string{"aws_instance.web"})
}

func TestRunPlan_GivenPinsAndNoInputTargets_ShouldPlanThePins(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Pins = sdk.Pins{"aws_s3_bucket.logs"}

	drainActivate(t, p, Input{})

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	assertTargets(t, svc.PlanCalls[0].Targets, []string{"aws_s3_bucket.logs"})
}

func TestRunPlan_WhenNoTargetsAnywhere_ShouldLeaveTargetsUnset(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)

	drainActivate(t, p, Input{})

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	if got := svc.PlanCalls[0].Targets; len(got) != 0 {
		t.Errorf("PlanOptions.Targets = %v, want empty (unscoped plan)", got)
	}
}

func TestRunPlan_WhenJSONAndInputCarriesTargets_ShouldScopeThePlanJSON(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{}, []byte(`{"resource_changes":[]}`), nil
		},
	}
	p := newTestPlugin(svc)

	drainActivate(t, p, Input{JSON: true, Targets: []string{"aws_instance.web"}})

	if len(svc.PlanJSONCalls) == 0 {
		t.Fatal("expected at least one PlanJSON call")
	}
	assertTargets(t, svc.PlanJSONCalls[0].Targets, []string{"aws_instance.web"})
}

func assertTargets(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("PlanOptions.Targets = %v, want %v", got, want)
	}
}

// --- JSON-mode exit codes ---

func TestExitCode_WhenJSONPlanHasChanges_ShouldReturnTwo(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate}}},
				[]byte(`{"resource_changes":[{"address":"aws_instance.web","change":{"actions":["create"]}}]}`), nil
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: true})

	if p.status != sdk.StatusDone {
		t.Fatalf("status = %v, want sdk.StatusDone", p.status)
	}
	if got := p.ExitCode(); got != 2 {
		t.Errorf("ExitCode() with changes in JSON mode = %d, want 2 (same as the text path)", got)
	}
}

func TestExitCode_WhenJSONPlanIsClean_ShouldReturnZero(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{}, []byte(`{"resource_changes":[{"address":"aws_instance.web","change":{"actions":["no-op"]}}]}`), nil
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: true})

	if got := p.ExitCode(); got != 0 {
		t.Errorf("ExitCode() with no changes in JSON mode = %d, want 0", got)
	}
}

// TestUpdate_WhenJSONIsUnreadable_ShouldFailRatherThanReportClean covers a plan
// document the Service cannot parse: exiting 0 would tell the caller "no changes",
// which is the one answer we know to be unfounded.
func TestUpdate_WhenJSONIsUnreadable_ShouldFailRatherThanReportClean(t *testing.T) {
	raw := []byte("not a plan document")
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return nil, raw, errors.New("reading plan file: parsing plan JSON: invalid character")
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: true})

	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
	if len(p.Stderr()) == 0 {
		t.Error("Stderr() = empty, want the parse failure reported")
	}
	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if string(data) != string(raw) {
		t.Errorf("Stdout() = %q, want terraform's bytes passed through verbatim", data)
	}
}

func TestReset_GivenAJSONPlanWithChanges_ShouldExitZero(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}},
				[]byte(`{"resource_changes":[{"address":"a","change":{"actions":["create"]}}]}`), nil
		},
	}
	p := newTestPlugin(svc)
	p = drainActivate(t, p, Input{JSON: true})

	p.reset()

	if got := p.ExitCode(); got != 0 {
		t.Errorf("ExitCode() after reset = %d, want 0", got)
	}
}

func TestReset_GivenStalePlanFile_ShouldRemoveItFromDisk(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	planPath := filepath.Join(t.TempDir(), "stale.tfplan")
	if err := os.WriteFile(planPath, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.planFile = sdk.NewTempPlanFile(planPath)

	p.reset()

	if !p.planFile.IsZero() {
		t.Errorf("after reset planFile = %q, want zero", p.planFile.Path())
	}
	if _, err := os.Stat(planPath); !os.IsNotExist(err) {
		t.Errorf("plan file still exists at %q after reset; err=%v", planPath, err)
	}
}

func TestUpdatePlanResultSuccess_ShouldPopulatePlanFileInEvent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading
	// Simulate that runPlan recorded a path before dispatching the result.
	planPath := "/tmp/tfui-test.tfplan"
	p.planFile = sdk.NewTempPlanFile(planPath)

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.test"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}

	_, cmd := p.Update(PlanResultMsg{Summary: summary, Err: nil})
	if cmd == nil {
		t.Fatal("Update(PlanResultMsg) cmd = nil, want batched cmd")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want tea.BatchMsg", cmd())
	}

	var planFile string
	found := false
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if evt, ok := sub().(sdk.PlanCompletedEvent); ok {
			found = true
			planFile = evt.PlanFile
		}
	}
	if !found {
		t.Fatal("PlanCompletedEvent not found in batch")
	}
	if planFile != planPath {
		t.Errorf("PlanCompletedEvent.PlanFile = %q, want %q", planFile, planPath)
	}
}

func TestPlugin_WhenPlanResultNilSummary_ShouldNotEmitPlanCompletedEvent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	_, cmd := p.Update(PlanResultMsg{Summary: nil, Err: nil})
	if cmd == nil {
		t.Fatal("Update(PlanResultMsg) cmd = nil, want StateRefreshedEvent cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.PlanCompletedEvent); ok {
		t.Error("nil summary should not emit PlanCompletedEvent")
	}
	if _, ok := msg.(sdk.StateRefreshedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.StateRefreshedEvent", msg)
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done", p.status)
	}
}

func TestPlugin_WhenViewErrorWithLockInfo_ShouldShowLockDetails(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusError
	p.errMsg = "Error acquiring the state lock"
	p.lockInfo = &sdk.StateLock{
		ID:  "abc-123",
		Who: "user@host",
	}

	view := p.View(80, 24)
	if !strings.Contains(view, "abc-123") {
		t.Errorf("View with lockInfo should contain lock ID, got: %q", view)
	}
	if !strings.Contains(view, "State Lock Detected") {
		t.Errorf("View with lockInfo should contain 'State Lock Detected', got: %q", view)
	}
}

func TestPlugin_WhenTogglePin_ShouldRequestPinToggle(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := pressList(p, tea.KeySpace)
	if cmd == nil {
		t.Fatal("space should return a cmd")
	}
	cmd()
	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.web" {
		t.Errorf("space should request pin for 'aws_instance.web', got %v", h.PinRequests)
	}
}

func TestPlugin_WhenRequestApply_ShouldEmitApplyRequestMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}})

	cmd := p.requestApply()
	if cmd == nil {
		t.Fatal("requestApply() returned nil cmd")
	}
	msg := cmd()
	if _, ok := msg.(ApplyRequestMsg); !ok {
		t.Fatalf("requestApply() cmd produced %T, want ApplyRequestMsg", msg)
	}
}

func TestPlugin_WhenRequestApply_WhileStale_ShouldReplanAndShowWithoutApplying(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{
				Changes: []sdk.PlanChange{
					{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
				},
				ToCreate: 1,
			}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}})
	h.InvalidatePlan()

	cmd := p.requestApply()
	if cmd == nil {
		t.Fatal("requestApply() while stale returned nil cmd, want replan batch")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v after requestApply while stale, want Loading", p.status)
	}
	drainAndAssertNoApply(t, cmd)

	_, doneCmd := p.Update(PlanResultMsg{
		Summary: &sdk.PlanSummary{
			Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
			},
		},
	})
	if req := findApplyRequest(doneCmd); req != nil {
		t.Fatalf("ApplyRequestMsg %+v emitted after the replan, want the new plan shown without applying", *req)
	}

	planPath := p.planFile.Path()
	req := findApplyRequest(p.requestApply())
	if req == nil {
		t.Fatal("fresh requestApply() on the replanned plan emitted no ApplyRequestMsg")
	}
	if req.AutoApprove || req.PlanFile != planPath {
		t.Errorf("ApplyRequestMsg = {AutoApprove: %v, PlanFile: %q}, want {false, %q}", req.AutoApprove, req.PlanFile, planPath)
	}
}

// TestPlugin_WhenRequestAutoApply_WhileStale_ShouldReplanAndShowWithoutApplying
// guards #176: the replan after a pin change shows a plan the user has not
// reviewed, so it must not apply until a fresh A on that plan.
func TestPlugin_WhenRequestAutoApply_WhileStale_ShouldReplanAndShowWithoutApplying(t *testing.T) {
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})
	h.InvalidatePlan()

	cmd := p.requestAutoApply()
	if cmd == nil {
		t.Fatal("requestAutoApply() while stale returned nil cmd, want replan batch")
	}
	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v after requestAutoApply while stale, want Loading", p.status)
	}
	drainAndAssertNoApply(t, cmd)

	_, doneCmd := p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})
	if req := findApplyRequest(doneCmd); req != nil {
		t.Fatalf("ApplyRequestMsg %+v emitted after the replan, want the new plan shown without applying", *req)
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v after replan, want Done", p.status)
	}
	if view := p.View(80, 24); !strings.Contains(view, "Nothing applied yet: review this plan, then press a or A again.") {
		t.Errorf("want the review notice:\n%s", view)
	}

	planPath := p.planFile.Path()
	req := findApplyRequest(p.requestAutoApply())
	if req == nil {
		t.Fatal("fresh requestAutoApply() on the replanned plan emitted no ApplyRequestMsg")
	}
	if !req.AutoApprove || req.PlanFile != planPath {
		t.Errorf("ApplyRequestMsg = {AutoApprove: %v, PlanFile: %q}, want {true, %q}", req.AutoApprove, req.PlanFile, planPath)
	}
}

func TestPlugin_WhenStaleReplanFails_ShouldNotEmitApplyRequest(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return nil, errors.New("boom")
		},
	}
	p, h := newTestPluginWithHarness(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}},
	}})
	h.InvalidatePlan()

	if cmd := p.requestApply(); cmd == nil {
		t.Fatal("requestApply() while stale returned nil cmd")
	}

	_, errCmd := p.Update(PlanResultMsg{Err: errors.New("boom")})
	if findApplyRequest(errCmd) != nil {
		t.Error("ApplyRequestMsg should not be emitted when replan fails")
	}
	if view := p.View(80, 24); !strings.Contains(view, "boom") {
		t.Errorf("View after a failed replan should show its error, got: %q", view)
	}
}

func TestPlugin_WhenStaleReplanReturnsNoChanges_ShouldNotEmitApplyRequest(t *testing.T) {
	p := newStalePlugin()
	p.requestApply()

	_, cmd := p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})

	if findApplyRequest(cmd) != nil {
		t.Error("ApplyRequestMsg should not be emitted when replan has zero changes")
	}
	if view := p.View(80, 24); !strings.Contains(view, "No changes.") || strings.Contains(view, "Nothing applied yet") {
		t.Errorf("View should show only the no-changes verdict, got: %q", view)
	}
	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}); cmd != nil {
		t.Error("a on a plan with no changes: cmd != nil, want nil")
	}
}

func TestPlugin_WhenStaleReplanIsCancelled_ShouldIgnoreItsResult(t *testing.T) {
	p := newStalePlugin()
	p.requestApply()
	late := PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
	}}, run: p.run}

	p.Cancel()
	_, cmd := p.Update(late)

	if cmd != nil {
		t.Error("the cancelled replan's result returned a cmd, want nil")
	}
	if view := p.View(80, 24); !strings.Contains(view, "cancelled") {
		t.Errorf("View after the cancel should say so, got: %q", view)
	}
}

// newStalePlugin returns Plan on a finished plan with a change that went stale.
func newStalePlugin() *Plugin {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}},
	}})
	h.InvalidatePlan()
	return p
}

func drainAndAssertNoApply(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	switch v := cmd().(type) {
	case ApplyRequestMsg:
		t.Fatal("ApplyRequestMsg emitted before replan completed")
	case tea.BatchMsg:
		for _, sub := range v {
			if sub == nil {
				continue
			}
			if _, ok := sub().(ApplyRequestMsg); ok {
				t.Fatal("ApplyRequestMsg emitted before replan completed")
			}
		}
	}
}

func findApplyRequest(cmd tea.Cmd) *ApplyRequestMsg {
	if cmd == nil {
		return nil
	}
	switch v := cmd().(type) {
	case ApplyRequestMsg:
		return &v
	case tea.BatchMsg:
		for _, sub := range v {
			if sub == nil {
				continue
			}
			if msg, ok := sub().(ApplyRequestMsg); ok {
				return &msg
			}
		}
	}
	return nil
}

// --- Frame tests ---

func TestListFrame_WhenCreated_ShouldHaveCorrectID(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	frame := p.stack.Peek()

	lf, ok := frame.(*listFrame)
	if !ok {
		t.Fatalf("top frame is %T, want *listFrame", frame)
	}
	if lf.ID() != "list" {
		t.Errorf("ID() = %q, want %q", lf.ID(), "list")
	}
}

func TestListFrame_WhenViewCalled_ShouldDelegateToPlugin(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusIdle

	view := p.stack.View(80, 24)
	if view == "" {
		t.Error("frame View() returned empty, want non-empty")
	}
}

func TestListFrame_WhenEscPressed_ShouldEmitDeactivateMsg(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("esc: cmd = nil, want DeactivateMsg cmd")
	}

	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Fatalf("esc cmd produced %T, want sdk.DeactivateMsg", msg)
	}
}

func TestListFrame_WhenSpacePressed_ShouldTogglePin(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}

	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.web" {
		t.Errorf("after space: should request pin for 'aws_instance.web', got %v", h.PinRequests)
	}

	cmd = p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}

	if len(h.PinRequests) != 2 || h.PinRequests[1] != "aws_instance.web" {
		t.Errorf("after second space: should request toggle for 'aws_instance.web', got %v", h.PinRequests)
	}
}

func TestListFrame_WhenSpacePressedOnBranchRow_ShouldPinEveryDescendantLeaf(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.repositories.github_branch.main"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.repositories.github_repository.this"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	if node := p.list.CursorNode(); node == nil || node.Kind != tree.KindBranch {
		t.Fatalf("cursor row = %+v, want a branch row", node)
	}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("space on branch row: cmd = nil, want a pin request")
	}
	cmd()

	want := []string{
		"module.repositories.github_branch.main",
		"module.repositories.github_repository.this",
	}
	if !reflect.DeepEqual(h.PinRequests, want) {
		t.Errorf("pin requests = %v, want %v", h.PinRequests, want)
	}
}

func TestListFrame_WhenBranchLeavesArePinned_ShouldRenderBranchAsFullyPinned(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.repositories.github_branch.main"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.repositories.github_repository.this"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	cmd()

	// The App replays the request onto the Context; the plugin sees it on the
	// next ContextChangedEvent.
	h.Ctx.Pins = sdk.Pins(h.PinRequests)
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextPinsChanged})

	view := sdktest.StripANSI(p.View(120, 24))
	if !strings.Contains(view, "[*] ▶ module.repositories") {
		t.Errorf("branch row not rendered as fully pinned; view:\n%s", view)
	}
}

func TestListFrame_WhenSpacePressedWithNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = nil

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		t.Error("space with no selection: cmd != nil, want nil")
	}
}

func TestListFrame_WhenAPressedWithResults_ShouldRequestApply(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}})

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd == nil {
		t.Fatal("a key with results: cmd = nil, want ApplyRequestMsg cmd")
	}

	msg := cmd()
	if _, ok := msg.(ApplyRequestMsg); !ok {
		t.Fatalf("a key cmd produced %T, want ApplyRequestMsg", msg)
	}
}

func TestListFrame_WhenAPressedWhileStaleWithResults_ShouldStartReplan(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p, h := newTestPluginWithHarness(svc)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}})
	h.InvalidatePlan()

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd == nil {
		t.Fatal("a key while stale with results: cmd = nil, want replan batch")
	}
	if !p.Busy() {
		t.Error("Busy() = false after pressing a while stale, want a replan running")
	}
	drainAndAssertNoApply(t, cmd)
}

func TestListFrame_WhenAPressedWithNoResults_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd != nil {
		t.Error("a key with no changes: cmd != nil, want nil")
	}
}

func TestListFrame_WhenAPressedWhileNotDone_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd != nil {
		t.Error("a key while loading: cmd != nil, want nil")
	}
}

func TestListFrame_WhenUPressedWithLockInfo_ShouldNavigateToForceUnlock(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "lock-123"}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd == nil {
		t.Fatal("u key with lockInfo: cmd = nil, want NavigateMsg cmd")
	}

	msg := cmd()
	navMsg, ok := msg.(sdk.NavigateMsg)
	if !ok {
		t.Fatalf("u key cmd produced %T, want sdk.NavigateMsg", msg)
	}
	if navMsg.PluginID != "forceunlock" {
		t.Errorf("NavigateMsg.PluginID = %q, want %q", navMsg.PluginID, "forceunlock")
	}
}

func TestListFrame_WhenUPressedWithoutLockInfo_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusError
	p.lockInfo = nil

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd != nil {
		t.Error("u key without lockInfo: cmd != nil, want nil")
	}
}

func TestListFrame_WhenUPressedWhileNotError_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.lockInfo = &sdk.StateLock{ID: "lock-123"}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd != nil {
		t.Error("u key while not error: cmd != nil, want nil")
	}
}

func TestListFrame_WhenCtrlRPressedWhileIdle_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusIdle

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("ctrl+r while idle: cmd != nil, want nil")
	}
}

func TestListFrame_WhenDownKeyPressed_ShouldMoveDown(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 1 {
		t.Errorf("after down: selected = %d, want 1", cursorOf(p))
	}
}

func TestListFrame_WhenUpKeyPressed_ShouldMoveUp(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyUp})
	if cursorOf(p) != 0 {
		t.Errorf("after up: selected = %d, want 0", cursorOf(p))
	}
}

func TestListFrame_WhenIKeyPressed_ShouldOpenInspect(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("after i: top frame ID = %q, want %q", p.stack.Peek().ID(), "inspect")
	}
}

func TestListFrame_WhenNonKeyMsgReceived_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	type customMsg struct{}
	cmd := p.stack.Update(customMsg{})
	if cmd != nil {
		t.Error("non-KeyMsg: cmd != nil, want nil")
	}
}

func TestListFrame_WhenHintsCalledIdle_ShouldReturnConfirmAndBack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusIdle

	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty for Idle state")
	}

	hasBack := false
	hasConfirm := false
	for _, h := range hints {
		if h.Key == "q" {
			hasBack = true
		}
		if h.Key == "Enter" {
			hasConfirm = true
		}
	}
	if !hasBack {
		t.Error("Hints(Idle): missing 'q' back hint")
	}
	if !hasConfirm {
		t.Error("Hints(Idle): missing 'Enter' confirm hint")
	}
}

func TestListFrame_WhenHintsCalledLoading_ShouldReturnBackOnly(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty for Loading state")
	}

	hasBack := false
	for _, h := range hints {
		if h.Key == "q" {
			hasBack = true
		}
	}
	if !hasBack {
		t.Error("Hints(Loading): missing 'q' back hint")
	}
}

func TestListFrame_WhenHintsCalledErrorWithLock_ShouldShowRetryAndBack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "lock-abc"}

	hints := p.stack.Hints()
	hasRetry := false
	hasBack := false
	for _, h := range hints {
		if h.Key == "^r" {
			hasRetry = true
		}
		if h.Key == "q" {
			hasBack = true
		}
	}
	if !hasRetry {
		t.Error("Hints(Error): missing '^r' retry hint")
	}
	if !hasBack {
		t.Error("Hints(Error): missing 'q' back hint")
	}
}

func TestListFrame_WhenHintsCalledErrorWithoutLock_ShouldNotIncludeUnlock(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusError
	p.lockInfo = nil

	hints := p.stack.Hints()
	for _, h := range hints {
		if h.Key == "u" {
			t.Error("Hints(Error without lock): should not include 'u' force-unlock hint")
		}
	}
}

func TestListFrame_WhenHintsCalledDoneWithChanges_ShouldIncludeUIHintsOnly(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	hints := p.stack.Hints()
	hasPin := false
	hasInspect := false
	for _, h := range hints {
		switch h.Key {
		case "a":
			t.Error("Hints should not contain 'a' (apply) — actions belong in actions bar")
		case "Space":
			hasPin = true
		case "Enter":
			hasInspect = true
		}
	}
	if !hasPin {
		t.Error("Hints(Done with changes): missing 'Space' pin hint")
	}
	if !hasInspect {
		t.Error("Hints(Done with changes): missing 'Enter' inspect hint")
	}
}

func TestListFrame_WhenHintsCalledDoneNoChanges_ShouldIncludeRefreshAndBack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	hints := p.stack.Hints()
	hasRefresh := false
	hasBack := false
	for _, h := range hints {
		switch h.Key {
		case "^r":
			hasRefresh = true
		case "q":
			hasBack = true
		}
	}
	if !hasRefresh {
		t.Error("Hints(Done no changes): missing '^r' refresh hint")
	}
	if !hasBack {
		t.Error("Hints(Done no changes): missing 'q' back hint")
	}
}

func TestListFrame_WhenHintsCalledDoneNilSummary_ShouldIncludeRefreshAndBack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = nil

	hints := p.stack.Hints()
	hasRefresh := false
	hasBack := false
	for _, h := range hints {
		switch h.Key {
		case "^r":
			hasRefresh = true
		case "q":
			hasBack = true
		}
	}
	if !hasRefresh {
		t.Error("Hints(Done nil summary): missing '^r' refresh hint")
	}
	if !hasBack {
		t.Error("Hints(Done nil summary): missing 'q' back hint")
	}
}

func TestListFrame_WhenHintsCalledUnknownStatus_ShouldReturnBackOnly(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.Status(99)

	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints() returned empty for unknown status")
	}
	hasBack := false
	for _, h := range hints {
		if h.Key == "q" {
			hasBack = true
		}
	}
	if !hasBack {
		t.Error("Hints(unknown status): missing 'q' back hint")
	}
}

func TestPlugin_WhenViewLoadingState_ShouldShowRunningMessage(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	view := p.View(80, 24)
	if view == "" {
		t.Error("View(Loading) returned empty string")
	}
}

func TestPlugin_WhenPinnedResourceRendered_ShouldShowPinMark(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"aws_instance.web"}

	view := p.View(80, 24)
	if !strings.Contains(view, "[*] ") {
		t.Errorf("view = %q, want the pin mark", view)
	}
}

func TestCursorPosition_WhenDoneWithChanges_ShouldReturnOneBasedPositionAndTotal(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}},
			{Resource: sdk.Resource{Address: "b"}},
			{Resource: sdk.Resource{Address: "c"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	pos, total := p.CursorPosition()
	if pos != 1 || total != 3 {
		t.Errorf("CursorPosition() = (%d, %d), want (1, 3)", pos, total)
	}

	pressList(p, tea.KeyDown)
	pressList(p, tea.KeyDown)
	pos, total = p.CursorPosition()
	if pos != 3 || total != 3 {
		t.Errorf("CursorPosition() after move = (%d, %d), want (3, 3)", pos, total)
	}
}

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.summary = nil
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+nil summary = (%d, %d), want (0, 0)", pos, total)
	}

	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty changes = (%d, %d), want (0, 0)", pos, total)
	}
}

func TestListFrame_WhenBangPressedWithPins_ShouldPushActionFrame(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionUpdate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	if p.stack.Peek().ID() != "actions" {
		t.Errorf("after !: top frame ID = %q, want %q", p.stack.Peek().ID(), "actions")
	}
}

func TestListFrame_WhenBangPressedWithNoPins_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	if p.stack.Peek().ID() != "list" {
		t.Errorf("after ! with no pins: top frame ID = %q, want %q", p.stack.Peek().ID(), "list")
	}
	if cmd != nil {
		t.Error("after ! with no pins: cmd != nil, want nil")
	}
}

func TestView_WhenFilterActive_ShouldShowListContent(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.stack.Push(&frames.FilterFrame{})

	view := p.View(80, 20)
	if !strings.Contains(view, "aws_instance.web") {
		t.Errorf("filter view should contain resource address, got %q", view)
	}
}

func TestLKey_GivenStreamPresent_ShouldPushStreamFrameOnStack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)
	depthBefore := p.stack.Depth()

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore+1 {
		t.Errorf("after l: stack depth = %d, want %d", p.stack.Depth(), depthBefore+1)
	}
	if p.stack.Peek().ID() != "stream" {
		t.Errorf("after l: top frame ID = %q, want %q", p.stack.Peek().ID(), "stream")
	}
}

func TestUpdate_GivenPlanError_ShouldRestoreListFrameAsTopFrame(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.stack.Push(frames.NewStreamFrame("terraform plan", ch, nil))

	p.Update(PlanResultMsg{Err: errors.New("plan failed")})

	if p.stack.Peek().ID() != "list" {
		t.Errorf("after PlanResultMsg error: top frame ID = %q, want %q", p.stack.Peek().ID(), "list")
	}
}

func TestUpdate_GivenPlanError_ShouldPreserveLastStreamForLKey(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	sf := frames.NewStreamFrame("terraform plan", ch, nil)
	p.lastStream = sf
	p.stack.Push(sf)

	p.Update(PlanResultMsg{Err: errors.New("plan failed")})

	if p.lastStream == nil {
		t.Error("lastStream should be preserved after plan error for l key access")
	}
}

func TestUpdate_WhenTheLogOfACancelledPlanEndsDuringTheNext_ShouldKeepTheRunningLogOpen(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{})
	cancelled := p.streamCh
	p.Cancel()
	p.Activate(Input{})
	if p.streamCh == cancelled {
		t.Fatal("setup: the next plan did not open its own log")
	}

	p.Update(frames.StreamLineMsg{Stream: cancelled, Line: "Interrupt received."})
	p.Update(frames.StreamDoneMsg{Stream: cancelled})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if p.stack.Peek() != p.lastStream || len(p.lastStream.Lines()) != 0 {
		t.Errorf("top frame = %q with %q; want the running log untouched", p.stack.Peek().ID(), p.lastStream.Lines())
	}
}

func TestUpdate_WhenStreamLineMsgArrives_ShouldAddItToTheLog(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	lw, ch := frames.NewLineWriter()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)

	_, cmd := p.Update(frames.StreamLineMsg{Stream: ch, Line: "output line"})
	if cmd == nil {
		t.Fatal("Update(StreamLineMsg) should wait for the next line")
	}
	if got := p.lastStream.Lines(); len(got) != 1 || got[0] != "output line" {
		t.Errorf("log = %q, want the line", got)
	}
	lw.Close()
}

func TestUpdate_WhenStreamMsgArrivesAfterAReset_ShouldStopReading(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	lw, ch := frames.NewLineWriter()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)
	p.reset()

	for _, msg := range []tea.Msg{frames.StreamLineMsg{Stream: ch, Line: "late"}, frames.StreamDoneMsg{Stream: ch}} {
		if _, cmd := p.Update(msg); cmd != nil {
			t.Errorf("Update(%T) after a reset returned a command", msg)
		}
	}
	lw.Close()
}

func TestListFrame_WhenHintsDoneNoChangesWithLastStream_ShouldIncludeLHint(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)

	hints := p.stack.Hints()
	hasL := false
	for _, h := range hints {
		if h.Key == "l" {
			hasL = true
		}
	}
	if !hasL {
		t.Error("Hints(Done, no changes, lastStream set): missing 'l' log hint")
	}
}

func TestListFrame_WhenHintsDoneWithChangesAndLastStream_ShouldIncludeLHint(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)

	hints := p.stack.Hints()
	hasL := false
	for _, h := range hints {
		if h.Key == "l" {
			hasL = true
		}
	}
	if !hasL {
		t.Error("Hints(Done, with changes, lastStream set): missing 'l' log hint")
	}
}

func TestHandleContextChanged_WhenChdirChanges_ShouldFullReset(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{}

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev: &sdk.Context{WorkingDir: "/old"},
		Next: &sdk.Context{Service: svc},
	})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want StatusIdle (full reset)", p.status)
	}
	if p.summary != nil {
		t.Error("summary should be nil after chdir change")
	}
}

func TestHandleContextChanged_WhenOnlyPinsChange_ShouldPreserveUIUntilThePlanRunsAgain(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	summary := &sdk.PlanSummary{}
	p.Update(PlanResultMsg{Summary: summary})

	h.InvalidatePlan()
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev:   &sdk.Context{Pins: []string{"a"}},
		Next:   &sdk.Context{Pins: []string{"a", "b"}},
		Reason: sdk.ContextPinsChanged,
	})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.summary != summary {
		t.Error("summary should be preserved on pin-only change (UI state intact)")
	}
	if p.Activate(Input{}); !p.Busy() {
		t.Error("Activate() after the pin change did not plan again")
	}
}

func TestHandleContextChanged_WhenOnlyPinsChangeInTreeMode_ShouldRenderPinMarker(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.logs"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	// Fresh plan builds the tree with no pins.
	p.list.SetItems(p.summary.Changes, 0)

	// User pins the resource: Context gains the pin and the app fires a
	// pins-only ContextChangedEvent.
	h.Ctx.Pins = []string{"aws_s3_bucket.logs"}
	p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev:   &sdk.Context{Pins: nil},
		Next:   &sdk.Context{Pins: []string{"aws_s3_bucket.logs"}},
		Reason: sdk.ContextPinsChanged,
	})

	view := p.View(80, 24)
	if !strings.Contains(view, "[*]") {
		t.Errorf("tree-mode view after pin toggle should show [*] pin marker, got:\n%s", view)
	}
}

func TestHandleContextChanged_WhenOnlyPinsChangeWithPinnedOnly_ShouldRefilter(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	// Both pinned: the pinned-only view shows both rows.
	h.Ctx.Pins = []string{"aws_s3_bucket.a", "aws_s3_bucket.b"}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyCtrlP)
	if len(p.list.Shown()) != 2 {
		t.Fatalf("precondition: pinned-only view should show 2 rows, got %d", len(p.list.Shown()))
	}

	// User unpins b; the app fires a pins-only ContextChangedEvent.
	h.Ctx.Pins = []string{"aws_s3_bucket.a"}
	p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev:   &sdk.Context{Pins: []string{"aws_s3_bucket.a", "aws_s3_bucket.b"}},
		Next:   &sdk.Context{Pins: []string{"aws_s3_bucket.a"}},
		Reason: sdk.ContextPinsChanged,
	})

	if len(p.list.Shown()) != 1 {
		t.Fatalf("pinned-only view should refilter to 1 row after unpin, got %d", len(p.list.Shown()))
	}
	if p.list.Shown()[0].Resource.Address != "aws_s3_bucket.a" {
		t.Errorf("remaining row = %q, want aws_s3_bucket.a", p.list.Shown()[0].Resource.Address)
	}
}

// The App's unpin of addresses the plan no longer changes leaves the plan and its
// assessment current, held or pending, and shows every change of that plan.
func TestHandleContextChanged_GivenPrunedPinsWithPinnedOnly_ShouldStayCurrentAndShowEveryChange(t *testing.T) {
	for _, tc := range []struct {
		name string
		held *sdk.PolicyAssessment
	}{
		{"held assessment", &sdk.PolicyAssessment{Status: sdk.AssessmentComplete}},
		{"pending assessment", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
				Changes: []sdk.PlanChange{
					{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionCreate},
					{Resource: sdk.Resource{Address: "aws_s3_bucket.b"}, Action: sdk.ActionCreate},
				},
				ToCreate: 2,
			}})
			h.Ctx.Pins = []string{"aws_s3_bucket.a", "aws_s3_bucket.unchanged"}
			pressList(p, tea.KeyCtrlP)
			p.list.SetFilter("bucket.a")
			if len(p.list.Shown()) != 1 {
				t.Fatalf("precondition: the filtered pinned-only view should show 1 row, got %d", len(p.list.Shown()))
			}
			if tc.held != nil {
				p.setAssessment(tc.held)
			}
			p.assessing = tc.held == nil

			h.Ctx.Pins = []string{"aws_s3_bucket.a"}
			p.HandleContextChanged(sdk.ContextChangedEvent{
				Prev:   &sdk.Context{Pins: []string{"aws_s3_bucket.a", "aws_s3_bucket.unchanged"}},
				Next:   &sdk.Context{Pins: []string{"aws_s3_bucket.a"}},
				Reason: sdk.ContextPinsPruned,
			})

			if p.assessment != tc.held {
				t.Errorf("assessment = %v after the plan's own prune, want %v", p.assessment, tc.held)
			}
			if p.assessing != (tc.held == nil) {
				t.Errorf("assessing = %v after the plan's own prune, want %v", p.assessing, tc.held == nil)
			}
			if p.list.PinnedOnly() || p.list.Filter() != "" || len(p.list.Shown()) != 2 {
				t.Errorf("pinnedOnly=%v filter=%q rows=%v, want every change without a filter", p.list.PinnedOnly(), p.list.Filter(), p.list.Shown())
			}
			if findApplyRequest(p.requestApply()) == nil {
				t.Error("no apply request after the plan's own prune, want the plan current")
			}
		})
	}
}

// Pins the plan ran with can be gone from the screen, so a plan with targets
// names its scope itself.
func TestView_GivenPlanWithChanges_ShouldLabelATargetedRun(t *testing.T) {
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionUpdate}}, ToUpdate: 1}
	for _, tc := range []struct {
		name   string
		pins   []string
		input  Input
		left   []string
		filter string
		want   bool
	}{
		{"every pin pruned", []string{"aws_s3_bucket.gone"}, Input{}, nil, "", true},
		{"pin left", []string{"aws_s3_bucket.a"}, Input{}, []string{"aws_s3_bucket.a"}, "", true},
		{"-target flag", nil, Input{Targets: []string{"aws_s3_bucket.a"}}, nil, "", true},
		{"filter hides every change", []string{"aws_s3_bucket.gone"}, Input{}, nil, "nomatch", true},
		{"whole infrastructure", nil, Input{}, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Pins = tc.pins
			p.Activate(tc.input)
			p.Update(PlanResultMsg{Summary: summary})
			h.Ctx.Pins = tc.left
			p.list.SetFilter(tc.filter)

			view := p.View(120, 40)

			if got := strings.Contains(view, "[targeted]"); got != tc.want {
				t.Fatalf("[targeted] shown = %v, want %v:\n%s", got, tc.want, view)
			}
		})
	}
}

// A targeted plan says nothing about the resources outside its targets, and the
// App unpins the targets of a clean one, so the view must carry the scope.
func TestView_GivenCleanTargetedPlan_ShouldNotClaimTheInfrastructureIsUpToDate(t *testing.T) {
	for _, tc := range []struct {
		name string
		pins []string
		want string
	}{
		{"targeted", []string{"aws_s3_bucket.a"}, "No changes to the targeted resources"},
		{"whole infrastructure", nil, "Infrastructure is up-to-date"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Pins = tc.pins
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
			h.Ctx.Pins = nil
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextPinsPruned})

			view := p.View(120, 40)

			if !strings.Contains(view, tc.want) {
				t.Fatalf("view = %q, want %q", view, tc.want)
			}
			if tc.pins != nil && strings.Contains(view, "Infrastructure is up-to-date") {
				t.Fatalf("a targeted plan claims the whole infrastructure: %q", view)
			}
		})
	}
}

func TestView_GivenALoadedPlan_ShouldSayItIsTargetedOnlyWhenIncomplete(t *testing.T) {
	const verdict = "No changes to the targeted resources. Other resources may have changes."
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionUpdate}}
	for _, tc := range []struct {
		name    string
		summary *sdk.PlanSummary
		input   Input
		want    string
	}{
		{"incomplete and clean", &sdk.PlanSummary{Preseeded: true, Incomplete: true}, Input{}, verdict},
		{"incomplete with a change", &sdk.PlanSummary{Preseeded: true, Incomplete: true, Changes: changes, ToUpdate: 1}, Input{}, "[targeted]"},
		{"complete and clean", &sdk.PlanSummary{Preseeded: true}, Input{Targets: []string{"aws_s3_bucket.a"}}, "Infrastructure is up-to-date"},
		{"complete with a change", &sdk.PlanSummary{Preseeded: true, Changes: changes, ToUpdate: 1}, Input{Targets: []string{"aws_s3_bucket.a"}}, "aws_s3_bucket.a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(tc.input)
			p.Update(PlanResultMsg{Summary: tc.summary})

			view := ansi.Strip(p.View(120, 40))

			if !strings.Contains(view, tc.want) {
				t.Fatalf("view = %q, want %q", view, tc.want)
			}
			if !tc.summary.Incomplete && (strings.Contains(view, "[targeted]") || strings.Contains(view, verdict)) {
				t.Fatalf("a complete loaded plan is called targeted: %q", view)
			}
		})
	}
}

func TestHandleContextChanged_WhenNextNil_ShouldBeNoOp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged with nil Next returned non-nil cmd")
	}
	if p.status != sdk.StatusDone {
		t.Error("status mutated on nil Next")
	}
}

var _ sdk.StderrEmitter = (*Plugin)(nil)

// drainActivate executes the Activate cmd batch and feeds every plan result
// message back through Update, returning the settled plugin.
func drainActivate(t *testing.T, p *Plugin, input Input) *Plugin {
	t.Helper()
	cmd := p.Activate(input)
	if cmd == nil {
		t.Fatal("Activate returned nil cmd")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	updated := p
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		switch m := sub().(type) {
		case PlanResultMsg:
			res, _ := updated.Update(m)
			updated = res.(*Plugin)
		case planJSONMsg:
			res, _ := updated.Update(m)
			updated = res.(*Plugin)
		}
	}
	return updated
}

func TestStderr_WhenPlanFailed_ShouldEmitErrMsg(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return nil, errors.New("plan failed")
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{})

	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	if got := string(p.Stderr()); got != "plan failed\n" {
		t.Errorf("Stderr() = %q, want %q", got, "plan failed\n")
	}
}

func TestStderr_WhenPlanSucceeded_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{}}, nil
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{})

	if p.status != sdk.StatusDone {
		t.Fatalf("status = %v, want sdk.StatusDone", p.status)
	}
	if got := p.Stderr(); got != nil {
		t.Errorf("Stderr() on success = %q, want nil", got)
	}
}

func TestExitCode_WhenPlanFailed_ShouldReturnOne(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return nil, errors.New("plan failed")
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: false})

	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() on failure = %d, want 1", got)
	}
}

func TestExitCode_WhenPlanFailedInJSONMode_ShouldReturnOne(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return nil, nil, errors.New("plan-json failed")
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: true})

	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() on JSON-mode failure = %d, want 1", got)
	}
}

// A saved plan holds variable values in plaintext, so the temp plan file a run
// wrote must not outlive the program (ADR-0020).
func TestShutdown_GivenATempPlanFile_ShouldRemoveItFromDisk(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.Activate(Input{JSON: true})
	planPath := p.planFile.Path()
	if err := os.WriteFile(planPath, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	sdk.Plugin(p).(sdk.Shutdowner).Shutdown()

	if _, err := os.Stat(planPath); !os.IsNotExist(err) {
		t.Errorf("plan file still exists at %q after Shutdown; err=%v", planPath, err)
	}
}

func TestShutdown_GivenAUserPlanFile_ShouldKeepIt(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	planPath := filepath.Join(t.TempDir(), "user.tfplan")
	if err := os.WriteFile(planPath, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.planFile = sdk.NewUserPlanFile(planPath)

	p.Shutdown()

	if _, err := os.Stat(planPath); err != nil {
		t.Errorf("user plan file removed by Shutdown; err=%v", err)
	}
}

// Each re-plan allocates a new plan file; the superseded temp file holds
// variable values in plaintext and must not linger in $TMPDIR (issue #95).
func TestActivate_GivenAPriorPlanFile_WhenReplanning_ShouldRemoveOnlySupersededTempFile(t *testing.T) {
	tests := []struct {
		name          string
		prior         func(path string) sdk.PlanFile
		wantPriorGone bool
	}{
		{"temp plan file is removed", sdk.NewTempPlanFile, true},
		{"user plan file is kept", sdk.NewUserPlanFile, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			svc := &sdktest.MockService{
				PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
					if err := os.WriteFile(opts.PlanFile, []byte("plan-bytes"), 0o600); err != nil {
						return nil, err
					}
					return &sdk.PlanSummary{}, nil
				},
			}
			p := newTestPlugin(svc)
			priorPath := filepath.Join(t.TempDir(), "prior.tfplan")
			if err := os.WriteFile(priorPath, []byte("plan-bytes"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.planFile = tt.prior(priorPath)

			p = drainActivate(t, p, Input{})

			newPath := p.planFile.Path()
			if newPath == priorPath {
				t.Fatalf("re-plan reused plan file path %q, want a new one", newPath)
			}
			_, priorErr := os.Stat(priorPath)
			if gone := os.IsNotExist(priorErr); gone != tt.wantPriorGone {
				t.Errorf("prior plan file removed = %v, want %v (err=%v)", gone, tt.wantPriorGone, priorErr)
			}
			if _, err := os.Stat(newPath); err != nil {
				t.Errorf("new plan file missing after re-plan; err=%v", err)
			}
		})
	}
}

// TestPlugin_WhenRunSettles_ShouldKeepASingleListFrame guards the q-leaves-Plan
// contract: the stack root is the list frame, so a second list frame on top
// makes the first q a no-op that only drops the duplicate.
func TestPlugin_WhenRunSettles_ShouldKeepASingleListFrame(t *testing.T) {
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}
	tests := []struct {
		name string
		json bool
		step func(p *Plugin)
	}{
		{
			name: "plan completed",
			step: func(p *Plugin) { p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}}) },
		},
		{
			name: "plan failed",
			step: func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) },
		},
		{
			name: "plan cancelled",
			step: func(p *Plugin) { p.Cancel() },
		},
		{
			name: "json run started",
			json: true,
			step: func(*Plugin) {},
		},
		{
			name: "json completed",
			json: true,
			step: func(p *Plugin) {
				p.Update(planJSONMsg{Summary: &sdk.PlanSummary{}, Data: []byte(`{"resource_changes":[]}`)})
			},
		},
		{
			name: "json failed",
			json: true,
			step: func(p *Plugin) { p.Update(planJSONMsg{Err: errors.New("boom")}) },
		},
		{
			name: "json unreadable",
			json: true,
			step: func(p *Plugin) { p.Update(planJSONMsg{Data: []byte("not json"), Err: errors.New("not a plan")}) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			p.Activate(Input{JSON: tt.json})
			tt.step(p)

			if got := p.Stack().Depth(); got != 1 {
				t.Errorf("Stack().Depth() = %d, want 1", got)
			}
			if id := p.Stack().Peek().ID(); id != "list" {
				t.Errorf("top frame = %q, want list", id)
			}
		})
	}
}

// TestPlugin_WhenStaleReplanEndsWithoutAPlan_ShouldReplanInsteadOfApplying
// guards #176: a failed or cancelled replan leaves planFile pointing at a path
// terraform never wrote, so the next apply request must plan again rather than
// hand that path to Apply.
func TestPlugin_WhenStaleReplanEndsWithoutAPlan_ShouldReplanInsteadOfApplying(t *testing.T) {
	tests := []struct {
		name string
		end  func(p *Plugin)
	}{
		{name: "error", end: func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) }},
		{name: "cancel", end: func(p *Plugin) { p.Cancel() }},
	}
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}
	for _, tt := range tests {
		for _, request := range []string{"requestApply", "requestAutoApply"} {
			t.Run(tt.name+"/"+request, func(t *testing.T) {
				svc := &sdktest.MockService{
					PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
						return &sdk.PlanSummary{Changes: changes}, nil
					},
				}
				p, h := newTestPluginWithHarness(svc)
				p.planFile = sdk.NewTempPlanFile("/tmp/tfui-stale.tfplan")
				p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})
				h.InvalidatePlan()

				p.requestAutoApply()
				tt.end(p)
				if p.status != sdk.StatusError {
					t.Fatalf("status = %v after the replan ended, want Error", p.status)
				}

				apply := p.requestApply
				if request == "requestAutoApply" {
					apply = p.requestAutoApply
				}
				cmd := apply()
				if cmd == nil {
					t.Fatalf("%s() after a replan that produced no plan returned nil cmd, want a replan", request)
				}
				if p.status != sdk.StatusLoading {
					t.Errorf("status = %v, want Loading: the request must replan", p.status)
				}
				drainAndAssertNoApply(t, cmd)
			})
		}
	}
}

func TestHints_GivenATree_ShouldOfferCollapseOnlyWithModules(t *testing.T) {
	for address, want := range map[string]bool{"aws_instance.web": false, "module.vpc.aws_vpc.main": true} {
		t.Run(address, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			p.status = sdk.StatusDone
			pressList(p, tea.KeyCtrlT)
			p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: address}, Action: sdk.ActionCreate}}}
			p.list.SetItems(p.summary.Changes, 0)

			if got := hasHint(p.stack.Hints(), "["); got != want {
				t.Errorf("hints = %v, want [ offered: %t", p.stack.Hints(), want)
			}
		})
	}
}

func TestListFrame_WhenEnterPressedWhileIdle_ShouldPlan(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})

	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("cmd = %t, status = %v; want a plan to run", cmd != nil, p.Status())
	}
}

func TestPlugin_Reopen_ShouldPlanOnlyWithoutACurrentPlan(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(p *Plugin, h *sdktest.PluginDepsHarness)
		plans   bool
	}{
		"current": {func(*Plugin, *sdktest.PluginDepsHarness) {}, false},
		"pinned":  {func(_ *Plugin, h *sdktest.PluginDepsHarness) { h.InvalidatePlan() }, false},
		"invalidated": {func(p *Plugin, h *sdktest.PluginDepsHarness) {
			h.InvalidatePlan()
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
		}, true},
		"failed": {func(p *Plugin, _ *sdktest.PluginDepsHarness) {
			p.Update(PlanResultMsg{Err: errors.New("plan failed")})
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
			tc.prepare(p, h)

			cmd := p.Reopen()

			if cmd == nil {
				t.Fatal("Reopen() = nil, want an assessment or a plan")
			}
			if got := p.Status() == sdk.StatusLoading; got != tc.plans {
				t.Errorf("plan started = %t, want %t", got, tc.plans)
			}
		})
	}
}

const (
	failedPlanNotice = "Plan failed: terraform hit an error, so changes may be missing."
	failedPlanReason = "terraform cannot apply a plan that failed"
)

// erroredSummary is a loaded plan that failed, as terraform writes one: errored and incomplete.
func erroredSummary(addresses ...string) *sdk.PlanSummary {
	summary := &sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true}
	for _, address := range addresses {
		summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionCreate})
		summary.ToCreate++
	}
	return summary
}

func TestView_GivenALoadedPlanThatFailed_ShouldSaySoAndNeverCallItTargetedOrUpToDate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		summary *sdk.PlanSummary
		input   Input
		filter  string
		height  int
		shown   string
	}{
		{"no changes", erroredSummary(), Input{}, "", 40, ""},
		{"no changes, -target", erroredSummary(), Input{Targets: []string{"aws_s3_bucket.a"}}, "", 40, ""},
		{"one change", erroredSummary("aws_s3_bucket.a"), Input{}, "", 40, "aws_s3_bucket.a"},
		{"one change, -target", erroredSummary("aws_s3_bucket.a"), Input{Targets: []string{"aws_s3_bucket.a"}}, "", 40, "aws_s3_bucket.a"},
		{"filter hides the change", erroredSummary("aws_s3_bucket.a"), Input{}, "nomatch", 40, "No matching changes."},
		{"short pane", erroredSummary("aws_s3_bucket.a", "aws_s3_bucket.b"), Input{}, "", 3, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(tc.input)
			p.Update(PlanResultMsg{Summary: tc.summary})
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(120, tc.height))

			for _, want := range []string{failedPlanNotice, tc.shown} {
				if !strings.Contains(view, want) {
					t.Errorf("view lacks %q:\n%s", want, view)
				}
			}
			for _, unwanted := range []string{"[targeted]", "targeted resources", "up-to-date"} {
				if strings.Contains(view, unwanted) {
					t.Errorf("view says %q:\n%s", unwanted, view)
				}
			}
		})
	}
}

func TestView_GivenALoadedPlanThatFailed_ShouldKeepTheRowBadgesWithoutAnOverallRisk(t *testing.T) {
	for _, tc := range []struct {
		filter, want string
	}{
		{"", "aws_db_instance.main [HIGH]"},
		{"nomatch", "No matching changes."},
	} {
		t.Run("filter "+tc.filter, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: erroredSummary("aws_db_instance.main")})
			assessment := classifiedAt(sdk.RiskHigh)
			p.assessing = false
			p.setAssessment(&assessment)
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(120, 40))

			if !strings.Contains(view, tc.want) {
				t.Errorf("view lacks %q:\n%s", tc.want, view)
			}
			if strings.Contains(view, "Overall risk") {
				t.Errorf("view rates the whole plan:\n%s", view)
			}
		})
	}
}

func TestView_GivenAFailedPlanInAShortPane_ShouldKeepThatItFailed(t *testing.T) {
	const (
		failed = "Plan failed: "
		none   = "No matching changes."
	)
	for _, tc := range []struct {
		name          string
		width, height int
		filter        string
		want          []string
	}{
		{"filter matching nothing", 80, 3, "xyz", []string{failed, "ᗊ: xyz", none}},
		{"narrow, filter matching nothing", 40, 3, "xyz", []string{failed, "ᗊ: xyz", none}},
		{"filter matching", 80, 3, "terraform", []string{failed, "ᗊ: terraform", "terraform_data.a"}},
		{"narrow, filter matching", 40, 3, "terraform", []string{failed, "ᗊ: terraform", "terraform_data.a"}},
		{"narrow with room for the whole notice", 40, 4, "terraform", []string{failed, "changes may be missing.", "ᗊ: terraform", "terraform_data.a"}},
		{"2 rows, filter matching nothing", 40, 2, "xyz", []string{failed, "ᗊ: xyz"}},
		{"2 rows, no filter", 40, 2, "", []string{failed, "terraform_data.a"}},
		{"1 row, filter matching nothing", 80, 1, "xyz", []string{failed}},
		{"1 row, filter matching", 80, 1, "terraform", []string{failed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true, ToCreate: 1,
				Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "terraform_data.a"}, Action: sdk.ActionCreate}}}})
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(tc.width, tc.height))
			rows := strings.Split(view, "\n")

			if len(rows) != len(tc.want) {
				t.Fatalf("drew %d rows, want %d:\n%s", len(rows), len(tc.want), view)
			}
			for i, want := range tc.want {
				if !strings.Contains(rows[i], want) || ansi.StringWidth(rows[i]) > tc.width {
					t.Errorf("row %d = %q, want %q within %d cells", i+1, rows[i], want, tc.width)
				}
			}
		})
	}
}
