package sdk

import (
	tea "github.com/charmbracelet/bubbletea"

	"log/slog"
)

// PluginDeps is the dependency-injection container handed to each plugin at
// Init. It exposes process-lifetime collaborators (Service, Logger) plus two
// live channels into the App's immutable terraform Context: a getter and a
// pin toggle.
//
// Rule of thumb: if a value affects what terraform sees (targets, var-files,
// parallelism, …) it lives on Context — read it via Context() at the top of
// every terraform-affecting operation. PluginDeps fields are stable for the
// life of the plugin; Context is replaced atomically by the App on
// chdir/workspace/pin changes (ADR-0018).
type PluginDeps struct {
	// Logger is the structured logger for debug output. Plugins should use
	// this instead of the global slog to enable testability.
	Logger *slog.Logger
	// Service is the unscoped terraform service handle. Plugins that run
	// terraform should use Context().Service which is scoped to the active
	// chdir; Service is exposed only as a fallback for plugins that have
	// not yet observed a ContextChangedEvent.
	Service Service
	// Context returns the active immutable Context snapshot. Always returns
	// non-nil after the first ContextChangedEvent; before that, returns a
	// minimal bootstrap snapshot derived from Service.
	Context func() *Context
	// Screen returns the current size of the terminal, for a prompt that has to fit
	// it. View gets the size of the plugin's own area as arguments.
	Screen func() Screen
	// RequestAssessment asks the host to assess summary against the policy the
	// active Context selects; a nil summary makes the host run the plan first.
	// It returns the request's ID at once; the result arrives as a
	// RiskAssessedEvent carrying that ID. Every host provides it. Call it only on
	// the Update loop (Init, Update, Activate or an event handler), never inside a
	// Cmd: it captures the active Context and numbers the request.
	RequestAssessment func(summary *PlanSummary) (AssessmentID, tea.Cmd)
	// RequestPlan asks the host to plan the active Context, with its pins as the
	// targets, without loading a risk policy. It returns the request's ID at once;
	// the result arrives as a PlanFetchedEvent carrying that ID. Every host
	// provides it, and it follows RequestAssessment's calling rules. A plan that
	// completes meanwhile cancels the request, so handle PlanCompletedEvent too.
	RequestPlan func() (PlanRequestID, tea.Cmd)
	// PlanCurrent reports whether the plan of the PlanCompletedEvent whose Request
	// is run may still be applied. Ask when it matters and keep no copy: a pin
	// change, an invalidation or a newer plan changes the answer. Call it only on
	// the Update loop.
	PlanCurrent func(run AssessmentID) bool
	// ReloadSettings reads the tfui.hcl settings of the active Context's directory
	// again, for a ContextSwitchRequestMsg with Selected set to use. Call it before
	// terraform changes the workspace, and change nothing when it returns an error.
	// Call it only on the Update loop.
	ReloadSettings func() error
	// Pin toggles resource addresses into or out of the active Context's Pins
	// as one group (see Pins.Toggle). Returns a tea.Cmd that emits the request
	// to the App; the actual Pins change becomes visible to the plugin on the
	// next ContextChangedEvent. Plugins must NEVER mutate Pins directly.
	Pin func(addresses ...string) tea.Cmd
	// ClearPins removes every pin from the active Context.
	// Returns a tea.Cmd with the same semantics as Pin.
	ClearPins func() tea.Cmd
}
