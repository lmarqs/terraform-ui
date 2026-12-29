package main

import (
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/spf13/cobra"
)

// knownValueFlags are the flags that take a value beside those terraform.TakesValue knows.
var knownValueFlags = map[string]bool{
	"chdir":          true,
	"workspace":      true,
	"input":          true,
	"backend-config": true,
	"plugin-dir":     true,
	"get":            true,
}

// commandLine turns the arguments of tfui into those that root parses, and returns apart
// what follows `--`. The arguments of a terraform state verb go behind a `--` of their own,
// where root leaves them alone.
func commandLine(root *cobra.Command, args []string) (parsed, extra []string) {
	own, verb, complete := splitStateVerb(root, args)
	switch {
	case !complete: // a `--` would become the value that the last flag lacks
		return append([]string{"state"}, normalizeArgs(own)...), nil
	case len(verb) > 0:
		return slices.Concat([]string{"state"}, normalizeArgs(own), []string{"--"}, verb), nil
	}
	args, extra = splitPassthrough(args)
	return normalizeArgs(args), extra
}

// splitStateVerb takes the global flags of tfui out of `state VERB ARGS...`. verb is the
// rest from VERB on, in the order typed, and empty when args is another command. Behind
// VERB, -state is terraform's: it names the file to change in place of the real state.
// complete is false when args is a state command whose last flag in own lacks its value.
func splitStateVerb(root *cobra.Command, args []string) (own, verb []string, complete bool) {
	inState := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(verb) > 0 && arg == "--" {
			return own, append(verb, args[i:]...), true
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			switch {
			case len(verb) > 0:
				verb = append(verb, arg)
			case inState && arg != "taint" && arg != "untaint":
				verb = []string{arg}
			case !inState && arg == "state":
				inState = true
			default:
				return nil, nil, true
			}
			continue
		}
		name, hasValue := extractFlagName(strings.TrimPrefix(arg[1:], "-"))
		flag := root.PersistentFlags().Lookup(name)
		switch {
		case flag != nil && (len(verb) == 0 || name != "state"):
			own = append(own, arg)
			if hasValue || flag.NoOptDefVal != "" {
				continue
			}
			i++
			if i == len(args) || args[i] == "--" {
				return own, verb, !inState
			}
			own = append(own, args[i])
		case len(verb) > 0:
			verb = append(verb, arg)
		default:
			return nil, nil, true
		}
	}
	return own, verb, true
}

func normalizeArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}

	out := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			out = append(out, args[i:]...)
			break
		}

		if arg == "-" || !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "--") {
			out = append(out, arg)
			continue
		}

		name, hasEquals := extractFlagName(arg[1:])

		if knownValueFlags[name] || terraform.TakesValue(name) {
			out = append(out, "-"+arg)
			if !hasEquals && i+1 < len(args) {
				i++
				out = append(out, args[i])
			}
			continue
		}

		if len(name) > 1 {
			out = append(out, "-"+arg)
			continue
		}

		out = append(out, arg)
	}

	return out
}

func extractFlagName(s string) (name string, hasEquals bool) {
	idx := strings.IndexByte(s, '=')
	if idx >= 0 {
		return s[:idx], true
	}
	return s, false
}

func splitPassthrough(args []string) (before, after []string) {
	for i, arg := range args {
		if arg == "--" {
			return args[:i], args[i+1:]
		}
	}
	return args, nil
}

// passthroughWarning tells a live run of verb that its `--` arguments go nowhere. The root
// command, whose name is verb too, plans with them.
func passthroughWarning(verb string, extraArgs []string, recording bool) string {
	if len(extraArgs) == 0 || recording || verb == "tfui" || verb == "plan" || verb == "apply" {
		return ""
	}
	return "warning: ignoring arguments after --: " + strings.Join(extraArgs, " ") + "; only a -macro or -dry-run run records them\n"
}
