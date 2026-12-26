package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// resultWatch follows a standalone run to tell whether the user's quit dropped
// a result the run was waiting for. The plugins' final status cannot tell: one
// that cancels its load ends idle or failed, as after a result it did take.
type resultWatch struct {
	pending func() bool

	wasPending bool
	userActed  bool // the last message was the user's, not a result
	abandoned  bool
}

// observe is the program's message filter. BubbleTea calls it before each
// message is handled, so it sees what the message before it changed.
func (w *resultWatch) observe(_ tea.Model, msg tea.Msg) tea.Msg {
	w.settle()
	switch ui.UserRequest(msg).(type) {
	case tea.KeyMsg, sdk.DeactivateMsg:
		w.userActed = true
	default:
		w.userActed = false
	}
	return msg
}

func (w *resultWatch) settle() {
	pending := w.pending()
	if pending != w.wasPending {
		w.abandoned = w.wasPending && w.userActed
	}
	w.wasPending = pending
}

// dropped reports whether the run, now ended, still waited for a result or the
// user abandoned the last one it waited for.
func (w *resultWatch) dropped() bool {
	w.settle()
	return w.wasPending || w.abandoned
}

// resultPending reports whether a plugin runs terraform, or the verb or entry
// plugin still loads.
func resultPending(registry *plugin.Registry, pluginID, entryID string) bool {
	for _, p := range registry.All() {
		if busy, ok := p.(sdk.Busy); ok && busy.Busy() {
			return true
		}
	}
	verb, _ := registry.ByID(pluginID)
	entry, _ := registry.ByID(entryID)
	return statusOf(verb) == sdk.StatusLoading || statusOf(entry) == sdk.StatusLoading
}
