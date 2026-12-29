package main

import (
	"context"
	"fmt"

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
			if len(session.cfg.ExtraArgs) > 0 {
				return printAnswer(session, "workspace", "workspace show", nil)
			}
			svc, err := imperativeService(session, "workspace", "workspace show", nil)
			if err != nil {
				return err
			}
			var name string
			return svc.run(func(ctx context.Context) (err error) {
				name, err = svc.Workspace(ctx)
				return err
			}, func() error {
				fmt.Println(name)
				return nil
			})
		},
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List workspaces",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if len(session.cfg.ExtraArgs) > 0 {
				return printAnswer(session, "workspace", "workspace list", nil)
			}
			svc, err := imperativeService(session, "workspace", "workspace list", nil)
			if err != nil {
				return err
			}
			var workspaces []string
			var current string
			return svc.run(func(ctx context.Context) (err error) {
				if workspaces, err = svc.WorkspaceList(ctx); err != nil {
					return err
				}
				current, err = svc.Workspace(ctx)
				return err
			}, func() error {
				for _, ws := range workspaces {
					if ws == current {
						fmt.Printf("* %s\n", ws)
					} else {
						fmt.Printf("  %s\n", ws)
					}
				}
				return nil
			})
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
