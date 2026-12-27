package sdk

import (
	"io"
	"log/slog"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// PluginBase is an embeddable struct that absorbs the dependency-injection
// boilerplate every plugin used to repeat: storing the Service / Logger / pin
// callbacks, surfacing ID / Name / Description, and rebinding the scoped
// Service when the context changes.
//
// Plugins compose it like so:
//
//	type Plugin struct {
//	    sdk.PluginBase
//	    // plugin-specific fields…
//	}
//
//	func New(svc sdk.Service) sdk.Plugin {
//	    return &Plugin{PluginBase: sdk.NewPluginBase("plan", "Plan", "Review terraform plan changes")}
//	}
//
//	func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
//	    e.InitBase(deps)
//	    e.reset()
//	    return nil
//	}
type PluginBase struct {
	id, name, description string

	// Svc is the chdir-scoped Service — rebound on every ContextChangedEvent
	// by HandleContextChangedDefault. Plugins that have not yet observed an
	// event fall back to the unscoped Service captured at Init.
	Svc Service
	// Log is the structured logger. Always non-nil after NewPluginBase.
	Log *slog.Logger
	// GetCtx returns the live immutable Context snapshot. Set by InitBase.
	GetCtx func() *Context
	// Screen returns the current size of the terminal. Set by InitBase.
	Screen func() Screen
	// PinFn toggles a group of resource addresses. Set by InitBase.
	PinFn func(...string) tea.Cmd
	// ClearPinsFn removes every pin. Set by InitBase.
	ClearPinsFn func() tea.Cmd
}

// NewPluginBase builds a base with metadata fields populated and a discard
// logger pre-seeded so plugins remain safe to use before Init is called.
func NewPluginBase(id, name, description string) PluginBase {
	return PluginBase{
		id:          id,
		name:        name,
		description: description,
		Screen:      func() Screen { return DefaultScreen },
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// ID returns the plugin's stable identifier.
func (b *PluginBase) ID() string { return b.id }

// Name returns the human-readable display name.
func (b *PluginBase) Name() string { return b.name }

// Description returns the one-line summary of the plugin's purpose.
func (b *PluginBase) Description() string { return b.description }

// InitBase wires deps onto the base. Embedders call this from their own
// Init(deps *PluginDeps) tea.Cmd before any plugin-specific setup.
func (b *PluginBase) InitBase(deps *PluginDeps) {
	b.Svc = deps.Service
	if deps.Logger != nil {
		b.Log = deps.Logger
	}
	if deps.Screen != nil {
		b.Screen = deps.Screen
	}
	b.GetCtx = deps.Context
	b.PinFn = deps.Pin
	b.ClearPinsFn = deps.ClearPins
}

// HandleContextChangedDefault implements the standard service-rebind that
// almost every plugin needs. Returns true if the embedder should proceed with
// its own reset / refresh; false if the event is a no-op (Next == nil).
//
// Pins-unaware plugins (output, validate, …) call this directly and
// full-reset on true. Plugins that distinguish a pin toggle from a switch
// (plan, apply, console, state) go through ReactToContext, which calls this on the
// switch path.
func (b *PluginBase) HandleContextChangedDefault(ev ContextChangedEvent) bool {
	if ev.Next == nil {
		return false
	}
	if ev.Next.Service != nil {
		b.Svc = ev.Next.Service
	}
	return true
}

// ReactToContext is the canonical shape for reacting to a Context replacement,
// shared by the plugins that distinguish a pin toggle from a chdir/workspace
// switch (plan, apply, console, state). It:
//   - no-ops when Next is nil;
//   - on a pins-only change (OnlyPinsChanged), runs onPins and preserves state —
//     the service is unchanged, so it is not rebound;
//   - otherwise rebinds the service (HandleContextChangedDefault) and runs
//     onReset for the full reset.
//
// onPins may be nil (e.g. apply has nothing to re-sync on a pin change); onReset
// is always required. Plugins that only ever full-reset should keep calling
// HandleContextChangedDefault directly rather than pass a trivial onPins.
func (b *PluginBase) ReactToContext(ev ContextChangedEvent, onPins, onReset func()) tea.Cmd {
	if ev.Next == nil {
		return nil
	}
	if ev.OnlyPinsChanged() {
		if onPins != nil {
			onPins()
		}
		return nil
	}
	b.HandleContextChangedDefault(ev)
	onReset()
	return nil
}

// PinnedAddresses returns the addresses pinned in the current Context.
// Returns nil when GetCtx is unset (e.g., before Init), so it is always safe
// to call.
func (b *PluginBase) PinnedAddresses() []string {
	if b.GetCtx == nil {
		return nil
	}
	return []string(b.GetCtx().Pins)
}

// ResolvePins returns the listed addresses that the active Context's pins
// select, and the pins that select none of them (see Pins.Resolve).
func (b *PluginBase) ResolvePins(listed []string) (selected []string, unlisted Pins) {
	return b.GetCtx().Pins.Resolve(listed)
}

// PinnedCount satisfies sdk.Pinnable. Returns 0 when GetCtx is unset
// (e.g., before Init).
func (b *PluginBase) PinnedCount() int {
	if b.GetCtx == nil {
		return 0
	}
	return b.GetCtx().Pins.Count()
}

// HasPins reports whether the active Context has at least one pinned address.
func (b *PluginBase) HasPins() bool {
	if b.GetCtx == nil {
		return false
	}
	return b.GetCtx().Pins.HasAny()
}

// IsPinned reports whether a pin selects the supplied address.
func (b *PluginBase) IsPinned(address string) bool {
	if b.GetCtx == nil {
		return false
	}
	return b.GetCtx().Pins.Contains(address)
}

// PinnedLookup returns a set-backed membership predicate over the active
// Context's pins, for callers that ask about many addresses in one pass — tree
// rendering resolves every descendant leaf of every visible module row. Returns
// nil when GetCtx is unset (e.g., before Init), which readers treat the same as
// an empty pin set.
func (b *PluginBase) PinnedLookup() func(address string) bool {
	if b.GetCtx == nil {
		return nil
	}
	return b.GetCtx().Pins.Lookup()
}

// FollowPins returns request as one that closes when the pins change. targets are
// the addresses it acts on, which the pins have to keep selecting: a request
// travels as a message, so a pin can go before this call takes its copy of them.
func (b *PluginBase) FollowPins(request InputRequest, targets []string) InputRequest {
	pins := slices.Clone(b.PinnedAddresses())
	prompt, reword := request.Prompt, request.Reword
	request.Reword = func() (string, string) {
		selected := b.PinnedLookup()
		unselected := func(target string) bool { return !selected(target) }
		if !slices.Equal(b.PinnedAddresses(), pins) || slices.ContainsFunc(targets, unselected) {
			return prompt, "the pinned resources are different now"
		}
		if reword == nil {
			return prompt, ""
		}
		return reword()
	}
	return request
}
