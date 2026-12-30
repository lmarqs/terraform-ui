package taint

import tea "github.com/charmbracelet/bubbletea"

// Input is the typed DTO carrying parsed CLI flags into the lifecycle of the
// taint and untaint plugins. cmd/tfui binds positional args directly into Addrs
// and hands the value to Plugin.Activate.
type Input struct {
	// Addrs lists the resource addresses. Each one is passed individually to
	// terraform's `taint` or `untaint` command.
	Addrs []string
	// JSON signals the caller wants JSON-shaped stdout. Neither verb has stdout
	// content today; the field exists for symmetry with other plugins.
	JSON bool
	// AutoConfirm skips the interactive confirmation prelude. The cmd layer
	// sets it for non-interactive (headless/macro) invocations, mirroring
	// terraform's own prompt-free behavior for these verbs.
	AutoConfirm bool
	// OfferPlan makes the Done screen offer `p` to open Plan. Only the full TUI sets
	// it: Plan cannot be opened from the Done screen of a standalone session.
	OfferPlan bool
	// OnSuccess runs once every address succeeded, also in a retry. Optional: the view
	// that asked for the action sets it.
	OnSuccess func() tea.Cmd
}
