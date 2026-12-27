---
layout: default
title: "ADR-0018: Atomic Context replacement on context switch"
grand_parent: Development
parent: Architecture
nav_order: 0018
seo:
  description: Decision to centralize all terraform-affecting state into an atomic Context replaced on context switch
description: "Records why all terraform-affecting state lives in one Context that a switch replaces whole."
audience: "Contributors changing Context or what a context switch resets"
---

# Atomic Context replacement on context switch

All terraform-affecting state (chdir, workspace, pins, var-files, vars, extra args, parallelism, lock, lock-timeout, scoped service) is centralized into a single Context owned by the app. On context switch, and on a pin change, the entire Context is replaced — never patched field-by-field. Plugins read from it but never store local copies.

We chose atomic replacement over field-by-field mutation because the patch approach is structurally unsound: any new field that forgets to clear on context switch silently leaks into the next terraform command. Atomic replacement eliminates the category of bug entirely.

## Consequences

- Plugins read the Context fresh at the top of every terraform-affecting operation and keep no copy of its fields.
- The settings of `tfui.hcl` travel in the scoped service. The Context binds it to them (`Service.WithSettings`), and each command takes the ones it has a flag for, so no caller passes them and none can forget one.
- A field added to the Context is cleared on every switch with no handler code, because the switch builds a new Context.

## Considered Options

### Tactical fix: clear state in individual handlers

Cheaper to implement but leaves the structural defect intact. Every future plugin author must remember to implement cleanup for every context-change event. Rejected — treats symptoms.

### Settings in the options of each call

Each caller copies the settings from the Context into the options of its service call. Plan and apply did. Nine commands of tfui did not: import, console, init, taint, untaint, state rm and state mv had no option for the settings, and workspace new and delete got only the lock flags of their own command line. Terraform ran them without the project's variables and lock settings, and nothing showed it. Rejected — a call that leaves the settings out compiles and runs.
