---
layout: default
title: The Context is replaced whole, never changed in place
seo:
  description: Why tfui keeps the values that terraform commands share in one place, and builds it anew on every switch
description: "Records why one Context holds the values that terraform commands share, and why a switch replaces it whole."
audience: "Contributors, people or agents, adding a setting or a feature that runs terraform. Know terraform; need no knowledge of the code"
---

# The Context is replaced whole, never changed in place

The Context is what tfui knows about where and how to run terraform: the directory, the workspace, the variables, the lock
settings, and the resources the user marked in Plan (pins).

## What we decided

1. **One place.** A value that more than one terraform command uses is in the Context. A feature of tfui, such as Plan or
   State, reads the Context whenever it starts terraform, and keeps no copy.
2. **A switch builds a new Context.** When the user picks another directory or workspace, tfui reads its settings from
   `tfui.hcl`, the configuration file. The old pins end, and so do flags typed to start tfui, such as `-var-file`.
3. **A changed pin in Plan builds a new Context too.** Everything else stays, typed flags included.

## Why

- **Nothing leaks into the next directory** (rules 1 and 2). If Apply kept its own list of targets, the list would
  outlive a switch, and terraform would change resources in the wrong module.
- **No command misses a setting** (rule 1). If each command were given the settings separately, one could run
  without the project's variables, and nobody would notice.

## What it costs

- A user who comes back to a directory has to pin again.

## What we rejected

- **Clearing each value on a switch.** A new value that nobody remembers to clear leaks.
