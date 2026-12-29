package sdk

import (
	"slices"
	"strings"
)

// TypedFlags are the terraform flags of tfui's command line, such as "-target=a.b" or
// "-lock=true", in the order typed.
type TypedFlags []string

// Values returns the values of the flag name. It also reads the arguments after --, which
// stay as typed: a flag can have two dashes there, and its value can be the next argument.
func (f TypedFlags) Values(name string) []string {
	var values []string
	for i, flag := range f {
		typed, value, hasValue := strings.Cut(flag, "=")
		switch {
		case typed != "-"+name && typed != "--"+name:
		case hasValue:
			values = append(values, value)
		case i+1 < len(f):
			values = append(values, f[i+1])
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
