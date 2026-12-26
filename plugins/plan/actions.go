package plan

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

// actionTargets returns the addresses to act on: the changes the pins select
// and then the pins that select none, which terraform answers for, or the
// cursor's change when nothing is pinned.
func (e *Plugin) actionTargets() []string {
	if e.HasPins() {
		selected, unlisted := e.ResolvePins(e.changedAddresses())
		return append(selected, unlisted...)
	}
	change := e.SelectedChange()
	if change != nil {
		return []string{change.Resource.Address}
	}
	return nil
}

func (e *Plugin) changedAddresses() []string {
	if e.summary == nil {
		return nil
	}
	addresses := make([]string, len(e.summary.Changes))
	for i, c := range e.summary.Changes {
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
	if total == 1 {
		return "apply runs the whole plan: 1 change"
	}
	return fmt.Sprintf("apply runs the whole plan: %d changes", total)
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
		title += "\n" + e.applyScope()
		actions = append(actions,
			frames.Action{Key: "a", Label: "apply", Handler: e.requestApply},
			frames.Action{Key: "A", Label: "auto-apply", Handler: e.requestAutoApply},
		)
	}
	actions = append(actions,
		frames.Action{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.TaintRequestMsg{Addresses: targets} }
			},
		},
		frames.Action{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: targets} }
			},
		},
	)

	return frames.NewActionFrame(title, actions)
}
