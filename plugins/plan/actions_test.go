package plan

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newPlanPluginWithChanges(changes []sdk.PlanChange) (*Plugin, *sdktest.PluginDepsHarness) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.summary = &sdk.PlanSummary{Changes: changes}
	p.filtered = changes
	p.rebuildTree()
	return p, h
}

func TestActionTargets_WhenNoPins_ShouldReturnCursorAddress(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	targets := p.actionTargets()
	if len(targets) != 1 || targets[0] != "aws_instance.a" {
		t.Errorf("expected [aws_instance.a], got %v", targets)
	}
}

func TestActionTargets_WhenPinsExist_ShouldReturnPinnedAddresses(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
		{Resource: sdk.Resource{Address: "aws_instance.c"}},
	}
	p, h := newPlanPluginWithChanges(changes)
	h.Ctx.Pins = []string{"aws_instance.b", "aws_instance.c"}

	targets := p.actionTargets()
	if len(targets) != 2 {
		t.Errorf("expected 2 pinned targets, got %d", len(targets))
	}
}

func TestActionTargets_WhenEmptyList_ShouldReturnNil(t *testing.T) {
	p, _ := newPlanPluginWithChanges(nil)

	targets := p.actionTargets()
	if targets != nil {
		t.Errorf("expected nil targets for empty list, got %v", targets)
	}
}

func TestBuildActionFrame_WhenSingleTarget_ShouldUseAddressAsTitle(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	if frame.ID() != "actions" {
		t.Errorf("expected frame ID 'actions', got %q", frame.ID())
	}
}

func TestBuildActionFrame_WhenMultiplePins_ShouldShowPinnedCount(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
	}
	p, h := newPlanPluginWithChanges(changes)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}

	frame := p.buildActionFrame(true)
	view := frame.View(80, 20)
	if view == "" {
		t.Error("expected non-empty view from action frame")
	}
}

func TestBuildActionFrame_ShouldHaveApplyAction(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if result != nil {
		t.Error("expected frame to pop after action key")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd from apply handler")
	}
	msg := cmd()
	if _, ok := msg.(ApplyRequestMsg); !ok {
		t.Errorf("expected ApplyRequestMsg, got %T", msg)
	}
}

func TestBuildActionFrame_ShouldHaveAutoApplyAction(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if result != nil {
		t.Error("expected frame to pop after action key")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd from auto-apply handler")
	}
	msg := cmd()
	req, ok := msg.(ApplyRequestMsg)
	if !ok {
		t.Errorf("expected ApplyRequestMsg, got %T", msg)
	} else if !req.AutoApprove {
		t.Errorf("expected AutoApprove=true on auto-apply emission")
	}
}

func TestBuildActionFrame_ShouldHaveTaintAction(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if result != nil {
		t.Error("expected frame to pop after action key")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd from taint handler")
	}
	msg := cmd()
	if taintMsg, ok := msg.(sdk.TaintRequestMsg); !ok {
		t.Errorf("expected TaintRequestMsg, got %T", msg)
	} else if len(taintMsg.Addresses) != 1 || taintMsg.Addresses[0] != "aws_instance.web" {
		t.Errorf("expected [aws_instance.web], got %v", taintMsg.Addresses)
	}
}

func TestBuildActionFrame_ShouldHaveUntaintAction(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	result, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if result != nil {
		t.Error("expected frame to pop after action key")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd from untaint handler")
	}
	msg := cmd()
	if untaintMsg, ok := msg.(sdk.UntaintRequestMsg); !ok {
		t.Errorf("expected UntaintRequestMsg, got %T", msg)
	} else if len(untaintMsg.Addresses) != 1 || untaintMsg.Addresses[0] != "aws_instance.web" {
		t.Errorf("expected [aws_instance.web], got %v", untaintMsg.Addresses)
	}
}

func TestBuildActionFrame_WhenEsc_ShouldPopFrame(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.web"}},
	}
	p, _ := newPlanPluginWithChanges(changes)

	frame := p.buildActionFrame(false)
	result, _ := frame.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if result != nil {
		t.Error("expected nil frame (pop) on esc")
	}
}

func TestBuildActionFrame_WhenBatchWithPins_ShouldTargetAllPinned(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
	}
	p, h := newPlanPluginWithChanges(changes)
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}

	frame := p.buildActionFrame(true)
	_, cmd := frame.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd from batch taint")
	}
	msg := cmd()
	taintMsg, ok := msg.(sdk.TaintRequestMsg)
	if !ok {
		t.Fatalf("expected TaintRequestMsg, got %T", msg)
	}
	if len(taintMsg.Addresses) != 2 {
		t.Errorf("expected 2 addresses in batch taint, got %d", len(taintMsg.Addresses))
	}
}

// newPartlyHiddenPlan returns a current plan whose pinned-only view, when
// pinnedOnly is set, hides the dependency its saved plan also changes.
func newPartlyHiddenPlan(t *testing.T, pinnedOnly bool) *Plugin {
	t.Helper()
	p, h := newPlanPluginWithChanges([]sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "aws_iam_role.dependency"}, Action: sdk.ActionUpdate},
	})
	h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}
	if pinnedOnly {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
		if strings.Contains(p.View(120, 40), "aws_iam_role.dependency") {
			t.Fatal("setup: the pinned-only view shows the dependency")
		}
	}
	return p
}

func pressKeys(p *Plugin, keys string) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		cmd = p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	}
	return cmd
}

func assertAppliesSavedPlan(t *testing.T, p *Plugin, cmd tea.Cmd, autoApprove bool) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no apply request")
	}
	req, ok := cmd().(ApplyRequestMsg)
	if !ok || req.PlanFile != p.planFile.Path() || req.AutoApprove != autoApprove || p.Busy() {
		t.Fatalf("request=%+v busy=%v, want an apply of %s with AutoApprove=%v and no replan", req, p.Busy(), p.planFile.Path(), autoApprove)
	}
}

// Apply runs the whole saved plan and its confirmation does not list the
// changes, so a request made while the pinned-only view hides some shows them
// first.
func TestApplyRequest_GivenPinnedOnlyViewHidesAChange_ShouldShowItFirstThenApplyTheSavedPlan(t *testing.T) {
	for _, keys := range []string{"A", "a", "!A", "!a"} {
		t.Run(keys, func(t *testing.T) {
			p := newPartlyHiddenPlan(t, true)
			planFile := p.planFile

			if cmd := pressKeys(p, keys); cmd != nil {
				t.Fatalf("the first request returned %T, want nothing applied", cmd())
			}
			if view := p.View(120, 40); !strings.Contains(view, "aws_iam_role.dependency") || strings.Contains(view, "[pinned]") {
				t.Fatalf("the first request did not show every change:\n%s", view)
			}

			assertAppliesSavedPlan(t, p, pressKeys(p, keys), strings.HasSuffix(keys, "A"))
			if p.planFile != planFile {
				t.Fatal("the plan file changed between the two requests")
			}
		})
	}
}

func TestApplyRequest_GivenNothingHiddenByThePinnedOnlyView_ShouldApplyAtOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T) *Plugin
	}{
		{"every change listed", func(t *testing.T) *Plugin { return newPartlyHiddenPlan(t, false) }},
		{"every change pinned", func(*testing.T) *Plugin {
			p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a"}}})
			h.Ctx.Pins = []string{"aws_instance.a"}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
			return p
		}},
		{"text filter", func(t *testing.T) *Plugin {
			p := newPartlyHiddenPlan(t, false)
			p.SetFilter("instance.a")
			return p
		}},
	} {
		for _, keys := range []string{"A", "!A"} {
			t.Run(tc.name+" "+keys, func(t *testing.T) {
				p := tc.setup(t)
				assertAppliesSavedPlan(t, p, pressKeys(p, keys), true)
			})
		}
	}
}

func TestBuildActionFrame_Title_ShouldSayWhatAnApplyCovers(t *testing.T) {
	current := newPartlyHiddenPlan(t, true)
	stale := newPartlyHiddenPlan(t, false)
	stale.stale = true
	single, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a"}}})
	h.Ctx.Pins = []string{"aws_instance.a"}
	for _, tc := range []struct {
		name   string
		plugin *Plugin
		want   []string
	}{
		{"current plan", current, []string{"2 pinned resources", "apply runs the whole plan: 3 changes"}},
		{"single change", single, []string{"aws_instance.a", "apply runs the whole plan: 1 change "}},
		{"stale plan", stale, []string{"2 pinned resources", "apply plans again first"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := tc.plugin.buildActionFrame(true).View(100, 20)
			for _, want := range tc.want {
				if !strings.Contains(view, want) {
					t.Errorf("palette is missing %q:\n%s", want, view)
				}
			}
		})
	}
}
