package plan

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

// actionTargets returns the addresses to act on: the changes the pins select
// and then the pins that select none, which terraform answers for, or the
// cursor's change when nothing is pinned.
func (e *Plugin) actionTargets() []string {
	if e.HasPins() {
		var changes []sdk.PlanChange
		if e.summary != nil {
			changes = e.summary.Changes
		}
		selected, unlisted := e.ResolvePins(changedAddresses(changes))
		return slices.Concat(selected, unlisted)
	}
	change := e.SelectedChange()
	if change != nil {
		return []string{change.Resource.Address}
	}
	return nil
}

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
	if drift := len(e.summary.Drift); drift > 0 {
		scope += ", " + counted(drift, "change") + " outside Terraform to record"
	}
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

func (e *Plugin) buildActionFrame(batch bool) *frames.ActionFrame {
	targets := e.actionTargets()

	title := ""
	if batch && len(targets) > 1 {
		title = fmt.Sprintf("%d pinned resources", len(targets))
	} else if len(targets) > 0 {
		title = targets[0]
	}

	var actions []frames.Action
	if e.offersApply() {
		if reason := e.applyRefusal(); reason != "" {
			title += "\n" + reason
		} else {
			title += "\n" + e.applyScope()
			actions = append(actions, frames.Action{Key: "a", Label: "apply", Handler: e.requestApply})
			if !e.ran.Destroy {
				actions = append(actions, frames.Action{Key: "A", Label: "auto-apply", Handler: e.requestAutoApply})
			}
		}
	}
	actions = append(actions,
		frames.Action{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.TaintRequestMsg{Addresses: targets, Batch: true} }
			},
		},
		frames.Action{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: targets, Batch: true} }
			},
		},
	)

	return frames.NewActionFrame(title, actions)
}
