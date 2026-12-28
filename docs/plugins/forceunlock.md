---
layout: default
parent: Features
title: "Terraform Force Unlock for Stale State Locks"
id: forceunlock
key: "—"
category: utility
default_enabled: true
seo:
  description: "Remove a stale Terraform state lock from tfui. Press u on any screen showing a lock error and the lock ID is already filled in, no manual entry needed."
description: "Describes how Force Unlock removes a stale state lock."
audience: "Users whose state is stuck behind a lock"
---

# Force Unlock

Remove a stale state lock. After a lock error tfui already has the lock ID, so `u` opens this screen with it filled in.

**Check first that nobody else is running terraform on this state.** The lock keeps two runs from writing the state at the same time. Remove it only when the run that took it has ended.

![Force Unlock]({{ site.baseurl }}/assets/demo/forceunlock.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Remove stale lock | `u` from lock error | `tfui force-unlock <lock-id>` |
| Skip confirmation | N/A (TUI always confirms) | `tfui force-unlock -force <lock-id>` |

## In tfui

Press `u` on a lock error in State or Plan, or type `:forceunlock` in command mode.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm unlock | Confirming |
| `n` / `N` / `Esc` | Cancel | Confirming |
| `Ctrl+r` | Retry | Error |
| `Esc` | Back to the previous screen; does nothing [while the unlock runs](../reference/keys.md#leave-a-view-while-it-works) | No question open |
| `q` | Back to Home, where a running unlock goes on | No question open |

## How it runs

```
Idle → Confirming → Loading → Done/Error
```

1. If tfui knows the lock from an earlier lock error, it asks to confirm unlocking that lock ID
2. Otherwise it asks whether to enter a lock ID by hand, then asks for it
3. A question that [does not fit the terminal](../reference/keys.md#a-terminal-too-small-for-the-question) closes and changes nothing
4. On confirmation, executes `terraform force-unlock`
5. On success the lock badge clears and the plan is marked stale
6. When it has ended, `Esc` returns you to the previous screen, and `q` goes Home

## On the command line

```bash
tfui force-unlock <lock-id>          # Asks y/n on the terminal
tfui force-unlock -force <lock-id>   # Skip confirmation (CI)
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [State Browser](state.md) — press `u` from lock error to reach this screen
- [Plan](plan.md) — press `u` from lock error during planning
