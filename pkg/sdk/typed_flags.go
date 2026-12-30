package sdk

import (
	"slices"
	"strconv"
	"strings"
)

// TypedFlags are the terraform flags of tfui's command line, such as "-target=a.b" or
// "-lock=true", in the order typed. Behind a "--" stand the arguments that followed it there.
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

// TurnedOn reports whether the switch name is typed and on, as terraform reads it: the last
// one wins, and without a value it is on. It also is with a value that is no boolean, for
// terraform to reject.
func (f TypedFlags) TurnedOn(name string) bool {
	on := false
	for _, flag := range f {
		typed, value, _ := strings.Cut(flag, "=")
		if typed == "-"+name || typed == "--"+name {
			parsed, err := strconv.ParseBool(value)
			on = parsed || err != nil
		}
	}
	return on
}

// Split returns the flags, and apart the arguments that follow a "--".
func (f TypedFlags) Split() (flags, after TypedFlags) {
	if i := slices.Index(f, "--"); i >= 0 {
		return f[:i], f[i+1:]
	}
	return f, nil
}

// With returns the flags with values as the only ones of the flag name, or without that flag
// when there is none. What follows a "--" stays.
func (f TypedFlags) With(name string, values ...string) TypedFlags {
	flags, _ := f.Split()
	next := flags.Keep(func(other string) bool { return other != name })
	for _, value := range values {
		next = append(next, "-"+name+"="+value)
	}
	return append(next, f[len(flags):]...)
}

// Keep returns the flags whose name keep accepts.
func (f TypedFlags) Keep(keep func(name string) bool) TypedFlags {
	return slices.DeleteFunc(slices.Clone(f), func(flag string) bool {
		name, _, _ := strings.Cut(flag, "=")
		return !keep(strings.TrimPrefix(name, "-"))
	})
}
