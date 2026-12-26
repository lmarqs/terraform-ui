package sdk

import "strings"

// Pins is the set of resource addresses pinned by the user within a Context.
// It owns counting, which addresses a pin selects, and the immutable toggle
// semantics that keep Context snapshots safe to share. Pins are scoped to a
// Context — they die on chdir/workspace switch.
//
// A pin selects its own address and, as terraform reads a -target, every
// instance of the resource it names without an instance key.
type Pins []string

// Count returns the number of pinned addresses.
func (p Pins) Count() int { return len(p) }

// HasAny reports whether at least one address is pinned.
func (p Pins) HasAny() bool { return len(p) > 0 }

// Contains reports whether a pin selects the address. Linear scan, for a
// single question. Callers asking about many addresses in one pass should take
// a Lookup instead.
func (p Pins) Contains(address string) bool {
	resource := withoutInstanceKey(address)
	for _, a := range p {
		if a == address || a == resource {
			return true
		}
	}
	return false
}

// Lookup returns a set-backed Contains. One gesture on a module row
// covers every resource beneath it, so a pin set is no longer single-digit and
// rendering asks about every descendant leaf of every visible row — a linear
// scan per question would make a keypress quadratic in the state's size.
func (p Pins) Lookup() func(address string) bool {
	set := p.set()
	return func(address string) bool {
		if _, ok := set[address]; ok {
			return true
		}
		_, ok := set[withoutInstanceKey(address)]
		return ok
	}
}

// Resolve returns the listed addresses that the pins select, each once and in
// pin order, and the pins that select none of them.
func (p Pins) Resolve(listed []string) (selected []string, unlisted Pins) {
	set := p.set()
	byPin := make(map[string][]string, len(p))
	seen := make(map[string]struct{}, len(listed))
	for _, address := range listed {
		if _, ok := seen[address]; ok {
			continue
		}
		seen[address] = struct{}{}
		resource := withoutInstanceKey(address)
		if _, ok := set[address]; ok {
			byPin[address] = append(byPin[address], address)
		}
		if _, ok := set[resource]; ok && resource != address {
			byPin[resource] = append(byPin[resource], address)
		}
	}

	taken := make(map[string]struct{}, len(seen))
	for _, pin := range p {
		if len(byPin[pin]) == 0 {
			unlisted = append(unlisted, pin)
		}
		for _, address := range byPin[pin] {
			if _, ok := taken[address]; !ok {
				taken[address] = struct{}{}
				selected = append(selected, address)
			}
		}
	}
	return selected, unlisted
}

// Without returns a fresh Pins without exactly the pins given. The receiver is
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

// withoutInstanceKey returns address without its resource's instance key, or
// address itself when it has none. The keys of its modules stay: terraform
// matches those exactly.
func withoutInstanceKey(address string) string {
	open := -1
	if key, ok := strings.CutSuffix(address, `"]`); ok {
		// Terraform escapes a quote inside a key, so the last bare `["` opens it.
		open = strings.LastIndex(key, `["`)
	} else if key, ok := strings.CutSuffix(address, "]"); ok {
		open = strings.LastIndex(key, "[")
	}
	if open < 0 {
		return address
	}
	return address[:open]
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
//
// Clearing an address drops every pin that selects it, so a pin on a whole
// resource goes with any one of its instances: toggling narrows that pin away
// rather than leaving the row selected or guessing the other instances.
// The receiver is never mutated.
func (p Pins) Toggle(addresses ...string) Pins {
	selected := p.Lookup()
	var missing, selectors Pins
	for _, a := range addresses {
		selectors = append(selectors, a, withoutInstanceKey(a))
		if !selected(a) {
			missing = append(missing, a)
		}
	}
	if len(missing) == 0 {
		return p.Without(selectors)
	}

	out := make(Pins, 0, len(p)+len(addresses))
	out = append(out, p...)
	pinned := p.set()
	for _, a := range missing {
		if _, ok := pinned[a]; ok {
			continue
		}
		pinned[a] = struct{}{}
		out = append(out, a)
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
