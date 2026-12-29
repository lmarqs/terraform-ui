package sdk

import tea "github.com/charmbracelet/bubbletea"

// PinSet is the pins that a view shows and lets the user change. What works on one does
// not know whose pins they are.
type PinSet interface {
	Pinned() Pins
	// Toggle flips the addresses with the set semantics of Pins.Toggle.
	Toggle(addresses ...string) tea.Cmd
	Clear() tea.Cmd
}

// ContextPins returns the pins of the Context, which are the targets of every plan. The App
// changes them.
func (b *PluginBase) ContextPins() PinSet { return contextPins{b} }

type contextPins struct{ base *PluginBase }

func (p contextPins) Pinned() Pins                       { return p.base.GetCtx().Pins }
func (p contextPins) Toggle(addresses ...string) tea.Cmd { return p.base.PinFn(addresses...) }
func (p contextPins) Clear() tea.Cmd                     { return p.base.ClearPinsFn() }

// OwnPins are pins that a view keeps for itself, so they shape no command of another view.
type OwnPins struct {
	pins    Pins
	changed func()
}

// NewOwnPins returns an empty set that calls changed after every change.
func NewOwnPins(changed func()) *OwnPins { return &OwnPins{changed: changed} }

func (p *OwnPins) Pinned() Pins { return p.pins }

func (p *OwnPins) Toggle(addresses ...string) tea.Cmd { return p.set(p.pins.Toggle(addresses...)) }

func (p *OwnPins) Clear() tea.Cmd { return p.set(nil) }

func (p *OwnPins) set(pins Pins) tea.Cmd {
	p.pins = pins
	p.changed()
	return nil
}
