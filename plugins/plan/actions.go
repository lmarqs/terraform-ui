package plan

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

func changedAddresses(changes []sdk.PlanChange) []string {
	addresses := make([]string, len(changes))
	for i, c := range changes {
		addresses[i] = c.Resource.Address
	}
	return addresses
}

// applyScope says what an apply request covers: taint and untaint act on the
// pins, an apply on the whole plan.
func (e *Plugin) applyScope() string {
	if !e.canApplySavedPlan() {
		return "apply plans again first"
	}
	_, total := e.Count()
	scope := "apply runs the whole plan: " + counted(total, "change")
	if outputs := len(e.summary.Outputs); outputs > 0 {
		scope += ", " + counted(outputs, "output change")
	}
	if invocations := len(e.summary.Invocations); invocations > 0 {
		scope += ", " + counted(invocations, "action") + " to invoke"
	}
	return scope
}

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// buildActionFrame creates the action palette for the pinned addresses.
func (e *Plugin) buildActionFrame(pins []string) *frames.ActionFrame {
	title := pins[0]
	if len(pins) > 1 {
		title = fmt.Sprintf("%d pinned resources", len(pins))
	}

	var actions []frames.Action
	if e.offersApply() {
		if reason := e.applyRefusal(); reason != "" {
			title += "\n" + reason
		} else {
			title += "\n" + e.applyScope()
			actions = append(actions,
				frames.Action{Key: "a", Label: "apply", Handler: e.requestApply},
				frames.Action{Key: "A", Label: "auto-apply", Handler: e.requestAutoApply},
			)
		}
	}
	actions = append(actions,
		frames.Action{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.TaintRequestMsg{Addresses: pins} }
			},
		},
		frames.Action{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: pins} }
			},
		},
	)

	return frames.NewActionFrame(title, actions)
}
