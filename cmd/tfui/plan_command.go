package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	"github.com/spf13/cobra"
)

func buildPlanCommand(s *Session) *cobra.Command {
	var input tfuiplan.Input
	var lock bool
	var lockTimeout string
	var variables variableFlags
	var refresh bool

	c := &cobra.Command{
		Use:   "plan",
		Short: "Run terraform plan",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			input.JSON = s.JSONStdout()
			s.cfg.CommandFlags = config.CommandFlags{Lock: lockModeFrom(cmd, lock), LockTimeout: sdk.LockTimeout(lockTimeout)}
			if err := variables.addTo(&s.cfg.CommandFlags); err != nil {
				return err
			}
			if s.sources.Plan != "" && s.recordsCommands() {
				if err := rejectModeFlags(cmd); err != nil {
					return err
				}
			}
			input.Refresh = refreshModeFrom(cmd, refresh)
			return s.RunPlugin(cmd.Context(), "plan", func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuiplan.Plugin).Activate(input)
			})
		},
	}
	// StringArrayVar, not StringSliceVar: a slice flag parses each value as a CSV
	// record, which rejects every quoted index key (module.a["x y"]) and leaves an
	// address containing a comma inexpressible. Repeat the flag per address, the
	// way terraform's own -target works.
	c.Flags().StringArrayVar(&input.Targets, "target", nil, "Resource target for plan (repeatable, taken verbatim)")
	c.Flags().StringArrayVar(&input.Replace, "replace", nil, "Plan to replace this resource instance (repeatable, taken verbatim)")
	bindRefreshFlag(c, &refresh)
	bindVariableFlags(c, &variables)
	bindLockFlags(c, &lock, &lockTimeout)
	return c
}

// rejectModeFlags keeps a flag that changes what a plan does out of a run that records
// the commands of a loaded plan: with the flag or without it, they would make another
// plan than the one on the screen, and apply it.
func rejectModeFlags(c *cobra.Command) error {
	for _, name := range []string{"refresh", "replace"} {
		if c.Flags().Changed(name) {
			return fmt.Errorf("cannot record -%s with -plan: tfui cannot tell whether the loaded plan was made with it", name)
		}
	}
	return nil
}

func bindRefreshFlag(c *cobra.Command, refresh *bool) {
	c.Flags().BoolVar(refresh, "refresh", true, "Refresh the state before planning (--refresh=false to skip)")
}

func refreshModeFrom(c *cobra.Command, refresh bool) sdk.RefreshMode {
	switch {
	case !c.Flags().Changed("refresh"):
		return sdk.RefreshDefault
	case refresh:
		return sdk.RefreshEnabled
	default:
		return sdk.RefreshDisabled
	}
}
