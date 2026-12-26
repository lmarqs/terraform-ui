package taint

// Input is the typed DTO carrying parsed CLI flags into the lifecycle of the
// taint and untaint plugins. cmd/tfui binds positional args directly into Addrs
// and hands the value to Plugin.Activate.
type Input struct {
	// Addrs lists the resource addresses. Each one is passed individually to
	// terraform's `taint` or `untaint` command.
	Addrs []string
	// MarkedPinned holds the addresses that the list the request came from shows as
	// pinned rows, so the confirmation can point there for the names it leaves out.
	MarkedPinned []string
	// Batch marks an action on the pins of the full TUI: its confirmation has to fit
	// the screen and identify every address, there or in the list.
	Batch bool
	// JSON signals the caller wants JSON-shaped stdout. Neither verb has stdout
	// content today; the field exists for symmetry with other plugins.
	JSON bool
	// AutoConfirm skips the interactive confirmation prelude. The cmd layer
	// sets it for non-interactive (headless/macro) invocations, mirroring
	// terraform's own prompt-free behavior for these verbs.
	AutoConfirm bool
	// OfferPlan makes the Done screen offer `p` to open Plan. The full TUI sets
	// it; standalone `tfui taint` and `tfui untaint` leave it off because they have
	// no Plan to open.
	OfferPlan bool
}
