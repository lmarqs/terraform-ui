package state

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

// mutate returns the command that runs a state mutation, or nil while another one
// runs. It supersedes any pending load, so its result cannot replace the view
// meanwhile. running says what it does, for the status line. run puts read, the
// mutation's number, in the message it returns.
func (e *Plugin) mutate(running string, run func(ctx context.Context, read uint64) tea.Msg) tea.Cmd {
	if e.mutating {
		return nil
	}
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	e.reads++
	e.mutating, e.mutation, e.running = true, e.reads, running
	read := e.reads
	return tea.Batch(func() tea.Msg { return run(ctx, read) }, e.timer.Start())
}

// requestMove asks for the destination of address. followPins closes the
// confirmation when the pins that chose address change. The text prompt stays open,
// since closing it would send the typing on as keys.
func (e *Plugin) requestMove(address string, followPins bool) tea.Cmd {
	svc := e.Svc
	log := e.Log
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Move to:", address, func(dest string) tea.Cmd {
				if dest == "" || dest == address {
					return nil
				}
				request := sdk.InputConfirm(
					fmt.Sprintf("Move %s → %s?", address, dest),
					func() tea.Cmd {
						return e.mutate(fmt.Sprintf("Moving %s → %s", address, dest), func(ctx context.Context, read uint64) tea.Msg {
							err := svc.StateMove(ctx, address, dest)
							if err != nil {
								log.Debug("state.move.error", "source", address)
								return StateListMsg{Err: err, read: read}
							}
							log.Debug("state.move.success", "source", address)
							return StateMovedMsg{Source: address, read: read}
						})
					},
				)
				if followPins {
					request = e.FollowPins(request, []string{address})
				}
				return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
			}),
		}
	}
}

// instanceAddress matches a resource instance as terraform prints it, with the
// resource type in its first group.
var instanceAddress = regexp.MustCompile(
	`^(?:module\.[\pL_][\pL\pN_-]*(?:\[(?:\d+|"(?:[^"\\]|\\.)*")\])?\.)*` +
		`(?:data\.)?([\pL_][\pL\pN_-]*)\.[\pL_][\pL\pN_-]*\[(?:\d+|"(?:[^"\\]|\\.)*")\]$`)

// removesOneAtMost reports whether `state rm address` can remove no more than
// the one instance it names. Terraform removes every instance for an address
// without its own key, including one that a space or a comment hides here.
func removesOneAtMost(address string) bool {
	m := instanceAddress.FindStringSubmatch(address)
	return m != nil && m[1] != "module"
}

// deletePinned removes the listed resources the pins select. A pin that selects
// none is passed on for terraform to answer only when it names one instance.
func (e *Plugin) deletePinned() tea.Cmd {
	marked, unlisted := e.ResolvePins(e.listedAddresses())
	addresses := slices.Clone(marked)
	var skipped []string
	for _, pin := range unlisted {
		switch {
		case sdk.Pins(marked).Contains(pin):
			// The list has no such instance, and the call for its resource covers it.
		case removesOneAtMost(pin):
			addresses = append(addresses, pin)
		default:
			skipped = append(skipped, pin)
		}
	}
	if len(addresses) == 0 {
		reason := fmt.Sprintf("Nothing removed: %s matches no listed resource", strings.Join(skipped, ", "))
		return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: reason} }
	}
	note := skippedNote(skipped)
	if refusal := e.Screen().RefuseBatch(sdk.BatchRemove, addresses, marked, note); refusal != nil {
		return refusal
	}
	if e.showHiddenTargets(sdk.BatchRemove, addresses, marked, note) {
		return nil
	}
	return e.batchDelete(addresses, e.shown(marked), skipped)
}

func (e *Plugin) listedAddresses() []string {
	addresses := make([]string, len(e.resources))
	for i, r := range e.resources {
		addresses[i] = r.Address
	}
	return addresses
}

// requestBatch sends the request once the user can identify every target, in its
// confirmation or in the list.
func (e *Plugin) requestBatch(action sdk.BatchAction, targets, marked []string, request func(shown []string) tea.Msg) tea.Cmd {
	if refusal := e.Screen().RefuseBatch(action, targets, marked, ""); refusal != nil {
		return refusal
	}
	if e.showHiddenTargets(action, targets, marked, "") {
		return nil
	}
	msg := request(e.shown(marked))
	return func() tea.Msg { return msg }
}

// shown returns the marked addresses when the list has a row for each and Inspect
// does not cover it, so that a confirmation may point to it, and none otherwise.
func (e *Plugin) shown(marked []string) []string {
	if !e.inspecting() && e.list.ShowsAll(marked) {
		return marked
	}
	return nil
}

// showHiddenTargets gives every pinned resource its own row and reports true when
// the confirmation cannot name every target and the list hides one of them. The
// request then ends there, so the user sees what the next one acts on.
func (e *Plugin) showHiddenTargets(action sdk.BatchAction, targets, marked []string, skipped string) bool {
	if e.Screen().ConfirmNamesAll(action, targets, skipped) || e.list.ShowsAll(marked) {
		return false
	}
	e.Log.Debug("state.batch.show_hidden")
	e.list.Reveal()
	return true
}

func (e *Plugin) inspecting() bool {
	_, ok := e.stack.Peek().(*detailFrame)
	return ok
}

func skippedNote(pins []string) string {
	return sdk.ConfirmSkipped("Not removed, matches no listed resource", pins)
}

// removeQuestion words the confirmation of a removal for the current screen, and
// reports whether it fits. The arguments are those of sdk.Screen.ConfirmOperands.
func (e *Plugin) removeQuestion(action sdk.BatchAction, addresses, marked []string, note string) (prompt string, ok bool) {
	subject, names, ok := e.Screen().ConfirmOperands(action, addresses, marked, note)
	prompt = action.Question(subject)
	if note != "" {
		prompt = note + "\n" + prompt
	}
	if names != "" {
		prompt += "\n" + names
	}
	return prompt, ok
}

// batchDelete deletes the addresses sequentially, after a confirmation that
// also names the skipped pins. marked holds the addresses the list shows as
// pinned rows.
func (e *Plugin) batchDelete(addresses, marked, skipped []string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	note := skippedNote(skipped)
	subject, _, _ := e.Screen().ConfirmOperands(sdk.BatchRemove, addresses, marked, note)
	question := func() (prompt string, ok bool) {
		return e.removeQuestion(sdk.BatchRemove, addresses, marked, note)
	}
	request := sdk.InputConfirmFitting(question, func() tea.Cmd {
		return e.mutate(fmt.Sprintf("Removing %s from state", subject), func(ctx context.Context, read uint64) tea.Msg {
			for i, addr := range addresses {
				if sdk.Pins(addresses[:i]).Contains(addr) {
					continue // terraform already removed it and would fail to find it
				}
				if err := svc.StateRm(ctx, addr); err != nil {
					log.Debug("state.rm.error", "address", addr, "error", err.Error())
					return StateListMsg{Err: err, read: read, partial: sdk.PartialResult(i, len(addresses), "removed")}
				}
			}
			log.Debug("state.rm.batch.success", "count", len(addresses))
			return StateDeletedMsg{Address: fmt.Sprintf("%d resources", len(addresses)), read: read}
		})
	})
	request = e.FollowPins(request, addresses)
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

// actionTargets returns the addresses to act on: the listed resources the pins
// select and then the pins that select none, which terraform answers for, or
// the cursor's resource when nothing is pinned. marked holds the first group,
// which the list can show as pinned rows.
func (e *Plugin) actionTargets() (targets, marked []string) {
	if e.HasPins() {
		selected, unlisted := e.ResolvePins(e.listedAddresses())
		return slices.Concat(selected, unlisted), selected
	}
	r := e.SelectedResource()
	if r.Address != "" {
		return []string{r.Address}, nil
	}
	return nil, nil
}

// buildActionFrame creates the action palette for the given address context.
func (e *Plugin) buildActionFrame(address string, batch bool) *frames.ActionFrame {
	targets, marked := e.actionTargets()
	multiTarget := batch && len(targets) > 1

	title := address
	if multiTarget {
		title = fmt.Sprintf("%d pinned resources", len(targets))
	}

	actions := []frames.Action{
		{
			Key:   "d",
			Label: "delete",
			Handler: func() tea.Cmd {
				if e.HasPins() {
					return e.deletePinned()
				}
				return e.requestDelete(address)
			},
		},
		{
			Key:      "m",
			Label:    "move",
			Disabled: multiTarget,
			Handler: func() tea.Cmd {
				// Terraform moves every instance of an address without its key.
				if e.HasPins() && len(marked) == 0 {
					reason := fmt.Sprintf("Nothing moved: %s matches no listed resource", address)
					return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: reason} }
				}
				return e.requestMove(address, true)
			},
		},
		{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return e.requestBatch(sdk.BatchTaint, targets, marked, func(shown []string) tea.Msg {
					return sdk.TaintRequestMsg{Addresses: targets, MarkedPinned: shown, Batch: true}
				})
			},
		},
		{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return e.requestBatch(sdk.BatchUntaint, targets, marked, func(shown []string) tea.Msg {
					return sdk.UntaintRequestMsg{Addresses: targets, MarkedPinned: shown, Batch: true}
				})
			},
		},
		{
			Key:      "n",
			Label:    "import",
			Disabled: multiTarget,
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.ImportRequestMsg{Address: address, FromPins: true} }
			},
		},
		{
			Key:   "e",
			Label: "edit",
			Handler: func() tea.Cmd {
				if multiTarget {
					return e.requestEdit(targets...)
				}
				return e.requestEdit(address)
			},
		},
	}

	return frames.NewActionFrame(title, actions)
}

// requestDelete asks to remove address. Terraform also removes every instance of
// an address without an instance key, so the question names those too.
func (e *Plugin) requestDelete(address string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	remove := func() tea.Cmd {
		return e.mutate(fmt.Sprintf("Removing %s from state", address), func(ctx context.Context, read uint64) tea.Msg {
			err := svc.StateRm(ctx, address)
			if err != nil {
				log.Debug("state.rm.error", "address", address, "error", err.Error())
				return StateListMsg{Err: err, read: read}
			}
			log.Debug("state.rm.success", "address", address)
			return StateDeletedMsg{Address: address, read: read}
		})
	}
	request := sdk.InputConfirm(sdk.BatchRemove.Question(address), remove)

	removed, _ := sdk.Pins{address}.Resolve(e.listedAddresses())
	instances := slices.DeleteFunc(removed, func(a string) bool { return a == address })
	if len(instances) > 0 {
		addresses, marked := slices.Concat(instances, []string{address}), e.shown(instances)
		tooSmall := "Nothing removed: the terminal is too small for the confirmation"
		if e.inspecting() {
			addresses = slices.Concat([]string{address}, instances)
			tooSmall = "Nothing removed: the confirmation cannot name every instance here. Press Esc and delete from the list"
		}
		question := func() (prompt string, ok bool) {
			return e.removeQuestion(sdk.RemoveInstances, addresses, marked, "")
		}
		if _, ok := question(); !ok {
			return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: tooSmall} }
		}
		request = sdk.InputConfirmFitting(question, remove)
	}
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

func (e *Plugin) requestEdit(addresses ...string) tea.Cmd {
	return func() tea.Msg {
		return sdk.EditRequestMsg{Addresses: addresses}
	}
}
