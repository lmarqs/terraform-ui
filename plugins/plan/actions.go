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
func (e *Plugin) requestBatch(action sdk.BatchAction, targets, marked []string, request func(shown []string) tea.Msg) tea.Cmd {
	if e.status != sdk.StatusDone && !e.Screen().ConfirmNamesAll(action, targets, "") {
		reason := fmt.Sprintf("Nothing %s: the list is not shown, and a confirmation in this terminal cannot name every resource in full", action.Changed)
		return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: reason} }
	}
	if refusal := e.Screen().RefuseBatch(action, targets, marked, ""); refusal != nil {
		return refusal
	}
	if e.showHiddenTargets(action, targets, marked) {
		return nil
	}
	msg := request(e.shown(marked))
	return func() tea.Msg { return msg }
}

// shown returns the marked addresses when the list is on the screen with a row for
// each, so that a confirmation may point to it, and none otherwise.
func (e *Plugin) shown(marked []string) []string {
	if e.status == sdk.StatusDone && e.list.ShowsAll(marked) {
		return marked
	}
	return nil
}

// showHiddenTargets gives every pinned change its own row and reports true when
// the confirmation cannot name every target and the list hides one of them. The
// request then ends there, so the user sees what the next one acts on.
func (e *Plugin) showHiddenTargets(action sdk.BatchAction, targets, marked []string) bool {
	if e.Screen().ConfirmNamesAll(action, targets, "") || e.list.ShowsAll(marked) {
		return false
	}
	e.Log.Debug("plan.batch.show_hidden")
	e.list.Reveal()
	return true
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
				return e.requestBatch(sdk.BatchTaint, targets, marked, func(shown []string) tea.Msg {
					return sdk.TaintRequestMsg{Addresses: targets, MarkedPinned: shown, Batch: true}
				})
			},
		},
		frames.Action{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return e.requestBatch(sdk.BatchUntaint, targets, marked, func(shown []string) tea.Msg {
					return sdk.UntaintRequestMsg{Addresses: targets, MarkedPinned: shown, Batch: true}
				})
			},
		},
	)

	return frames.NewActionFrame(title, actions)
}
