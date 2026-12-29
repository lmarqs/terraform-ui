package main

import (
	"context"
	"fmt"
	"os"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func buildForceUnlockCommand(session *Session) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "force-unlock <lock-id>",
		Short: "Remove a terraform state lock",
		Args:  cobra.ExactArgs(1),
	}
	typed := bindTerraformFlags(cmd, "force-unlock")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		lockID, force := args[0], turnedOn(*typed, "force")
		svc, err := imperativeService(session, "forceunlock", "force-unlock", *typed)
		if err != nil {
			return err
		}

		if force && svc.recorder == nil {
			fmt.Fprintf(os.Stderr, "Removing lock %s...\n", lockID)
		}
		svc.terraformHasTerminal = !force
		return svc.run(func(ctx context.Context) error {
			return svc.ForceUnlock(ctx, lockID, sdk.ForceUnlockOptions{Force: force})
		}, func() error {
			if !force && svc.recorder == nil {
				return nil // terraform has said so
			}
			return svc.report("Lock %s removed successfully.\n", lockID)
		})
	}
	return cmd
}
