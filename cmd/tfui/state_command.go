package main

import (
	"context"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	"github.com/spf13/cobra"
)

func buildStateCommand(s *Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "state [verb] [args...]",
		Short: "Browse the state, or run a terraform state command",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return runStateVerb(s, args[0], args[1:])
			}
			return s.RunPlugin(cmd.Context(), "state", func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuistate.Plugin).Activate(tfuistate.Input{JSON: s.JSONStdout()})
			})
		},
	}
	return c
}

// runStateVerb leaves the terminal to `terraform state verb args...`, or to one
// `terraform taint` or `terraform untaint` for each address.
func runStateVerb(s *Session, verb string, args []string) error {
	command, calls := []string{"state", verb}, [][]string{args}
	if verb == "taint" || verb == "untaint" {
		command, calls = []string{verb}, argsPerAddress(verb, args)
	}
	svc, err := imperativeService(s, "state", strings.Join(command, " "), nil)
	if err != nil {
		return err
	}
	if verb == "identities" && s.JSONStdout() { // terraform requires the flag, which tfui took
		calls[0] = append([]string{"-json"}, args...)
	}
	svc.terraformHasTerminal = true
	return svc.run(func(ctx context.Context) error {
		for _, args := range calls {
			if _, err := svc.Passthrough(ctx, command, args, true); err != nil {
				return err
			}
		}
		return nil
	}, func() error { return s.emitRecorded(svc.recorder) })
}

// argsPerAddress returns, for each address in args, the flags in args and then the address.
// Without an address it returns the flags alone. What follows `--` counts as flags.
func argsPerAddress(command string, args []string) [][]string {
	var flags, addresses []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			flags = append(flags, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			addresses = append(addresses, arg)
			continue
		}
		flags = append(flags, arg)
		name, hasValue := extractFlagName(strings.TrimPrefix(arg[1:], "-"))
		if terraform.Flags(command)[name] && !hasValue && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if len(addresses) == 0 {
		return [][]string{flags}
	}
	var calls [][]string
	for _, address := range addresses {
		calls = append(calls, slices.Concat(flags, []string{address}))
	}
	return calls
}
