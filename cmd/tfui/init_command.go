package main

import (
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	"github.com/spf13/cobra"

	tea "github.com/charmbracelet/bubbletea"
)

func buildInitCommand(s *Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "init",
		Short: "Run terraform init",
	}
	typed := bindTerraformFlags(c, "init")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		s.cfg.CommandFlags = s.terraformArgs(*typed)
		// A headless run has no form to submit. A macro run's tape submits it.
		run := len(s.cfg.CommandFlags) > 0 || s.SilentStderr() && !s.macro.Active()
		return s.RunPlugin(cmd.Context(), "init", func(p sdk.Plugin) tea.Cmd {
			return p.(*tfuiinit.Plugin).Activate(tfuiinit.Input{Run: run})
		})
	}
	return c
}
