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

func (e *Plugin) requestMove(address string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Move to:", address, func(dest string) tea.Cmd {
				if dest == "" || dest == address {
					return nil
				}
				return func() tea.Msg {
					return sdk.RequestInputMsg{
						Request: sdk.InputConfirm(
							fmt.Sprintf("Move %s → %s?", address, dest),
							func() tea.Cmd {
								e.Cancel()
								ctx, cancel := context.WithCancel(context.Background())
								e.cancelFn = cancel
								e.mutating = true
								return func() tea.Msg {
									err := svc.StateMove(ctx, address, dest)
									if err != nil {
										log.Debug("state.move.error", "source", address, "dest", dest, "error", err.Error())
										return StateListMsg{Err: err}
									}
									log.Debug("state.move.success", "source", address, "dest", dest)
									return StateMovedMsg{Source: address, Dest: dest}
								}
							},
						),
					}
				}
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
		if removesOneAtMost(pin) {
			addresses = append(addresses, pin)
		} else {
			skipped = append(skipped, pin)
		}
	}
	if len(addresses) == 0 {
		err := fmt.Errorf("nothing removed: %s matches no listed resource", strings.Join(skipped, ", "))
		return func() tea.Msg { return StateListMsg{Err: err} }
	}
	if refusal := sdk.RefuseUnlisted("removed", addresses[len(marked):], len(addresses)); refusal != nil {
		return refusal
	}
	if cmd, hidden := e.showHiddenTargets(addresses, marked); hidden {
		return cmd
	}
	return e.batchDelete(addresses, marked, skipped)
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
func (e *Plugin) requestBatch(changed string, targets, marked []string, request tea.Msg) tea.Cmd {
	if e.HasPins() {
		if refusal := sdk.RefuseUnlisted(changed, targets[len(marked):], len(targets)); refusal != nil {
			return refusal
		}
	}
	if cmd, hidden := e.showHiddenTargets(targets, marked); hidden {
		return cmd
	}
	return func() tea.Msg { return request }
}

// showHiddenTargets gives every pinned resource its own row and reports true when
// the confirmation cannot name every target and the list hides one of them. The
// request then ends there, so the user sees what the next one acts on. An error
// screen hides the whole list, which comes back with a reload.
func (e *Plugin) showHiddenTargets(targets, marked []string) (tea.Cmd, bool) {
	failed := e.status == sdk.StatusError
	if sdk.ConfirmNamesAll(targets) || !failed && e.tree.ShowsAll(marked) {
		return nil, false
	}
	e.Log.Debug("state.batch.show_hidden")
	if failed {
		return e.reload(), true
	}
	e.SetFilter("")
	if e.treeMode {
		e.tree.ExpandAll()
	}
	return nil, true
}

func batchDeletePrompt(addresses, marked, skipped []string) string {
	subject, names := sdk.ConfirmOperands(addresses, marked)
	prompt := "Remove " + subject + " from state?"
	if note := sdk.ConfirmSkipped("Not removed, matches no listed resource", skipped); note != "" {
		prompt = note + "\n" + prompt
	}
	if names != "" {
		prompt = names + "\n" + prompt
	}
	return prompt
}

// batchDelete deletes the addresses sequentially, after a confirmation that
// also names the skipped pins. marked holds the addresses the list shows as
// pinned rows.
func (e *Plugin) batchDelete(addresses, marked, skipped []string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	prompt := batchDeletePrompt(addresses, marked, skipped)
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputConfirm(
				prompt,
				func() tea.Cmd {
					e.Cancel()
					ctx, cancel := context.WithCancel(context.Background())
					e.cancelFn = cancel
					e.mutating = true
					return func() tea.Msg {
						for i, addr := range addresses {
							if err := svc.StateRm(ctx, addr); err != nil {
								log.Debug("state.rm.error", "address", addr, "error", err.Error())
								return StateListMsg{Err: err, partial: sdk.PartialResult(i, len(addresses), "removed")}
							}
						}
						log.Debug("state.rm.batch.success", "count", len(addresses))
						return StateDeletedMsg{Address: fmt.Sprintf("%d resources", len(addresses))}
					}
				},
			),
		}
	}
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
				return e.requestMove(address)
			},
		},
		{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return e.requestBatch("tainted", targets, marked, sdk.TaintRequestMsg{Addresses: targets, MarkedPinned: marked})
			},
		},
		{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return e.requestBatch("untainted", targets, marked, sdk.UntaintRequestMsg{Addresses: targets, MarkedPinned: marked})
			},
		},
		{
			Key:      "n",
			Label:    "import",
			Disabled: multiTarget,
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.ImportRequestMsg{Address: address} }
			},
		},
		{
			Key:   "e",
			Label: "edit",
			Handler: func() tea.Cmd {
				if multiTarget {
					return e.requestEditMultiple(targets)
				}
				return e.requestEdit(address)
			},
		},
	}

	return frames.NewActionFrame(title, actions)
}

func (e *Plugin) requestDelete(address string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputConfirm(
				fmt.Sprintf("Remove %s from state?", address),
				func() tea.Cmd {
					e.Cancel()
					ctx, cancel := context.WithCancel(context.Background())
					e.cancelFn = cancel
					e.mutating = true
					return func() tea.Msg {
						err := svc.StateRm(ctx, address)
						if err != nil {
							log.Debug("state.rm.error", "address", address, "error", err.Error())
							return StateListMsg{Err: err}
						}
						log.Debug("state.rm.success", "address", address)
						return StateDeletedMsg{Address: address}
					}
				},
			),
		}
	}
}

func (e *Plugin) requestEdit(address string) tea.Cmd {
	return func() tea.Msg {
		return StateEditMsg{Address: address}
	}
}

func (e *Plugin) requestEditMultiple(addresses []string) tea.Cmd {
	return func() tea.Msg {
		return StateEditMsg{Addresses: addresses}
	}
}
