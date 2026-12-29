package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func buildForceUnlockCommand(session *Session) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "force-unlock <lock-id>",
		Short: "Remove a terraform state lock",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			lockID := args[0]
			svc, err := imperativeService(session, "forceunlock")
			if err != nil {
				return err
			}

			if force && svc.recorder == nil {
				fmt.Fprintf(os.Stderr, "Removing lock %s...\n", lockID)
			}
			svc.terraformHasTerminal = !force
			if err := svc.run("force-unlock", func(ctx context.Context) error {
				err := svc.ForceUnlock(ctx, lockID, sdk.ForceUnlockOptions{Force: force})
				var exit *exec.ExitError
				if !force && errors.As(err, &exit) {
					return &exitError{exit.ExitCode()}
				}
				return err
			}); err != nil {
				return err
			}
			if !force && svc.recorder == nil {
				return nil // terraform has said so
			}
			return svc.report("Lock %s removed successfully.\n", lockID)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	return cmd
}
