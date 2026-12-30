package state

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
)

// change returns the command that runs a state removal or a move, beside those that run
// already. what says what it does, for the status line. batch says that it runs on the pins.
func (e *Plugin) change(what string, batch bool, run func(ctx context.Context) (answer string, err error)) tea.Cmd {
	e.detail.Mask()
	e.answer = ""
	e.changes = append(e.changes, what)
	changed := func() tea.Msg {
		answer, err := run(context.Background())
		return stateChangedMsg{change: what, batch: batch, answer: answer, err: err}
	}
	if e.changing.Running() {
		return changed
	}
	return tea.Batch(changed, e.changing.Start())
}

// requestMove asks for the destination of address.
func (e *Plugin) requestMove(batch bool, address string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText("Move to:", address, func(dest string) tea.Cmd {
				if dest == "" || dest == address {
					return nil
				}
				request := sdk.InputConfirm(
					fmt.Sprintf("Move %s → %s?", sdk.EscapeOperand(address), sdk.EscapeOperand(dest)),
					func() tea.Cmd {
						return e.change(fmt.Sprintf("Moving %s → %s", address, dest), batch, func(ctx context.Context) (string, error) {
							err := svc.StateMove(ctx, address, dest)
							if err != nil {
								// It quotes the destination, which the user typed.
								log.Debug("state.move.error", "source", address)
								return "", err
							}
							log.Debug("state.move.success", "source", address)
							return "", nil
						})
					},
				)
				return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
			}),
		}
	}
}

// buildActionFrame creates the action palette for the pinned addresses.
func (e *Plugin) buildActionFrame(pins []string) *frames.ActionFrame {
	several := len(pins) > 1
	title := pins[0]
	if several {
		title = fmt.Sprintf("%d pinned resources", len(pins))
	}

	return frames.NewActionFrame(title, []frames.Action{
		{
			Key:     "d",
			Label:   "delete",
			Handler: func() tea.Cmd { return e.requestDelete(true, pins...) },
		},
		{
			Key:      "m",
			Label:    "move",
			Disabled: several,
			Handler:  func() tea.Cmd { return e.requestMove(true, pins[0]) },
		},
		{
			Key:   "t",
			Label: "taint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.TaintRequestMsg{Addresses: pins, OnSuccess: e.pins.Clear} }
			},
		},
		{
			Key:   "T",
			Label: "untaint",
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: pins, OnSuccess: e.pins.Clear} }
			},
		},
		{
			Key:      "n",
			Label:    "import",
			Disabled: several,
			Handler: func() tea.Cmd {
				return func() tea.Msg { return sdk.ImportRequestMsg{Address: pins[0], OnSuccess: e.pins.Clear} }
			},
		},
		{
			Key:     "e",
			Label:   "edit",
			Handler: func() tea.Cmd { return e.requestEdit(pins...) },
		},
	})
}

// requestDelete asks to remove the addresses. Terraform also removes every instance of
// an address without an instance key, so the question names those too.
func (e *Plugin) requestDelete(batch bool, addresses ...string) tea.Cmd {
	svc := e.Svc
	log := e.Log
	removed := slices.Clone(addresses)
	for _, r := range e.resources {
		covers := func(address string) bool { return strings.HasPrefix(r.Address, address+"[") }
		if slices.ContainsFunc(addresses, covers) && !slices.Contains(addresses, r.Address) {
			removed = append(removed, r.Address)
		}
	}
	request := sdk.BatchRemove.Confirm(removed, func() tea.Cmd {
		return e.change(fmt.Sprintf("Removing %s from state", sdk.NameOrCount(addresses)), batch, func(ctx context.Context) (string, error) {
			answer, err := svc.StateRm(ctx, addresses...)
			if err != nil {
				log.Debug("state.rm.error", "addresses", addresses, "error", err.Error())
				return "", err
			}
			log.Debug("state.rm.success", "addresses", addresses)
			return answer, nil
		})
	})
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

func (e *Plugin) requestEdit(addresses ...string) tea.Cmd {
	return func() tea.Msg {
		return sdk.EditRequestMsg{Addresses: addresses}
	}
}
