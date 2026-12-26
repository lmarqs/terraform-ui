package plan

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

// Apply runs the whole plan, so it first shows the change that the pinned-only
// view leaves out, here one that no pin selects.
func TestPlugin_GivenPinnedOnlyViewWithAPinWithoutInstanceKey_ShouldShowEveryChangeBeforeApply(t *testing.T) {
	for _, tc := range []struct {
		key         rune
		autoApprove bool
	}{
		{'a', false},
		{'A', true},
	} {
		t.Run(string(tc.key), func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			h.Ctx.Pins = []string{"aws_instance.web"}
			p.status = sdk.StatusDone
			p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
			p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.web[0]"}, Action: sdk.ActionUpdate},
				{Resource: sdk.Resource{Address: "aws_iam_role.web"}, Action: sdk.ActionUpdate},
			}, ToUpdate: 2}
			p.SetFilter("")

			p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

			if got := filteredAddresses(p); !slices.Equal(got, []string{"aws_instance.web[0]"}) {
				t.Errorf("pinned-only view lists %q, want the instance the pin selects", got)
			}

			press := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key}}
			cmd := p.stack.Update(press)

			if req := findApplyRequest(cmd); req != nil {
				t.Fatalf("first %c requested apply with changes hidden: %+v", tc.key, *req)
			}
			view := p.View(120, 40)
			for _, want := range []string{"aws_instance", "web[0]", "aws_iam_role"} {
				if !strings.Contains(view, want) {
					t.Errorf("view after the first %c lacks %q:\n%s", tc.key, want, view)
				}
			}
			if got := filteredAddresses(p); len(got) != 2 {
				t.Errorf("listed changes = %v, want both", got)
			}

			cmd = p.stack.Update(press)

			req := findApplyRequest(cmd)
			if req == nil {
				t.Fatalf("second %c requested no apply", tc.key)
			}
			if req.PlanFile != "/tmp/tfui-test.tfplan" || req.AutoApprove != tc.autoApprove {
				t.Errorf("request = {PlanFile: %q, AutoApprove: %v}, want the reviewed plan and %v", req.PlanFile, req.AutoApprove, tc.autoApprove)
			}
		})
	}
}

func TestPlugin_GivenAPinWithoutInstanceKey_ShouldMarkTheInstancesItSelects(t *testing.T) {
	for _, treeMode := range []bool{false, true} {
		p, h := newPlanPluginWithChanges([]sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web[0]"}, Action: sdk.ActionUpdate},
			{Resource: sdk.Resource{Address: "aws_iam_role.app"}, Action: sdk.ActionUpdate},
		})
		h.Ctx.Pins = []string{"aws_instance.web"}
		p.treeMode = treeMode
		p.SetFilter("")

		view := p.View(120, 40)

		for _, line := range strings.Split(view, "\n") {
			if strings.Contains(line, "web[0]") && !strings.Contains(line, "[*]") {
				t.Errorf("tree %v: selected instance shows unpinned: %q", treeMode, line)
			}
			if strings.Contains(line, "aws_iam_role") && strings.Contains(line, "[*]") {
				t.Errorf("tree %v: unselected change shows pinned: %q", treeMode, line)
			}
		}
	}
}

func TestPlanPalette_GivenAPinWithoutInstanceKey_ShouldTaintTheInstancesItSelects(t *testing.T) {
	changes := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_iam_role.cursor"}},
		{Resource: sdk.Resource{Address: "aws_instance.web[0]"}},
		{Resource: sdk.Resource{Address: "aws_instance.web[1]"}},
		{Resource: sdk.Resource{Address: "aws_instance.db[3]"}},
	}
	for _, tc := range []struct {
		name   string
		pins   sdk.Pins
		want   []string
		title  string
		filter string
		marked []string
	}{
		{"several instances", sdk.Pins{"aws_instance.web"}, []string{"aws_instance.web[0]", "aws_instance.web[1]"}, "2 pinned resources", "", []string{"aws_instance.web[0]", "aws_instance.web[1]"}},
		{"an instance the filter hides", sdk.Pins{"aws_instance.web"}, []string{"aws_instance.web[0]", "aws_instance.web[1]"}, "2 pinned resources", "web[0]", []string{"aws_instance.web[0]", "aws_instance.web[1]"}},
		{"one instance", sdk.Pins{"aws_instance.db"}, []string{"aws_instance.db[3]"}, "aws_instance.db[3]", "", []string{"aws_instance.db[3]"}},
		{"pin with no change", sdk.Pins{"aws_instance.gone"}, []string{"aws_instance.gone"}, "aws_instance.gone", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newPlanPluginWithChanges(changes)
			h.Ctx.Pins = tc.pins
			p.SetFilter(tc.filter)
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
			if view := p.stack.View(100, 24); !strings.Contains(view, tc.title) {
				t.Errorf("palette lacks title %q:\n%s", tc.title, view)
			}
			taint := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})().(sdk.TaintRequestMsg)
			if !slices.Equal(taint.Addresses, tc.want) {
				t.Errorf("taint addresses = %q, want %q", taint.Addresses, tc.want)
			}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
			untaint := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})().(sdk.UntaintRequestMsg)
			if !slices.Equal(untaint.Addresses, tc.want) {
				t.Errorf("untaint addresses = %q, want %q", untaint.Addresses, tc.want)
			}
			if !slices.Equal(taint.MarkedPinned, tc.marked) || !slices.Equal(untaint.MarkedPinned, tc.marked) {
				t.Errorf("MarkedPinned = %q and %q, want %q", taint.MarkedPinned, untaint.MarkedPinned, tc.marked)
			}
		})
	}
}

func TestPlanPalette_GivenTargetsTheFilterHides_ShouldShowThemAndAskNothing(t *testing.T) {
	pins := sdk.Pins{"aws_x.a", "aws_x.b", "aws_x.c", "aws_x.d", "aws_x.e", "aws_x.f"}
	var changes []sdk.PlanChange
	for _, address := range pins {
		changes = append(changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}})
	}
	for _, key := range "tT" {
		p, h := newPlanPluginWithChanges(changes)
		h.Ctx.Pins = pins
		p.pinnedOnly = true
		p.SetFilter("aws_x.f")

		p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
		if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}}); cmd != nil {
			t.Errorf("%c answered %#v while the filter hides targets", key, cmd())
		}
		if !p.tree.ShowsAll(pins) || !p.pinnedOnly {
			t.Errorf("%c does not list every pinned change in the pinned-only view", key)
		}
	}
}

func TestPlanPalette_GivenMorePinsWithoutAChangeThanAPromptNames_ShouldRefuse(t *testing.T) {
	p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web"}}})
	h.Ctx.Pins = sdk.Pins{"aws_instance.web", "aws_x.a", "aws_x.b", "aws_x.c", "aws_x.d", "aws_x.e", "aws_x.f"}
	for key, changed := range map[rune]string{'t': "tainted", 'T': "untainted"} {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
		refused, ok := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})().(sdk.ActionRefusedMsg)
		if want := "Nothing " + changed + ": 6 pins match nothing in the list"; !ok || !strings.HasPrefix(refused.Reason, want) {
			t.Errorf("%c answered %+v, want %q", key, refused, want)
		}
	}
}

func TestPlanPalette_GivenNoPlanYet_ShouldTaintThePinAsWritten(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
	taint := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})().(sdk.TaintRequestMsg)

	if want := []string{"aws_instance.web"}; !slices.Equal(taint.Addresses, want) {
		t.Errorf("taint addresses = %q, want %q", taint.Addresses, want)
	}
}
