package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	"github.com/spf13/cobra"
)

// buildApplyCommand wires `tfui apply`. With --auto-approve it activates the
// apply plugin. Without it, the run enters through the plan plugin, which hands the
// saved plan over to apply.
func buildApplyCommand(s *Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "apply",
		Short: "Review a plan and apply it, or plan and apply at once with -auto-approve",
		Args:  cobra.NoArgs,
	}
	typed := bindTerraformFlags(c, "apply")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		s.cfg.CommandFlags = *typed
		approved := turnedOn(*typed, "auto-approve")
		if err := requireApplyConfirmable(s, approved); err != nil {
			return err
		}
		if file := s.sources.Plan; approved && file != "" && !s.recordsCommands() {
			s.cfg.CommandFlags, s.cfg.ExtraArgs = nil, append(*typed, s.cfg.ExtraArgs...)
			return s.RunPlugin(cmd.Context(), "apply", func(p sdk.Plugin) tea.Cmd {
				a := p.(*apply.Plugin)
				a.ApplyPlan(file, apply.Input{})
				return a.Confirm()
			})
		}
		if approved {
			return s.RunPlugin(cmd.Context(), "apply", func(p sdk.Plugin) tea.Cmd {
				return p.(*apply.Plugin).Activate(apply.Input{AutoApprove: true})
			})
		}
		return s.RunPluginFrom(cmd.Context(), "apply", "plan", func(p sdk.Plugin) tea.Cmd {
			return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{})
		})
	}
	return c
}

// requireApplyConfirmable mirrors terraform's own behavior: `terraform apply`
// with no plan file and no -auto-approve requires interactive approval, and
// errors out ("Apply not allowed for non-interactive use") when there is no
// terminal to approve from. Here the plan comes first, and nobody could answer the
// question after it.
func requireApplyConfirmable(s *Session, autoApprove bool) error {
	if autoApprove || s.macro.Active() || !s.SilentStderr() {
		return nil
	}
	return fmt.Errorf("apply not allowed for non-interactive use\n\nThe apply command requires interactive approval of the plan. To run apply in an automated environment, use the -auto-approve flag")
}
