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
// cursor's change when nothing is pinned. marked holds the first group, which
// the list can show as pinned rows.
func (e *Plugin) actionTargets() (targets, marked []string) {
	if e.HasPins() {
		var changes []sdk.PlanChange
		if e.summary != nil {
			changes = e.summary.Changes
		}
		selected, unlisted := e.ResolvePins(changedAddresses(changes))
		return slices.Concat(selected, unlisted), selected
	}
	change := e.SelectedChange()
	if change != nil {
		return []string{change.Resource.Address}, nil
	}
	return nil, nil
}

func changedAddresses(changes []sdk.PlanChange) []string {
	addresses := make([]string, len(changes))
	for i, c := range changes {
		addresses[i] = c.Resource.Address
	}
	return addresses
}

// requestBatch sends the request once the user can identify every target, in its
// confirmation or in the list. Without a finished plan no list is on the screen.
func (e *Plugin) requestBatch(changed string, targets, marked []string, request tea.Msg) tea.Cmd {
	if e.status != sdk.StatusDone && !sdk.ConfirmNamesAll(targets, "") {
		reason := fmt.Sprintf("Nothing %s: the list is not shown, and a confirmation that fits 80x24 cannot name every resource in full", changed)
		return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: reason} }
	}
	if refusal := sdk.RefuseUnlisted(changed, targets, marked, ""); refusal != nil {
		return refusal
	}
	if e.showHiddenTargets(targets, marked) {
		return nil
	}
	return func() tea.Msg { return request }
}

// showHiddenTargets gives every pinned change its own row and reports true when
// the confirmation cannot name every target and the list hides one of them. The
// request then ends there, so the user sees what the next one acts on.
func (e *Plugin) showHiddenTargets(targets, marked []string) bool {
	if sdk.ConfirmNamesAll(targets, "") || e.tree.ShowsAll(marked) {
		return false
	}
	e.Log.Debug("plan.batch.show_hidden")
	e.dropFilterAndExpand()
	return true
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
	targets, marked := e.actionTargets()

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
				return e.requestBatch("tainted", targets, marked, sdk.TaintRequestMsg{Addresses: targets, MarkedPinned: marked})
			},
		},
		frames.Action{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return e.requestBatch("untainted", targets, marked, sdk.UntaintRequestMsg{Addresses: targets, MarkedPinned: marked})
			},
		},
	)

	return frames.NewActionFrame(title, actions)
}
