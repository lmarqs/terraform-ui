package main

import (
	"errors"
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
	var refresh, refreshOnly bool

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
			mode, err := refreshModeFrom(cmd, refresh, refreshOnly)
			if err != nil && s.sources.Plan == "" { // a loaded plan ignores both flags
				return err
			}
			input.Mode.Refresh = mode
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
	c.Flags().BoolVar(&input.Mode.Destroy, "destroy", false, "Plan to destroy every resource, or the targets and what depends on them")
	bindRefreshFlags(c, &refresh, &refreshOnly)
	bindVariableFlags(c, &variables)
	bindLockFlags(c, &lock, &lockTimeout)
	return c
}

// rejectModeFlags keeps a flag that changes what a plan does out of a run that records
// the commands of a loaded plan: with the flag or without it, they would make another
// plan than the one on the screen, and apply it.
func rejectModeFlags(c *cobra.Command) error {
	for _, name := range []string{"destroy", "refresh-only", "refresh", "replace"} {
		flag := c.Flags().Lookup(name)
		off := name != "refresh" && flag.Value.String() == "false"
		if flag.Changed && !off {
			return fmt.Errorf("cannot record -%s with -plan: tfui cannot tell whether the loaded plan was made with it", name)
		}
	}
	return nil
}

func bindRefreshFlags(c *cobra.Command, refresh, refreshOnly *bool) {
	c.Flags().BoolVar(refresh, "refresh", true, "Refresh the state before planning (--refresh=false to skip)")
	c.Flags().BoolVar(refreshOnly, "refresh-only", false, "Plan only to update the state to match the real objects")
}

// refreshModeFrom maps the two parsed refresh flags onto sdk.RefreshMode, which holds
// one of them. The pair it cannot hold is refused here, worded after
// terraform's own error.
func refreshModeFrom(c *cobra.Command, refresh, refreshOnly bool) (sdk.RefreshMode, error) {
	given := c.Flags().Changed("refresh")
	switch {
	case refreshOnly && given && !refresh:
		return sdk.RefreshDefault, errors.New("incompatible refresh options\n\nIt doesn't make sense to use -refresh-only at the same time as -refresh=false, because Terraform would have nothing to do")
	case refreshOnly:
		return sdk.RefreshOnly, nil
	case !given:
		return sdk.RefreshDefault, nil
	case refresh:
		return sdk.RefreshEnabled, nil
	default:
		return sdk.RefreshDisabled, nil
	}
}
