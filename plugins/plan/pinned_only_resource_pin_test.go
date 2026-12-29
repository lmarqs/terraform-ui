package plan

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

// Apply runs the whole plan, so it first shows the change that the pinned-only
// view leaves out.
func TestPlugin_GivenPinnedOnlyView_ShouldShowEveryChangeBeforeApply(t *testing.T) {
	for _, tc := range []struct {
		key         rune
		autoApprove bool
	}{
		{'a', false},
		{'A', true},
	} {
		t.Run(string(tc.key), func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			h.Ctx.Pins = []string{"aws_instance.web[0]"}
			p.planFile = sdk.NewUserPlanFile("/tmp/tfui-test.tfplan")
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.web[0]"}, Action: sdk.ActionUpdate},
				{Resource: sdk.Resource{Address: "aws_iam_role.web"}, Action: sdk.ActionUpdate},
			}, ToUpdate: 2}})

			p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

			if got := filteredAddresses(p); !slices.Equal(got, []string{"aws_instance.web[0]"}) {
				t.Errorf("pinned-only view lists %q, want the pinned change", got)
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

func twentyPins() sdk.Pins {
	var pins sdk.Pins
	for i := range 20 {
		pins = append(pins, fmt.Sprintf("aws_x.a[%d]", i))
	}
	return pins
}

func TestPlanPalette_GivenTargetsTheListLacks_ShouldRequestEveryPinAndLeaveTheFilter(t *testing.T) {
	pins := twentyPins()
	for _, key := range "tT" {
		p, h := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: pins[7]}}, {Resource: sdk.Resource{Address: pins[8]}}})
		h.Ctx.Pins = pins
		p.list.SetFilter(pins[7])

		p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
		var got []string
		switch msg := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})().(type) {
		case sdk.TaintRequestMsg:
			got = msg.Addresses
		case sdk.UntaintRequestMsg:
			got = msg.Addresses
		}

		if !slices.Equal(got, pins) {
			t.Errorf("%c requested %q, want the pins %q", key, got, pins)
		}
		if p.list.Filter() != pins[7] {
			t.Errorf("%c changed the filter to %q", key, p.list.Filter())
		}
	}
}
