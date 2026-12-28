---
layout: default
parent: Features
title: "Terraform Taint: Force Resource Recreation"
id: taint
key: "—"
category: action
default_enabled: true
seo:
  description: "Mark Terraform resources for recreation on the next apply from tfui. The Taint screen mirrors terraform taint and returns to where you started when done."
description: "Describes how Taint marks resources for recreation on the next apply."
audience: "Users who need a resource replaced on the next apply"
---

# Taint

Mark resources so the next apply recreates them, like `terraform taint`, one at a time or in a batch.

![Taint]({{ site.baseurl }}/assets/demo/taint.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Taint a resource | From state/plan: `t` → `y` | `tfui taint <address>` |
| Batch taint | Pin multiple → `!` → `t` → `y` | `tfui taint <addr1> <addr2>` |

## In tfui

Taint has no key on Home. Press `t` in State or Plan to taint the resource under the cursor, or press `!` → `t` to taint every pinned resource; a pin without its instance key covers each listed instance.

When it finishes or you cancel, `Esc` returns you to the screen you came from.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm taint | Confirming |
| `n` / `N` / `Esc` | Cancel | Confirming |
| [Movement keys](../reference/tui-ux.md#movement-keys) | Scroll the addresses of a batch | Confirming |
| `p` | Navigate to plan (not offered by standalone `tfui taint`, which has no Plan) | Done |
| `ctrl+r` | Retry, continuing with the address that failed | Error |
| `Esc` | Back to the screen you came from | Idle, Done, Error |

## How it runs

```
Idle → Confirming → Loading → Done/Error
```

1. tfui asks "Taint \<address\>? (will recreate on next apply)", or "Taint 30 resources? (will recreate on next apply)" for a batch. A batch lists every address whole in place of the view, in the order terraform gets them. A question that [does not fit the terminal](../reference/tui-ux.md#rules) closes and changes nothing. That includes one address too long for the terminal. A batch question from State or Plan closes, changes nothing and says so when the pins change, as when a finished plan prunes one; a question about the row under the cursor stays open.
2. On `y`, it runs `terraform taint` for each address in turn, with the lock settings of [`tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting) or of [the plan session](../reference/cli-reference.md#tfui-plan) it started from, and stops at the first error. If earlier addresses were already changed, the result says how many above the error, as in "1 of 2 tainted", and the plan is marked stale. `ctrl+r` continues with the address that failed, and shows how many were done before while it runs.
3. When it finishes, the plan is marked stale: Plan re-plans the next time you open it. `Esc` returns you to where you started; `p` opens Plan instead.

## On the command line

```bash
tfui taint <address>           # Taint single resource
tfui taint <addr1> <addr2>     # Batch taint
```

With a terminal attached, tfui asks for confirmation; a [headless run](../reference/cli-io-contract.md#mode-resolution) taints without asking.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Untaint](untaint.md) — reverse a taint operation
- [State Browser](state.md) — browse resources and taint from context
- [Plan](plan.md) — see the effect of tainting (forced replacement)
