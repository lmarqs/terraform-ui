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
			err = svc.ForceUnlock(context.Background(), lockID, sdk.ForceUnlockOptions{Force: force})
			var exit *exec.ExitError
			if !force && errors.As(err, &exit) {
				return &exitError{exit.ExitCode()}
			}
			if err != nil {
				return fmt.Errorf("force-unlock failed: %w", err)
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
