package sdk

import "slices"

// Pins is a set of resource addresses that the user pinned. It owns counting and the
// immutable toggle semantics that keep the snapshots that hold it safe to share.
type Pins []string

// Count returns the number of pinned addresses.
func (p Pins) Count() int { return len(p) }

// HasAny reports whether at least one address is pinned.
func (p Pins) HasAny() bool { return len(p) > 0 }

// Contains reports whether the address is pinned. Linear scan, for a
// single question. Callers asking about many addresses in one pass should take
// a Lookup instead.
func (p Pins) Contains(address string) bool { return slices.Contains(p, address) }

// Lookup returns a set-backed Contains. One gesture on a module row
// covers every resource beneath it, so a pin set is no longer single-digit and
// rendering asks about every descendant leaf of every visible row — a linear
// scan per question would make a keypress quadratic in the state's size.
func (p Pins) Lookup() func(address string) bool {
	set := p.set()
	return func(address string) bool {
		_, ok := set[address]
		return ok
	}
}

// Without returns a fresh Pins without the pins given. The receiver is
// never mutated.
func (p Pins) Without(pins Pins) Pins {
	dropped := pins.set()
	out := make(Pins, 0, len(p))
	for _, a := range p {
		if _, ok := dropped[a]; !ok {
			out = append(out, a)
		}
	}
	return out
}

func (p Pins) set() map[string]struct{} {
	set := make(map[string]struct{}, len(p))
	for _, a := range p {
		set[a] = struct{}{}
	}
	return set
}

// Toggle returns a fresh Pins with set semantics over the supplied group: when
// every address is already pinned the whole group is removed, otherwise the
// missing ones are appended. A single address therefore flips, and a group
// reached from one gesture — pinning a module row that covers many resources —
// completes before it clears, so a partly-pinned group never inverts.
// The receiver is never mutated.
func (p Pins) Toggle(addresses ...string) Pins {
	pinned := p.set()
	out := slices.Clone(p)
	for _, a := range addresses {
		if _, ok := pinned[a]; !ok {
			pinned[a] = struct{}{}
			out = append(out, a)
		}
	}
	if len(out) == len(p) {
		return p.Without(addresses)
	}
	return out
}

// Clone returns a defensive copy. nil input yields nil output.
func (p Pins) Clone() Pins {
	if p == nil {
		return nil
	}
	return append(Pins(nil), p...)
}
