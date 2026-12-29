package main

import (
	"context"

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
	var raw bool
	c := &cobra.Command{
		Use:   "output [name]",
		Short: "Show terraform outputs, or print the value of one",
		RunE: func(cmd *cobra.Command, names []string) error {
			if raw || len(names) > 0 {
				return printOutput(s, names, raw)
			}
			input.JSON = s.JSONStdout()
			return s.RunPlugin(cmd.Context(), "output", func(p sdk.Plugin) tea.Cmd {
				return p.(*output.Plugin).Activate(input)
			})
		},
	}
	c.Flags().BoolVar(&raw, "raw", false, "Print the value of one output without quotes or a newline at its end")
	return c
}

func printOutput(s *Session, names []string, raw bool) error {
	var args []string
	if s.JSONStdout() {
		args = append(args, "-json")
	}
	if raw {
		args = append(args, "-raw")
	}
	args = append(args, names...)
	svc, err := imperativeService(s, "output")
	if err != nil {
		return err
	}
	var printed []byte
	return svc.run("output", func(ctx context.Context) (err error) {
		printed, err = svc.Passthrough(ctx, []string{"output"}, args, false)
		return err
	}, func() error {
		s.effects.WriteStdout(printed)
		return s.emitRecorded(svc.recorder)
	})
}
