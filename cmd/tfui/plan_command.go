package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	"github.com/spf13/cobra"
)

func buildPlanCommand(s *Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "plan",
		Short: "Run terraform plan",
		Args:  cobra.NoArgs,
	}
	typed := bindTerraformFlags(c, "plan")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		s.cfg.CommandFlags = *typed
		return s.RunPlugin(cmd.Context(), "plan", func(p sdk.Plugin) tea.Cmd {
			return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{JSON: s.JSONStdout()})
		})
	}
	return c
}
