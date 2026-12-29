package plan

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newPlanPluginWithChanges(changes []sdk.PlanChange) (*Plugin, *sdktest.PluginDepsHarness) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})
	p.assessing, p.pending = false, 0 // no test here answers the request, which takes a row of the view until then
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
func newPartlyHiddenPlan(t *testing.T, pinnedOnly bool) (*Plugin, *sdktest.PluginDepsHarness) {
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
	return p, h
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
// changes, so a request made while the list leaves some out shows them first.
func TestApplyRequest_GivenTheListLeavesOutAChange_ShouldShowItFirstThenApplyTheSavedPlan(t *testing.T) {
	const hidden = "module.db.aws_iam_role.dependency"
	collapse := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}}
	both, tree := []bool{false, true}, []bool{true}
	for _, tc := range []struct {
		name      string
		treeModes []bool
		hide      []tea.KeyMsg
	}{
		{"pinned only", both, []tea.KeyMsg{{Type: tea.KeyCtrlP}}},
		{"action filter", both, filterKeys("~")},
		{"address filter", both, filterKeys("instance")},
		{"filter without matches", both, filterKeys("+")},
		{"pinned only and filter", both, append([]tea.KeyMsg{{Type: tea.KeyCtrlP}}, filterKeys("instance.a")...)},
		{"collapsed module", tree, []tea.KeyMsg{collapse}},
		{"filter and collapsed module", tree, append(filterKeys("db"), collapse)},
	} {
		for _, treeMode := range tc.treeModes {
			for _, keys := range []string{"A", "a", "!A", "!a"} {
				t.Run(fmt.Sprintf("%s tree=%v %s", tc.name, treeMode, keys), func(t *testing.T) {
					p, h := newPlanPluginWithChanges([]sdk.PlanChange{
						{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionUpdate},
						{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionUpdate},
						{Resource: sdk.Resource{Address: hidden}, Action: sdk.ActionDelete},
					})
					h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}
					if treeMode {
						p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
					}
					for _, key := range tc.hide {
						p.stack.Update(key)
					}
					if strings.Contains(p.View(120, 40), "dependency") {
						t.Fatalf("setup: the list shows %s", hidden)
					}
					planFile := p.planFile

					if cmd := pressKeys(p, keys); cmd != nil {
						t.Fatalf("the first request returned %T, want nothing applied", cmd())
					}
					if !p.list.ShowsAll(changedAddresses(p.summary.Changes)) {
						t.Fatal("the first request left a change without a row")
					}
					view := p.View(120, 40)
					for _, want := range []string{"dependency", "instance"} {
						if !strings.Contains(view, want) {
							t.Fatalf("the first request did not show %q:\n%s", want, view)
						}
					}
					if strings.Contains(view, "[pinned]") || strings.Contains(view, "ᗊ") {
						t.Fatalf("the first request left a filter on:\n%s", view)
					}

					assertAppliesSavedPlan(t, p, pressKeys(p, keys), strings.HasSuffix(keys, "A"))
					if p.planFile != planFile {
						t.Fatal("the plan file changed between the two requests")
					}
				})
			}
		}
	}
}

func TestApplyRequest_GivenAFilterHidingOneOfTwoChangesAtAnAddress_ShouldShowItFirst(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "aws_instance.a", Deposed: "00000001"}, Action: sdk.ActionDelete},
	})
	for _, key := range filterKeys("~") {
		p.stack.Update(key)
	}

	if cmd := pressKeys(p, "A"); cmd != nil {
		t.Fatalf("the first request returned %T, want nothing applied", cmd())
	}

	assertAppliesSavedPlan(t, p, pressKeys(p, "A"), true)
}

// filterKeys types query in the filter prompt and closes it with Esc, which
// keeps the filter.
func filterKeys(query string) []tea.KeyMsg {
	keys := []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune{'/'}}}
	for _, r := range query {
		keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return append(keys, tea.KeyMsg{Type: tea.KeyEsc})
}

func TestApplyRequest_GivenTheListShowsEveryChange_ShouldApplyAtOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T) *Plugin
	}{
		{"every change listed", func(t *testing.T) *Plugin {
			p, _ := newPartlyHiddenPlan(t, false)
			return p
		}},
		{"every change pinned", func(*testing.T) *Plugin {
			p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a"}}})
			h.Ctx.Pins = []string{"aws_instance.a"}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
			return p
		}},
		{"filter that matches every change", func(t *testing.T) *Plugin {
			p, _ := newPartlyHiddenPlan(t, false)
			for _, key := range filterKeys("~") {
				p.stack.Update(key)
			}
			return p
		}},
		{"expanded tree", func(*testing.T) *Plugin {
			p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "module.db.aws_instance.a"}}})
			h.Ctx.Pins = []string{"module.db.aws_instance.a"}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
			pressKeys(p, "]")
			return p
		}},
	} {
		for _, keys := range []string{"A", "a", "!A", "!a"} {
			t.Run(tc.name+" "+keys, func(t *testing.T) {
				p := tc.setup(t)
				assertAppliesSavedPlan(t, p, pressKeys(p, keys), strings.HasSuffix(keys, "A"))
			})
		}
	}
}

// The palette opens on any plan that has pins and does not run, for taint and untaint. It offers
// apply only where the list keys apply.
func TestBuildActionFrame_GivenAPlanTheListCannotApply_ShouldOfferOnlyTaintAndUntaint(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T) *Plugin
	}{
		{"clean plan", func(*testing.T) *Plugin {
			p, h := newPlanPluginWithChanges(nil)
			h.Ctx.Pins = []string{"aws_instance.a", "aws_instance.b"}
			return p
		}},
		{"failed plan", func(t *testing.T) *Plugin {
			p, _ := newPartlyHiddenPlan(t, false)
			p.Update(PlanResultMsg{Err: errors.New("boom")})
			return p
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.setup(t)
			for _, key := range "aA" {
				pressKeys(p, "!")
				if id := p.stack.Peek().ID(); id != "actions" {
					t.Fatalf("setup: frame %q is open, want the palette", id)
				}
				if view := p.View(100, 20); strings.Contains(view, "apply") {
					t.Fatalf("the palette offers an apply:\n%s", view)
				}
				if cmd := pressKeys(p, string(key)); cmd != nil || p.stack.Peek().ID() != "actions" {
					t.Fatalf("%q acted on the palette, want it ignored", key)
				}
				p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
			}

			for _, key := range "tT" {
				pressKeys(p, "!")
				cmd := pressKeys(p, string(key))
				if cmd == nil {
					t.Fatalf("%q returned nothing, want a request for the pins", key)
				}
				switch msg := cmd().(type) {
				case sdk.TaintRequestMsg:
				case sdk.UntaintRequestMsg:
				default:
					t.Fatalf("%q returned %T, want taint or untaint", key, msg)
				}
			}
		})
	}
}

func TestPlanPalette_GivenNoListOnTheScreen_ShouldRequestEveryPin(t *testing.T) {
	pins := twentyPins()
	var changes []sdk.PlanChange
	for _, address := range pins {
		changes = append(changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}})
	}
	for _, screen := range []struct {
		name  string
		leave func(p *Plugin)
	}{
		{"no plan yet", func(p *Plugin) { p.reset() }},
		{"failed plan", func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) }},
		{"cancelled plan", func(p *Plugin) { p.Refresh(); p.Cancel() }},
	} {
		t.Run(screen.name, func(t *testing.T) {
			p, h := newPlanPluginWithChanges(changes)
			h.Ctx.Pins = pins
			screen.leave(p)

			taint := pressKeys(p, "!t")().(sdk.TaintRequestMsg)
			untaint := pressKeys(p, "!T")().(sdk.UntaintRequestMsg)

			if !slices.Equal(taint.Addresses, pins) || !slices.Equal(untaint.Addresses, pins) {
				t.Errorf("requested %q and %q, want every pin", taint.Addresses, untaint.Addresses)
			}
		})
	}
}

func TestBuildActionFrame_Title_ShouldSayWhatAnApplyCovers(t *testing.T) {
	current, _ := newPartlyHiddenPlan(t, true)
	stale, staleHarness := newPartlyHiddenPlan(t, false)
	staleHarness.InvalidatePlan()
	single, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a"}}})
	h.Ctx.Pins = []string{"aws_instance.a"}
	oneOutput := newOutputsPlugin(twoChanges(), "one")
	outputsOnly := newOutputsPlugin(nil, "one", "two")
	oneOfEach := newSectionsPlugin(twoChanges()[:1], []string{"one"}, sdk.ActionInvocation{Address: "action.a.b"})
	invocationsOnly := newSectionsPlugin(nil, nil, sdk.ActionInvocation{Address: "action.a.b"}, sdk.ActionInvocation{Address: "action.a.c"})
	oneDrift := newDriftPlugin(t, "local_file.a")
	driftAndOutput := newDriftPlugin(t, "local_file.a", "local_file.b")
	driftAndOutput.summary.Outputs = []sdk.OutputChange{{Name: "one", Action: sdk.ActionUpdate}}
	for _, plugin := range []*Plugin{oneOutput, outputsOnly, oneOfEach, invocationsOnly, oneDrift, driftAndOutput} {
		plugin.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	}
	for _, tc := range []struct {
		name   string
		plugin *Plugin
		want   []string
	}{
		{"one output", oneOutput, []string{"apply runs the whole plan: 2 changes, 1 output change "}},
		{"outputs only", outputsOnly, []string{"apply runs the whole plan: 0 changes, 2 output changes"}},
		{"one of each", oneOfEach, []string{"apply runs the whole plan: 1 change, 1 output change, 1 action to invoke"}},
		{"invocations only", invocationsOnly, []string{"apply runs the whole plan: 0 changes, 2 actions to invoke"}},
		{"one drift", oneDrift, []string{"apply runs the whole plan: 0 changes, 1 change outside Terraform to record "}},
		{"drift and an output", driftAndOutput, []string{"apply runs the whole plan: 0 changes, 2 changes outside Terraform to record, 1 output change"}},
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

func newPinnedPlan(t *testing.T) *Plugin {
	t.Helper()
	p, h := newPlanPluginWithChanges([]sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
	})
	h.Ctx.Pins = []string{"aws_instance.b"}
	return p
}

func TestBuildActionFrame_GivenOnePinAwayFromTheCursor_ShouldNameThePin(t *testing.T) {
	p := newPinnedPlan(t)

	pressKey(t, p, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	if view := p.View(100, 20); !strings.Contains(view, "aws_instance.b") || strings.Contains(view, "aws_instance.a") {
		t.Errorf("palette = %q, want the pin it acts on as the title", view)
	}
}

func TestCursorPosition_GivenListNotDrawn_ShouldReportNone(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"details": {Type: tea.KeyEnter},
		"palette": {Type: tea.KeyRunes, Runes: []rune{'!'}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPinnedPlan(t)
			pressKey(t, p, key)
			if cursor, total := p.CursorPosition(); cursor != 0 || total != 0 {
				t.Errorf("CursorPosition() = (%d, %d), want none", cursor, total)
			}
			pressKey(t, p, tea.KeyMsg{Type: tea.KeyEsc})
			if cursor, total := p.CursorPosition(); cursor != 1 || total != 2 {
				t.Errorf("back in the list: CursorPosition() = (%d, %d), want (1, 2)", cursor, total)
			}
		})
	}
}

func TestUpdate_GivenPinnedOnly_WhenReplanned_ShouldListOnlyPins(t *testing.T) {
	p := newPinnedPlan(t)
	summary := p.summary
	pressKey(t, p, tea.KeyMsg{Type: tea.KeyCtrlP})
	p.Refresh()

	p.Update(PlanResultMsg{Summary: summary})

	view := p.View(100, 20)
	if !strings.Contains(view, "[pinned]") || strings.Contains(view, "aws_instance.a") || !strings.Contains(view, "aws_instance.b") {
		t.Errorf("view = %q, want the pinned change alone", view)
	}
}

func TestHandleContextChanged_GivenFilterOpenInPinnedOnly_WhenPinsPruned_ShouldFilterEveryChange(t *testing.T) {
	for _, treeMode := range []bool{false, true} {
		t.Run(fmt.Sprintf("tree=%t", treeMode), func(t *testing.T) {
			p := newPinnedPlan(t)
			if treeMode {
				pressList(p, tea.KeyCtrlT)
			}
			pressKey(t, p, tea.KeyMsg{Type: tea.KeyCtrlP})
			pressKeys(p, "/aws")

			p.HandleContextChanged(sdk.ContextChangedEvent{Prev: p.GetCtx(), Next: p.GetCtx(), Reason: sdk.ContextPinsPruned})

			if !p.CapturesKeys() || p.Filter() != "aws" || p.list.PinnedOnly() || len(p.list.Shown()) != 2 {
				t.Errorf("CapturesKeys() = %t, Filter() = %q, pinnedOnly = %t, rows = %v; want the filter kept over every change", p.CapturesKeys(), p.Filter(), p.list.PinnedOnly(), p.list.Shown())
			}
		})
	}
}

func TestPalette_GivenPins_WhenBangPressed_ShouldOpenUnlessThePlanRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(p *Plugin)
		status  sdk.Status
		depth   int
	}{
		"list loaded": {func(*Plugin) {}, sdk.StatusDone, 2},
		"plan failed": {func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("plan failed")}) }, sdk.StatusError, 2},
		"plan runs again, log closed": {func(p *Plugin) {
			p.Refresh()
			p.stack.Clear()
		}, sdk.StatusLoading, 1},
		"log ended, result not in yet": {func(p *Plugin) {
			p.Refresh()
			p.stack.Update(frames.StreamDoneMsg{Stream: p.streamCh})
			p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
		}, sdk.StatusLoading, 1},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web"}}})
			h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
			tc.prepare(p)
			if p.Status() != tc.status || p.Stack().Depth() != 1 {
				t.Fatalf("setup: status = %v, stack depth = %d; want %v on the list", p.Status(), p.Stack().Depth(), tc.status)
			}

			pressKeys(p, "!")

			if got := p.Stack().Depth(); got != tc.depth {
				t.Errorf("stack depth = %d, want %d", got, tc.depth)
			}
		})
	}
}
