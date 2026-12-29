package main

import (
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiinit "github.com/lmarqs/terraform-ui/plugins/init"
	"github.com/spf13/cobra"

	tea "github.com/charmbracelet/bubbletea"
)

func buildInitCommand(s *Session) *cobra.Command {
	var input tfuiinit.Input
	var upgrade, reconfigure, backend bool

	c := &cobra.Command{
		Use:   "init",
		Short: "Run terraform init",
		RunE: func(cmd *cobra.Command, _ []string) error {
			input.Upgrade = typedSwitch(cmd, "upgrade", &upgrade)
			input.Reconfigure = typedSwitch(cmd, "reconfigure", &reconfigure)
			input.Backend = typedSwitch(cmd, "backend", &backend)
			// A headless run has no form to submit. A macro run's tape submits it.
			input.Run = s.SilentStderr() && !s.macro.Active()
			return s.RunPlugin(cmd.Context(), "init", func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuiinit.Plugin).Activate(input)
			})
		},
	}
	c.Flags().BoolVar(&upgrade, "upgrade", false, "Upgrade modules and plugins")
	c.Flags().BoolVar(&reconfigure, "reconfigure", false, "Reconfigure backend")
	c.Flags().BoolVar(&backend, "backend", true, "Configure backend (--backend=false to skip)")
	c.Flags().StringArrayVar(&input.BackendConfig, "backend-config", nil, "Backend configuration values")
	return c
}

// typedSwitch returns value when the user typed the flag, and nil when not.
func typedSwitch(cmd *cobra.Command, flag string, value *bool) *bool {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	return value
}
