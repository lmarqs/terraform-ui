---
layout: default
parent: Features
title: "Terraform Workspace Manager in the Terminal"
id: workspace
key: w
seo:
  description: "List, switch, create and delete Terraform workspaces from a terminal UI, with the current workspace marked by an asterisk."
description: "Describes how Workspace lists, switches, creates and deletes workspaces."
audience: "Users switching, creating or deleting terraform workspaces"
category: navigation
default_enabled: true
---

# Workspaces

See every terraform workspace with the current one marked, and switch, create or delete them in place.

![Workspaces]({{ site.baseurl }}/assets/demo/workspace.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| List workspaces | Press `w` | `tfui workspace list` |
| Switch workspace | `w` → navigate → `Enter` | `tfui workspace select <name>` |
| Create workspace | `w` → `n` → type name → `Enter` | `tfui workspace new <name>` |
| Delete workspace | `w` → navigate → `d` → confirm | `tfui workspace delete <name>` |

## In tfui

Press `w`, or pick Workspace in [Context](context.md), to open the Workspace view. It loads the workspace list from the current terraform configuration.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `Enter` | Switch to selected workspace and go back | List |
| `s` | Switch to selected workspace and stay in the list; nothing on the current workspace | List |
| `n` | Create a new workspace | List |
| `d` | Delete selected workspace (not the current or `default` workspace) | List |
| `Ctrl+r` | Refresh workspace list | List |
| `y` / `n` | Delete the workspace that the question names / keep it | Delete question |
| `Esc` | Go back, or close the prompt or question of a create or delete; does nothing [while a change runs](../reference/keys.md#leave-a-view-while-it-works) | Always |

## On the command line

```bash
tfui workspace show                    # Print current workspace name
tfui workspace list                    # List all workspaces (current marked with *)
tfui workspace select <name>           # Switch to workspace
tfui workspace new <name>              # Create and switch to workspace
tfui workspace delete <name>           # Delete workspace
```

Flags (`-lock`, `-lock-timeout`, `-force`): see [`tfui workspace`](../reference/cli-reference.md#tfui-workspace).
Here and in tfui, creating and deleting a workspace use the [lock settings of `tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting).
Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [State Browser](state.md) — browse state for the selected workspace
- [Context](context.md) — manage project/chdir/workspace selection
