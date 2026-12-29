package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	"github.com/spf13/cobra"
)

// buildApplyCommand wires `tfui apply`. With a plan file or --auto-approve it activates the
// apply plugin. Without them, the run enters through the plan plugin, which hands the
// saved plan over to apply.
func buildApplyCommand(s *Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "apply [plan file]",
		Short: "Review a plan and apply it, or apply at once a plan file or with -auto-approve",
		Args:  cobra.MaximumNArgs(1),
	}
	typed := bindTerraformFlags(c, "apply")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		s.cfg.CommandFlags = *typed
		approved := turnedOn(*typed, "auto-approve")
		file := strings.Join(args, "")
		if file == "" && approved && !s.recordsCommands() {
			file = s.sources.Plan
		}
		if err := requireApplyConfirmable(s, approved || file != ""); err != nil {
			return err
		}
		if file != "" {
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
func requireApplyConfirmable(s *Session, asksNothing bool) error {
	if asksNothing || s.macro.Active() || !s.SilentStderr() {
		return nil
	}
	return fmt.Errorf("apply not allowed for non-interactive use\n\nThe apply command requires interactive approval of the plan. To run apply in an automated environment, use the -auto-approve flag")
}
