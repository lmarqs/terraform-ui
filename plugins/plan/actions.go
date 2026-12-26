package plan

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

func (e *Plugin) actionTargets() []string {
	if e.HasPins() {
		return e.PinnedAddresses()
	}
	change := e.SelectedChange()
	if change != nil {
		return []string{change.Resource.Address}
	}
	return nil
}

// applyScope says what an apply request covers: taint and untaint act on the
// pins, an apply on the whole plan.
func (e *Plugin) applyScope() string {
	if !e.canApplySavedPlan() {
		return "apply plans again first"
	}
	_, total := e.Count()
	switch total {
	case 0:
		return "nothing to apply"
	case 1:
		return "apply runs the whole plan: 1 change"
	}
	return fmt.Sprintf("apply runs the whole plan: %d changes", total)
}

func (e *Plugin) buildActionFrame(batch bool) *frames.ActionFrame {
	pinCount := e.PinnedCount()
	multiTarget := batch && pinCount > 1

	title := ""
	if multiTarget {
		title = fmt.Sprintf("%d pinned resources", pinCount)
	} else {
		change := e.SelectedChange()
		if change != nil {
			title = change.Resource.Address
		}
	}

	title += "\n" + e.applyScope()
	targets := e.actionTargets()

	actions := []frames.Action{
		{
			Key:   "a",
			Label: "apply",
			Handler: func() tea.Cmd {
				return e.requestApply()
			},
		},
		{
			Key:   "A",
			Label: "auto-apply",
			Handler: func() tea.Cmd {
				return e.requestAutoApply()
			},
		},
		{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.TaintRequestMsg{Addresses: targets} }
			},
		},
		{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: targets} }
			},
		},
	}

	return frames.NewActionFrame(title, actions)
}
