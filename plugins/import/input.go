package tfimport

import tea "github.com/charmbracelet/bubbletea"

// Input is the typed DTO carrying parsed CLI flags into the import plugin's
// lifecycle. cmd/tfui/import_command.go binds positional args directly into
// Addr / ID and hands the value to Plugin.Activate.
type Input struct {
	// Addr is the resource address to import (terraform's first positional
	// argument).
	Addr string
	// ID is the cloud provider identifier the resource maps to (terraform's
	// second positional argument).
	ID string
	// JSON signals the caller wants JSON-shaped stdout. Import has no stdout
	// content today; the field exists for symmetry with other plugins.
	JSON bool
	// AutoConfirm skips the interactive confirmation prelude. The cmd layer
	// sets it for non-interactive (headless/macro) invocations, mirroring
	// terraform's own prompt-free behavior for this verb.
	AutoConfirm bool
	// OfferPlan makes the Done screen offer `p` to open Plan. The full TUI sets
	// it; standalone `tfui import` leaves it off because it has no Plan to open.
	OfferPlan bool
	// OnSuccess runs once the import succeeded, also in a retry. Optional: the view that
	// asked for the import sets it.
	OnSuccess func() tea.Cmd
}
