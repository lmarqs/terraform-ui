package main

import (
	"context"
	"fmt"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func buildWorkspaceCommand(session *Session) *cobra.Command {
	wsCmd := &cobra.Command{
		Use:   "workspace",
		Short: "Terraform workspace operations",
	}

	showCmd := &cobra.Command{
		Use:   "show",
		Short: "Show current workspace name",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			svc, err := imperativeService(session, "workspace")
			if err != nil {
				return err
			}
			var name string
			if err := svc.run("workspace show", func(ctx context.Context) (err error) {
				name, err = svc.Workspace(ctx)
				return err
			}); err != nil {
				return err
			}
			fmt.Println(name)
			return nil
		},
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List workspaces",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			svc, err := imperativeService(session, "workspace")
			if err != nil {
				return err
			}
			var workspaces []string
			var current string
			if err := svc.run("workspace list", func(ctx context.Context) (err error) {
				if workspaces, err = svc.WorkspaceList(ctx); err != nil {
					return err
				}
				current, err = svc.Workspace(ctx)
				return err
			}); err != nil {
				return err
			}
			for _, ws := range workspaces {
				if ws == current {
					fmt.Printf("* %s\n", ws)
				} else {
					fmt.Printf("  %s\n", ws)
				}
			}
			return nil
		},
	}

	selectCmd := &cobra.Command{
		Use:   "select <name>",
		Short: "Select a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			svc, err := imperativeService(session, "workspace")
			if err != nil {
				return err
			}
			if err := svc.run("workspace select", func(ctx context.Context) error {
				return svc.WorkspaceSelect(ctx, args[0])
			}); err != nil {
				return err
			}
			return svc.report("Switched to workspace %q.\n", args[0])
		},
	}

	var newLock bool
	var newLockTimeout string
	newCmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Create a new workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := config.CommandFlags{Lock: lockModeFrom(cmd, newLock), LockTimeout: sdk.LockTimeout(newLockTimeout)}
			svc, err := configuredService(session, "workspace", flags)
			if err != nil {
				return err
			}
			if err := svc.run("workspace new", func(ctx context.Context) error {
				return svc.WorkspaceNew(ctx, args[0])
			}); err != nil {
				return err
			}
			return svc.report("Created and switched to workspace %q!\n", args[0])
		},
	}
	bindLockFlags(newCmd, &newLock, &newLockTimeout)

	var deleteForce bool
	var deleteLock bool
	var deleteLockTimeout string
	deleteCmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := config.CommandFlags{Lock: lockModeFrom(cmd, deleteLock), LockTimeout: sdk.LockTimeout(deleteLockTimeout)}
			svc, err := configuredService(session, "workspace", flags)
			if err != nil {
				return err
			}
			opts := sdk.WorkspaceDeleteOptions{Force: deleteForce}
			if err := svc.run("workspace delete", func(ctx context.Context) error {
				return svc.WorkspaceDelete(ctx, args[0], opts)
			}); err != nil {
				return err
			}
			return svc.report("Deleted workspace %q!\n", args[0])
		},
	}
	deleteCmd.Flags().BoolVar(&deleteForce, "force", false, "Force deletion of a non-empty workspace")
	bindLockFlags(deleteCmd, &deleteLock, &deleteLockTimeout)

	wsCmd.AddCommand(showCmd, listCmd, selectCmd, newCmd, deleteCmd)
	return wsCmd
}
