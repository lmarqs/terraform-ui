// Package navigation owns which view is on the screen, the views to return to and how
// long a deferred request may still act (ADR-0004). It runs nothing itself: each change
// of view tells the App how the view on the screen continues.
package navigation

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type Config struct {
	Registry *plugin.Registry
	Cancel   func(sdk.Plugin) // cancels what the plugin runs
	Verb     string           // the standalone verb's plugin ID; empty in the full TUI
	// IsRequest reports the App's own requests that belong to a view, beside the SDK's.
	IsRequest func(tea.Msg) bool
}

// Entry is how the view on the screen continues.
type Entry int

const (
	Stay     Entry = iota // as it is; also Home
	Tick                  // it still loads: restart its clock
	Activate              // as on a first entry
	Reopen                // through its sdk.Reopener
)

// Change is what a change of view leaves to the App.
type Change struct {
	View     sdk.Plugin // the view on the screen, nil for Home
	Entry    Entry
	WentHome bool // the return path ended, not merely popped to a Home it began on
	Quits    bool // standalone: nothing is left; the active view stays, since its output is still read
}

// Navigation is the active view and its return path. A nil view is Home.
type Navigation struct {
	cfg    Config
	active sdk.Plugin
	below  []sdk.Plugin // the return path, the next view to return to last
	turn   uint64       // counts what ends earlier requests; see origin
	pins   uint64       // counts what ends the pins; see origin
}

func New(cfg Config) *Navigation { return &Navigation{cfg: cfg} }

// Active returns the view on the screen, nil on Home.
func (n *Navigation) Active() sdk.Plugin { return n.active }

// Below returns a copy of the return path, where nil is Home.
func (n *Navigation) Below() []sdk.Plugin { return slices.Clone(n.below) }

// Start shows p with nothing underneath.
func (n *Navigation) Start(p sdk.Plugin) {
	n.dropPath(p)
	n.show(p)
}

// Step shows p as a workflow step over the active view, which it does not cancel.
func (n *Navigation) Step(p sdk.Plugin) {
	n.below = append(n.below, n.active)
	n.show(p)
}

// Open shows p by its NavBehavior, or returns to it if it is in the return path.
func (n *Navigation) Open(p sdk.Plugin) Change {
	entry := Activate
	if i := slices.Index(n.below, p); i >= 0 {
		above := append(slices.Clone(n.below[i+1:]), n.active)
		// Before the views above close: cancelling one can change its result.
		if n.leavesAsItWas(above[0]) {
			entry = reopened(p)
		}
		for _, view := range above {
			n.close(view)
		}
		n.below = n.below[:i]
	} else if nav := n.behavior(p); p != n.active || nav != plugin.NavPush {
		n.leaveFor(nav)
	}
	logging.Logger().Debug("plugin.activate", "id", p.ID())
	n.show(p)
	return Change{View: p, Entry: entry}
}

// The exits share one rule: a view that asks to end is cancelled, while one that the
// user closes is cancelled only if it is not busy, since terraform then holds a lock.

// Deactivate ends the active view, which asked for it.
func (n *Navigation) Deactivate() Change {
	if n.active == nil {
		return Change{}
	}
	n.cfg.Cancel(n.active)
	if n.active.ID() == n.cfg.Verb {
		return Change{View: n.active, Quits: true}
	}
	return n.leave()
}

// LastFrameClosed ends the active view after the user closed its last frame, unless
// that uncovered the view's own result.
func (n *Navigation) LastFrameClosed() Change {
	if _, ok := n.active.(sdk.ResultScreen); ok {
		return Change{View: n.active}
	}
	n.cancelUnlessBusy()
	return n.leave()
}

// GoHome leaves the active view and its return path for Home.
func (n *Navigation) GoHome() Change {
	n.cancelUnlessBusy()
	return n.home()
}

// PickerDone goes back from the picker id after its Context switch, which has already
// reset it. Another pushed view stays on the screen, and is loaded again if the switch
// reset it. Any other view stays as the switch left it, because loading one can run
// terraform unasked.
func (n *Navigation) PickerDone(id string) Change {
	switch {
	case n.active == nil:
		return Change{}
	case n.active.ID() == id && len(n.below) == 0:
		n.show(nil)
		return Change{}
	case n.active.ID() == id:
		return n.back()
	}
	// Returning to the finished picker would activate it and switch the Context again.
	n.below = slices.DeleteFunc(n.below, func(v sdk.Plugin) bool { return v != nil && v.ID() == id })
	if n.behavior(n.active) != plugin.NavPush {
		return Change{}
	}
	return Change{View: n.active, Entry: resumed(n.active)}
}

// PickerRefused goes back from the picker id after its Context switch was refused, unless
// it still shows a list to choose again from. Unlike PickerDone it never activates the
// view below, which could run terraform in the member that was just refused. That view
// shows as it was, or Home does if opening the picker left it with nothing to show.
func (n *Navigation) PickerRefused(id string) Change {
	picker, ok := n.active.(sdk.Stackable)
	if !ok || n.active.ID() != id || !picker.Stack().IsEmpty() {
		return Change{}
	}
	if len(n.below) == 0 {
		return n.home()
	}
	last := len(n.below) - 1
	view, entry := n.below[last], Stay
	if view != nil {
		entry = resumed(view)
	}
	if entry == Activate {
		return n.home()
	}
	n.below = n.below[:last]
	n.show(view)
	return Change{View: view, Entry: entry}
}

func (n *Navigation) leave() Change {
	switch {
	case len(n.below) > 0:
		return n.back()
	case n.cfg.Verb != "":
		return Change{View: n.active, Quits: true}
	}
	return n.home()
}

func (n *Navigation) back() Change {
	last := len(n.below) - 1
	view, entry := n.below[last], Activate
	switch {
	case view == nil:
		entry = Stay
	case n.leavesAsItWas(n.active):
		entry = resumed(view)
	}
	n.below = n.below[:last]
	n.show(view)
	return Change{View: view, Entry: entry}
}

func (n *Navigation) home() Change {
	n.dropPath(n.active)
	n.pins++
	n.show(nil)
	return Change{WentHome: true}
}

// leavesAsItWas reports whether the view directly below stays as it was when view
// ends. Any other view either cancelled the one below or changed what it shows.
func (n *Navigation) leavesAsItWas(view sdk.Plugin) bool {
	result, ok := view.(sdk.ResultScreen)
	return n.behavior(view) == plugin.NavSwitch || ok && result.ResultFailed()
}

// resumed is how a view that stayed as it was continues. Activating it would reset a
// form or run a stale plan again, so only one that was reset meanwhile is activated.
func resumed(view sdk.Plugin) Entry {
	if s, ok := view.(sdk.Stackable); ok && s.Stack().IsEmpty() {
		return Activate
	}
	if s, ok := view.(sdk.Statusable); ok {
		switch s.Status() {
		case sdk.StatusIdle:
			return Activate
		case sdk.StatusLoading:
			return Tick // its last tick went to the view that covered it
		}
	}
	return Stay
}

// reopened is how such a view continues when the user asks for it by name. Unlike
// resumed, it runs again what failed.
func reopened(view sdk.Plugin) Entry {
	if _, ok := view.(sdk.Reopener); ok {
		return Reopen
	}
	if s, ok := view.(sdk.Statusable); ok && s.Status() == sdk.StatusError {
		return Activate
	}
	return resumed(view)
}

// leaveFor leaves the active view for one that enters by nav: it cancels the view,
// unless the new one only covers it, and updates the return path.
func (n *Navigation) leaveFor(nav plugin.NavBehavior) {
	overMenuView := nav == plugin.NavSwitch && n.active != nil && n.cfg.Registry.MenuVisible(n.active.ID())
	if overMenuView && n.behavior(n.active) != plugin.NavSwitch {
		n.below = append(n.below, n.active)
		return
	}
	if nav == plugin.NavPush {
		if n.active != nil {
			n.cfg.Cancel(n.active)
		}
		n.below = append(n.below, n.active)
		return
	}
	if n.active != nil {
		n.close(n.active)
	}
	if !overMenuView { // else one analysis view replaces another over the same view
		n.dropPath(n.active)
	}
}

// dropPath closes the views to return to. except can be among them, and its caller
// decides whether to cancel it.
func (n *Navigation) dropPath(except sdk.Plugin) {
	for _, view := range n.below {
		if view != nil && view != except {
			n.close(view)
		}
	}
	n.below = nil
}

// close cancels a view and leaves it on its root frame. A covered view may still load,
// or have details or a confirmation open that its next entry must not find.
func (n *Navigation) close(view sdk.Plugin) {
	n.cfg.Cancel(view)
	if s, ok := view.(sdk.Stackable); ok {
		s.Stack().Clear()
	}
}

func (n *Navigation) cancelUnlessBusy() {
	if b, ok := n.active.(sdk.Busy); !ok || !b.Busy() {
		n.cfg.Cancel(n.active)
	}
}

func (n *Navigation) behavior(p sdk.Plugin) plugin.NavBehavior {
	return n.cfg.Registry.NavBehaviorFor(p.ID())
}

func (n *Navigation) show(p sdk.Plugin) {
	logging.Logger().Debug("view.transition", "from", viewID(n.active), "to", viewID(p))
	n.active = p
	n.turn++
}

func viewID(p sdk.Plugin) string {
	if p == nil {
		return "home"
	}
	return p.ID()
}
