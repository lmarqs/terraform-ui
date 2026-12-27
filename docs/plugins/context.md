---
layout: default
parent: Features
title: "Switch Terraform Project, Directory and Workspace"
id: context
key: C
seo:
  description: "See and change the working context in tfui: the Terraform project directory, the member directory and the workspace. Every screen reloads with fresh data."
description: "Describes how Context shows and switches project, chdir and workspace."
audience: "Users who want to see or switch the project member and workspace tfui runs against"
category: navigation
default_enabled: true
---

# Context

See where tfui is working, the project, directory and workspace, and change it from one screen.

![Context]({{ site.baseurl }}/assets/demo/context.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Select chdir | `C` → Chdir → select | `-chdir <member>` flag |
| Set workspace | `C` → Workspace → select | `tfui workspace select <name>` |
| View current context | `C` (dashboard) | Implicit from flags |

## In tfui

Press `C` from any screen or type `:context` to open the Context dashboard.

Changing the context invalidates what every screen holds: each reloads for the new one.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Navigate between fields | Dashboard |
| `Enter` | Open picker for selected field | Dashboard |
| `Esc` | Go back | Always |
| `q` | Go home | Always |

### Fields

| Field | Selectable | Action |
|-------|-----------|--------|
| Project | No | Displays the project root directory (read-only) |
| Chdir | Only when the project has a `tfui.hcl` | Opens the chdir picker |
| Workspace | Yes | Opens the workspace picker |

## Members

Members are declared as top-level `member "path" {}` blocks in the project's root `tfui.hcl`, one block per path; each label is used as written. A `tfui.hcl` without `member` blocks has one member, the project root (`.`), and selecting Chdir switches to it without showing a list. Without a `tfui.hcl`, the Chdir field is not selectable.

```hcl
# tfui.hcl
member "modules/vpc" {}
member "envs/prod" {}
member "stacks/networking" {}
```

The [configuration guide](../guides/configuration.md) covers the rest of `tfui.hcl`.

### When a member's tfui.hcl does not load

tfui does not switch to a member when its `tfui.hcl` or the root one has
[an error](../guides/configuration.md#what-stops-tfui), and runs nothing there. The bottom bar shows the error, and the directory, workspace, settings and pins stay as they were. The
picker stays open so that you can pick another member; with a single member there is no list, so you return to the
screen you came from. If that screen was still loading, you land on Home instead, which clears the pins.

The same holds for the member you are in: tfui reads both files again before it switches to or creates a workspace. If one
has an error, terraform does not run and you stay on the workspace you were on, with the settings already loaded.

### Which workspace a member opens on

tfui asks terraform which workspace is selected in the member's directory, at startup and after each pick, and applies
the [settings of that workspace](../guides/configuration.md#workspace-matching). Until terraform answers, the bottom bar
shows "Reading the selected workspace…", no other terraform command starts, and no key does anything except `Ctrl+C`,
which quits. When terraform cannot name the workspace after a pick, tfui shows the error and stays where it was. A
later pick takes the place of one that still waits, even when tfui refuses the later one.

## Moving between screens

```
C (from any screen) → Context
  ├── Enter on Chdir → Chdir picker → select → chdir and workspace switch → back here
  ├── Enter on Workspace → Workspace picker
  │     ├── Enter → workspace switches → back here
  │     └── s → workspace switches → stays in the picker
  └── Esc / q → Home
```

## On the command line

Has no command of its own. Context is set via flags:

```bash
tfui plan -project ./infra -chdir modules/networking
```

## Related

- [Workspaces](workspace.md) — manage workspace within the active chdir
- [Project members](chdir.md) — internal picker for member selection
- [State Browser](state.md) — browse state for the active chdir
- [Plan](plan.md) — plan runs against the active chdir directory
