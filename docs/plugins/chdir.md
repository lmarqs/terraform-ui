---
layout: default
parent: Features
title: "Pick a Directory in a Multi-Module Terraform Project"
id: chdir
key: "—"
category: navigation
default_enabled: true
seo:
  description: "Select the member directory tfui runs terraform in, within a multi-module Terraform project. Opened from the Context screen; Esc returns to where you were."
description: "Describes how the Chdir picker selects which member of a project tfui runs terraform in."
audience: "Users of a project with several members, switching which one tfui runs terraform in"
---

# Project members

Pick the project member, the directory tfui runs terraform in. tfui uses the workspace that terraform has selected there, and you return to [Context](context.md).

![Project members]({{ site.baseurl }}/assets/demo/chdir.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Select member | Context → Chdir → select | `-chdir <member>` flag |

## In tfui

The picker has no key on Home: press `Enter` on the Chdir field of [Context](context.md). With a single member, tfui switches to it without showing the list. tfui does not switch to [a member whose `tfui.hcl` does not load](context.md#when-a-members-tfuihcl-does-not-load).

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `Enter` | Select member | List |
| `Esc` | Cancel and return to Context | Always |

## On the command line

Has no command of its own. Use the `-chdir` flag:

```bash
tfui plan -project ./infra -chdir modules/networking
```

## Related

- [Context](context.md) — opens the picker, and shows how members are declared
- [Configuration](../guides/configuration.md) — declaring members in tfui.hcl
