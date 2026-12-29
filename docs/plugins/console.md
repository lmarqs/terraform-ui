---
layout: default
title: "Terraform Console Inside a Terminal UI"
key: "~"
category: operations
default_enabled: true
seo:
  description: "Evaluate Terraform expressions with terraform console inside tfui, against the state of the current directory."
description: "Describes Console, which evaluates terraform expressions inside tfui."
audience: "Users who want to check an expression against their state without leaving tfui"
---

# Console

Press `~` on Home, type a terraform expression and press `Enter`. tfui shows its value, or terraform's error, as
`terraform console` does.

![Console]({{ site.baseurl }}/assets/demo/console.gif)

| Key | What it does |
|-----|--------------|
| `↑` / `↓` | Brings back an earlier expression |
| `PgUp` / `PgDn` | Scrolls the results |
| `Ctrl+u` | Clears the input |
| `Esc` | Goes Home, and stops an evaluation that still runs |

tfui starts terraform for each expression, so every answer takes as long as terraform needs to start. An expression sees
the state of the current workspace, and the var-files and variables of
[`tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting).

Terraform locks the state while it evaluates. If you leave during an evaluation and terraform does not stop within 10
seconds, tfui kills it, and the lock can stay behind. [Force Unlock](forceunlock.md) removes it.

Console has no tfui command. In a script, use `terraform console`.
