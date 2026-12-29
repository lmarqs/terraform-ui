package sdk

import (
	"slices"
	"strings"
)

// TypedFlags are the terraform flags of tfui's command line, such as "-target=a.b" or
// "-lock", in the order typed.
type TypedFlags []string

// Values returns the values of the flag name, "" for one without a value.
func (f TypedFlags) Values(name string) []string {
	var values []string
	for _, flag := range f {
		if typed, value, _ := strings.Cut(flag, "="); typed == "-"+name {
			values = append(values, value)
		}
	}
	return values
}

// Keep returns the flags whose name keep accepts.
func (f TypedFlags) Keep(keep func(name string) bool) TypedFlags {
	return slices.DeleteFunc(slices.Clone(f), func(flag string) bool {
		name, _, _ := strings.Cut(flag, "=")
		return !keep(strings.TrimPrefix(name, "-"))
	})
}
