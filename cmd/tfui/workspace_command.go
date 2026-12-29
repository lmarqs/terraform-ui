package main

import (
	"context"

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
			return printAnswer(session, "workspace", "workspace show", nil)
		},
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List workspaces",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return printAnswer(session, "workspace", "workspace list", nil)
		},
	}

	var selectFlags *sdk.TypedFlags
	selectCmd := &cobra.Command{
		Use:   "select <name>",
		Short: "Select a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			svc, err := imperativeService(session, "workspace", "workspace select", *selectFlags)
			if err != nil {
				return err
			}
			return svc.run(func(ctx context.Context) error {
				return svc.WorkspaceSelect(ctx, args[0])
			}, func() error {
				return svc.report("Switched to workspace %q.\n", args[0])
			})
		},
	}
	selectFlags = bindTerraformFlags(selectCmd, "workspace select")

	var newFlags *sdk.TypedFlags
	newCmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Create a new workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			svc, err := imperativeService(session, "workspace", "workspace new", *newFlags)
			if err != nil {
				return err
			}
			return svc.run(func(ctx context.Context) error {
				return svc.WorkspaceNew(ctx, args[0])
			}, func() error {
				return svc.report("Created and switched to workspace %q!\n", args[0])
			})
		},
	}
	newFlags = bindTerraformFlags(newCmd, "workspace new")

	var deleteFlags *sdk.TypedFlags
	deleteCmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			svc, err := imperativeService(session, "workspace", "workspace delete", *deleteFlags)
			if err != nil {
				return err
			}
			return svc.run(func(ctx context.Context) error {
				return svc.WorkspaceDelete(ctx, args[0])
			}, func() error {
				return svc.report("Deleted workspace %q!\n", args[0])
			})
		},
	}
	deleteFlags = bindTerraformFlags(deleteCmd, "workspace delete")

	wsCmd.AddCommand(showCmd, listCmd, selectCmd, newCmd, deleteCmd)
	return wsCmd
}
