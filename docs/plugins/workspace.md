---
layout: default
title: "Terraform Workspace Manager in the Terminal"
key: w
seo:
  description: "List, switch, create and delete Terraform workspaces from a terminal UI, with the current workspace marked by an asterisk."
description: "Describes how to switch, create and delete workspaces."
audience: "Users with several terraform workspaces"
category: navigation
default_enabled: true
---

# Workspaces

Press `w` on Home to list the workspaces of the current directory, with a `*` on the one terraform has selected. From the
list you can switch, create and delete.

![Workspaces]({{ site.baseurl }}/assets/demo/workspace.gif)

## In tfui

| Key | What it does |
|-----|--------------|
| `Enter` | Switches to the selected workspace and closes the list |
| `s` | Switches to the selected workspace and stays in the list |
| `n` | Asks for a name, creates that workspace and switches to it. Terraform decides which names it allows; an empty answer cancels |
| `d` | Deletes the selected workspace, after a question. It must be neither `default` nor the current one |
| `Ctrl+r` | Loads the list again |

The [keys that work in every view](../reference/keys.md) move through the list. After a switch, tfui uses the
[settings that `tfui.hcl` has for that workspace](../guides/configuration.md#workspace-matching).

## On the command line

```bash
tfui workspace show
tfui workspace list
tfui workspace select staging
tfui workspace new staging       # also switches to it
tfui workspace delete staging
```

The [CLI reference](../reference/cli-reference.md#tfui-workspace) has the flags.
