---
layout: default
parent: Features
title: "Terraform Untaint: Cancel Forced Recreation"
id: untaint
key: "—"
category: action
default_enabled: true
seo:
  description: "Remove the taint mark from Terraform resources so the next apply no longer forces their recreation. The Untaint screen mirrors terraform untaint."
description: "Describes how Untaint clears a resource's taint mark."
audience: "Users who tainted a resource and no longer want it replaced"
---

# Untaint

Remove the taint mark so the next apply leaves the resources alone, like `terraform untaint`, one at a time or in a batch.

![Untaint]({{ site.baseurl }}/assets/demo/untaint.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Untaint a resource | From state/plan: `T` → `y` | `tfui untaint <address>` |
| Batch untaint | Pin multiple → `!` → `T` → `y` | `tfui untaint <addr1> <addr2>` |

## In tfui

Untaint has no key on Home. Press `T` in State or Plan to untaint the resource under the cursor, or press `!` → `T` to untaint every pinned resource; a pin without its instance key covers each listed instance.

When it finishes or you cancel, `Esc` returns you to the screen you came from.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm untaint | Confirming |
| `n` / `N` / `Esc` | Cancel | Confirming |
| `p` | Navigate to plan (not offered by standalone `tfui untaint`, which has no Plan) | Done |
| `ctrl+r` | Retry, continuing with the address that failed | Error |
| `Esc` | Back to the screen you came from | Idle, Done, Error |

## How it runs

```
Idle → Confirming → Loading → Done/Error
```

1. tfui asks "Untaint \<address\>?", or "Untaint 30 resources?" for a batch. Standalone `tfui untaint` names every address in full. A batch from State or Plan names every address when the whole question fits the terminal. A larger batch names as many as fit and counts the rest, as in "and 12 more, marked as pinned in the list"; a filter or a collapsed module must not hide those rows, but you may have to scroll to them. Pins that match nothing in the list are named first; when they do not all fit in full, or the terminal is too small for the question, it changes nothing and says so. So does a batch whose question would count or cut a resource in a terminal of fewer than 9 rows, too short to show the list. If you resize the terminal while a batch question is open, the question adapts; when it no longer fits, it closes and changes nothing. A batch question also closes, changes nothing and says so when the pins change, as when a finished plan prunes one; a question about the row under the cursor stays open.
2. On `y`, it runs `terraform untaint` for each address in turn, with the lock settings of [`tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting) or of [the plan session](../reference/cli-reference.md#tfui-plan) it started from, and stops at the first error. If earlier addresses were already changed, the result says how many above the error, as in "1 of 2 untainted", and the plan is marked stale. `ctrl+r` continues with the address that failed, and shows how many were done before while it runs.
3. When it finishes, the plan is marked stale: Plan re-plans the next time you open it. `Esc` returns you to where you started; `p` opens Plan instead.

## On the command line

```bash
tfui untaint <address>           # Untaint single resource
tfui untaint <addr1> <addr2>     # Batch untaint
```

With a terminal attached, tfui asks for confirmation; a [headless run](../reference/cli-io-contract.md#mode-resolution) untaints without asking.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Taint](taint.md) — mark resources for recreation
- [State Browser](state.md) — browse resources and untaint from context
- [Plan](plan.md) — see the effect of untainting
