---
layout: default
title: "Switch Terraform Project, Directory and Workspace"
key: C
seo:
  description: "See which directory and workspace terraform runs in, and switch either of them, in a Terraform project with several root modules."
description: "Describes how Context shows where terraform runs, and how to switch directory or workspace."
audience: "Users of a project with several root modules or workspaces who want terraform to run in another one"
category: navigation
default_enabled: true
---

# Context

Press `C` to see which directory and workspace terraform runs in, and to switch either of them.

![Context]({{ site.baseurl }}/assets/demo/context.gif)

| Field | What it shows | What `Enter` does |
|-------|---------------|-------------------|
| Project | The project root, where `tfui.hcl` is | Nothing; choose the project with `-project` when you start tfui |
| Chdir | The directory terraform runs in | Lets you [pick another one](#switch-directory) |
| Workspace | The workspace terraform has selected in that directory | Opens [Workspaces](workspace.md) |

The [keys that work in every view](../reference/keys.md) move through the fields and lists.

## Switch directory

In a project with several members, tfui asks for one when it starts. To switch later:

1. Press `C`, move to Chdir and press `Enter`. tfui lists the members, each with its
   whole path.
2. Move to a member and press `Enter`, or press `Esc` to stay where you are.

tfui returns to Context and uses the workspace that terraform has selected in the new directory. Each view loads again
for that directory when you open it.

The members are the `member` blocks of the [project's `tfui.hcl`](../guides/configuration.md#the-root-file). With a
single member there is nothing to pick, and without a `tfui.hcl` you cannot select Chdir.

## On the command line

Name the directory with [`-chdir`](../guides/configuration.md#name-the-directory), and switch the workspace with
[`tfui workspace select`](../reference/cli-reference.md#tfui-workspace):

```bash
tfui -chdir envs/prod
tfui plan -project ./infra -chdir envs/prod
tfui workspace select staging -chdir envs/prod
```
