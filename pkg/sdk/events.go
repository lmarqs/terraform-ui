package sdk

import tea "github.com/charmbracelet/bubbletea"

type Event interface {
	tea.Msg
	event()
}

// ContextSwitchRequestMsg is emitted by the chdir / workspace plugins to
// request the App rebuild and replace the immutable Context.
//
// The App owns path resolution: Chdir is the member path as tfui.hcl gives it. With
// Selected set, the directory stays the active Context's, and Chdir is not read.
//
// Plugins do NOT subscribe to this message — it is a request to the App.
// Subscribe to ContextChangedEvent for notifications about Context updates.
type ContextSwitchRequestMsg struct {
	Chdir     Chdir     // relative member path (required)
	Workspace Workspace // empty for the one terraform has selected in Chdir
	// Selected says that terraform is already on Workspace. The sender called
	// ReloadSettings before its terraform command and stays Busy from then until the
	// Context changes, so nothing else runs, and the App follows with those settings
	// and without its busy-guard.
	Selected bool
	// Closes is the ID of the picker that is done, so the App goes back from it if
	// it is still on the screen. Empty keeps the view open.
	Closes string
}

// PinToggleRequestMsg asks the App to toggle a group of pinned addresses on the
// active Context, with the set semantics of Pins.Toggle. One gesture carries the
// whole group — a module row covers every resource beneath it — so the App
// replaces the Context once and dispatches a single ContextChangedEvent.
// Plugins emit this via PluginDeps.Pin.
type PinToggleRequestMsg struct {
	Addresses []string
}

// PinClearRequestMsg asks the App to remove every pin from the active Context.
// Plugins emit this via PluginDeps.ClearPins.
type PinClearRequestMsg struct{}

// EditRequestMsg asks the App to open $EDITOR at the source of a set of
// addresses. The browsers emit it; only the App holds the source index.
type EditRequestMsg struct {
	Addresses []string
}

// TaintRequestMsg asks the App to activate the taint plugin against a set of
// addresses. The browsers emit it; only the App knows whether the plugin is
// registered and how to push it onto the nav stack.
type TaintRequestMsg struct {
	Addresses []string
	// MarkedPinned holds the leading addresses, which the sender's list shows as
	// pinned rows. It is empty when that list is hidden or hides one of them.
	MarkedPinned []string
	// Batch marks an action on the pins: its confirmation has to fit the screen and
	// identify every address, there or in the list.
	Batch bool
}

// UntaintRequestMsg asks the App to activate the untaint plugin against a set
// of addresses.
type UntaintRequestMsg struct {
	Addresses []string
	// MarkedPinned holds the leading addresses, which the sender's list shows as
	// pinned rows. It is empty when that list is hidden or hides one of them.
	MarkedPinned []string
	// Batch marks an action on the pins: its confirmation has to fit the screen and
	// identify every address, there or in the list.
	Batch bool
}

// ActionRefusedMsg asks the App to say why an action did not start. The message
// stays under the current screen until the next key.
type ActionRefusedMsg struct {
	Reason string
}

// ImportRequestMsg asks the App to activate the import plugin with the address
// pre-filled.
type ImportRequestMsg struct {
	Address string
	// Batch marks an address that came from the pins: the confirmation closes
	// when they change.
	Batch bool
}

// ContextChangeReason records why the app replaced the Context, so plugins
// react to the app's intent instead of inferring it from a Prev/Next diff. The
// zero value is ContextSwitched — the conservative default that triggers a full
// reset, so any event built without an explicit reason is safe.
type ContextChangeReason int

const (
	// ContextSwitched marks a chdir or workspace change (or the initial build):
	// plugins fully reset state derived from the previous Context.
	ContextSwitched ContextChangeReason = iota
	// ContextPinsChanged marks a pin toggle/clear: working dir and workspace are
	// unchanged, so plugins preserve UI and only re-sync the pin set.
	ContextPinsChanged
	// ContextPinsPruned marks the App unpinning addresses a completed plan no
	// longer changes, so that plan stays current.
	ContextPinsPruned
)

// ContextChangedEvent is dispatched by the app whenever the immutable Context
// is replaced (chdir change, workspace change, pin toggle). Reason carries the
// app's intent; plugins implement ContextChangedHandler and, unless
// OnlyPinsChanged, perform a full reset of any derived state.
type ContextChangedEvent struct {
	Prev   *Context
	Next   *Context
	Reason ContextChangeReason
}

func (ContextChangedEvent) event() {}

// OnlyPinsChanged reports whether this change replaced only the pins rather
// than switching chdir/workspace. It reads the app-supplied Reason — NOT a
// Prev/Next diff — so a same-chdir re-selection (which also nulls pins) is
// correctly treated as a switch and drives a full reset, not a pin-only update.
func (e ContextChangedEvent) OnlyPinsChanged() bool {
	return e.Reason == ContextPinsChanged || e.Reason == ContextPinsPruned
}

// ContextChangedHandler is implemented by plugins that need to react to the
// app replacing its immutable Context.
type ContextChangedHandler interface {
	HandleContextChanged(ContextChangedEvent) tea.Cmd
}

// PlanCompletedEvent publishes the plan Plan reviewed. Context is the Context
// the plan ran against. Before dispatching the event, the App unpins the
// addresses the plan no longer changes.
//
// Request identifies the plan run: it is the ID of the RequestAssessment call
// Plan made when the plan finished. That request's RiskAssessedEvent may never
// be dispatched, so the ID serves only to identify the run. Host request IDs grow
// with every request, so it orders the plan against other plans and against
// invalidations: the App also drops the event when a newer plan's completion, a
// plan invalidation or a Context change came after that request. The one
// Context change that does not count is the unpin of addresses that this plan or
// an earlier one no longer changes, which the App makes itself.
type PlanCompletedEvent struct {
	Context       *Context
	Request       AssessmentID
	Summary       *PlanSummary
	ResourceCount int
	PlanFile      string
}

func (PlanCompletedEvent) event() {}

type PlanInvalidatedEvent struct{}

func (PlanInvalidatedEvent) event() {}

// AssessmentID identifies one PluginDeps.RequestAssessment call. The host never
// reuses one, and issues them from one counter shared with PlanRequestID, so a
// later request always has the greater ID. The host never issues zero, and the App
// does not special-case it.
type AssessmentID uint64

// RiskAssessedEvent carries the result of PluginDeps.RequestAssessment. Every
// plugin receives it, so a requester accepts only the event whose Request is the
// ID its call returned. The App dispatches it only while no plan invalidation or
// Context change other than a ContextPinsPruned one happened since the request;
// it may dispatch the result of a request its requester cancelled. Err reports a
// failed plan fetch, which leaves Assessment empty.
// Hint tells how to resolve the failure behind Assessment.ErrorCode, or is
// empty; DiagnosticError renders the two together.
type RiskAssessedEvent struct {
	Request    AssessmentID
	Summary    *PlanSummary
	Assessment PolicyAssessment
	Hint       string
	Err        error
}

func (RiskAssessedEvent) event() {}

// PlanRequestID identifies one PluginDeps.RequestPlan call. The host never
// reuses one, and issues them from the counter it shares with AssessmentID, so a
// later request always has the greater ID. The host never issues zero.
type PlanRequestID uint64

// PlanFetchedEvent carries the result of PluginDeps.RequestPlan: the plan the
// host ran, or terraform's error in Err. Every plugin receives it, so a
// requester accepts only the event whose Request is the ID its call returned.
// The App dispatches it only while no plan invalidation or Context change other
// than a ContextPinsPruned one happened since the request.
type PlanFetchedEvent struct {
	Request PlanRequestID
	Summary *PlanSummary
	Err     error
}

func (PlanFetchedEvent) event() {}

type LockDetectedEvent struct {
	Lock *StateLock
}

func (LockDetectedEvent) event() {}

type LockClearedEvent struct{}

func (LockClearedEvent) event() {}

type StateRefreshedEvent struct{}

func (StateRefreshedEvent) event() {}

type PlanCompletedHandler interface {
	HandlePlanCompleted(PlanCompletedEvent) tea.Cmd
}

type PlanInvalidatedHandler interface {
	HandlePlanInvalidated(PlanInvalidatedEvent) tea.Cmd
}

type PlanFetchedHandler interface {
	HandlePlanFetched(PlanFetchedEvent) tea.Cmd
}

type RiskAssessedHandler interface {
	HandleRiskAssessed(RiskAssessedEvent) tea.Cmd
}

type LockDetectedHandler interface {
	HandleLockDetected(LockDetectedEvent) tea.Cmd
}

type LockClearedHandler interface {
	HandleLockCleared(LockClearedEvent) tea.Cmd
}

type StateRefreshedHandler interface {
	HandleStateRefreshed(StateRefreshedEvent) tea.Cmd
}
