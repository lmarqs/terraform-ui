package main

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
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
			input := tfuistate.Input{JSON: s.JSONStdout()}
			if len(args) > 0 {
				if args[0] != "taint" && args[0] != "untaint" {
					return runStateVerb(s, args[0], args[1:])
				}
				input.Subcommand = args[0]
				input.Targets = args[1:]
			}
			return s.RunPlugin(cmd.Context(), "state", func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuistate.Plugin).Activate(input)
			})
		},
	}
	return c
}

// runStateVerb leaves the terminal to `terraform state verb args...`.
func runStateVerb(s *Session, verb string, args []string) error {
	name := "state " + verb
	svc, err := imperativeService(s, "state")
	if err != nil {
		return err
	}
	if terraform.TakesSettings(name) {
		svc.flags = &config.CommandFlags{}
	}
	if verb == "identities" && s.JSONStdout() { // terraform requires the flag, which tfui took
		args = append([]string{"-json"}, args...)
	}
	svc.terraformHasTerminal = true
	return svc.run(name, func(ctx context.Context) error {
		_, err := svc.Passthrough(ctx, []string{"state", verb}, args, true)
		return err
	}, func() error { return s.emitRecorded(svc.recorder) })
}
