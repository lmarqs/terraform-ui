package main

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/plugins/output"
	"github.com/spf13/cobra"
)

// buildOutputCommand wires `tfui output` to the output plugin's typed Input, and
// `tfui output NAME` to terraform's own answer.
// The root-persistent --json value flows through Session.JSONStdout into
// Input.JSON at RunE time.
func buildOutputCommand(s *Session) *cobra.Command {
	var input output.Input
	c := &cobra.Command{
		Use:   "output [name]",
		Short: "Show terraform outputs, or print the value of one",
	}
	typed := bindTerraformFlags(c, "output")
	c.RunE = func(cmd *cobra.Command, names []string) error {
		if args := slices.Concat(*typed, names); len(args)+len(s.cfg.ExtraArgs) > 0 {
			if s.JSONStdout() {
				args = append([]string{"-json"}, args...)
			}
			return printAnswer(s, "output", "output", args)
		}
		input.JSON = s.JSONStdout()
		return s.RunPlugin(cmd.Context(), "output", func(p sdk.Plugin) tea.Cmd {
			return p.(*output.Plugin).Activate(input)
		})
	}
	return c
}
