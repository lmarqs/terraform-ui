---
layout: default
parent: Plugin Catalog — All Terraform UI Features
title: "Terraform Apply with Context and Pinned Resources"
id: apply
key: a
seo:
  description: "Apply Terraform changes from a terminal UI: review the plan, confirm, apply only pinned resources, and track elapsed time."
description: "Describes how the Apply plugin applies changes: confirmation, pins and its settings."
audience: "Users applying changes after reviewing a plan, and contributors changing apply"
category: operations
default_enabled: true
---

# Apply

## Overview

Apply runs `terraform apply` after you review the plan and confirm with `y`. It applies only your pinned resources when you have pins, and tracks elapsed time.

Terraform's `apply` prompt says "Do you want to perform these actions?" with no context — the same prompt whether you're creating 1 resource or deleting 50. You type "yes" based on faith, not understanding. The Apply screen adds:

- **Confirmation after review** — `tfui apply` and the Plan screen show the plan before Apply asks to confirm, with its counts, its risk and what it destroys or replaces
- **Elapsed time tracking** — long applies (10+ minutes) need progress feedback
- **Pin-scoped execution** — apply only pinned resources without typing `-target` addresses
- **Error recovery** — retry a failed one-shot apply from the same session; after a failed plan-file apply, `Esc` shows the plan as stale, and `a` or `A` there makes a fresh plan to review

## Screenshot

![Apply]({{ site.baseurl }}/assets/demo/apply.gif)

## Targeting

**CLI:** Pass `-target` to `tfui apply`. `tfui apply -target=X` opens the plan view with those targets, so the saved plan holds only the targeted changes and `a` applies that plan. Without `-target`, that plan takes the `targets` set in `plugin "plan"`. `tfui apply -auto-approve -target=X` has no saved plan: terraform plans and applies in one shot, with the targets on that command, or plan's `targets` when the command has none. Apply never reads a plan an earlier `tfui plan` saved, so a `-target` given only to `tfui plan` does not reach the apply: `tfui plan -target X && tfui apply` plans every pending change.

**TUI:** Pin resources with `Space` in the Plan view. When you press `a`, Plan re-plans with only the pinned resources as targets and shows that plan; nothing is applied yet. Press `a` again there to confirm and apply it, or `A` to apply it without a confirmation.

## Interactive (TUI)

Press `a` in Plan after reviewing changes; if you pinned resources since that plan, the first `a` shows a plan of only those and the second asks to apply it. Pressing `a` on Home opens Apply with no reviewed plan, so it stays idle until Plan hands it one.

### Confirmation

Before `y` starts it, Apply shows what the reviewed plan will change:

```
Are you sure you want to apply these changes?
Plan: 1 to change, 1 to destroy [targeted]
Overall risk: CRITICAL
Destroys or replaces:
  aws_db_instance.main

[y]es / [n]o
```

- The counts, the `[targeted]` mark and the risk are those of the Plan view. The counts include forgets, moves, imports and output changes, as in `Plan: 1 to forget, 1 output to change`; Plan's list names them. When you ask to apply before the risk assessment ends, the line says `Risk not assessed yet` and stays so.
- `Destroys or replaces:` lists at most 10 addresses, then `… and N more`. A deposed object shows its key after the address, as in `aws_instance.web (deposed abcd1234)`: the live object at that address stays.
- On a short terminal the blank row goes first, then the heading shares a row with the first address or goes, and the addresses that do not fit are counted. An address too long for the space left is passed over for a later one that fits. The counts row, which Plan showed, goes before the risk and the last address; its `[targeted]` mark goes with it. The question, the risk and `[y]es / [n]o` stay. When not even one whole address fits, the line says how many there are, if there is room for it, as in `Destroys or replaces: 2`; make the terminal taller, or press `n`, to see them.
- Leaving the confirmation, with `n`, `Esc`, `q` or by opening another view, ends the request. Press `a` in Plan to ask again.

While another operation runs, such as a replan, Apply does not open and the status bar says which one.

### Keybindings

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm and execute | Confirming |
| `n` / `N` / `Esc` | Cancel and return to Plan | Confirming |
| `l` | Show the terraform log | Done, Error |
| `j` / `k` / `↑` / `↓` | Move by one | Log |
| `PgUp` / `PgDn` | Move by a page | Log |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | Log |
| `ctrl+r` | Retry | Error, after `tfui apply -auto-approve` |
| `Esc` | Back to Plan; quits a standalone `tfui apply` | Done, Error |
| `q` | Back to home | Always |

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

### Flow

```
Plan ──a──→ Apply (confirming)
Plan ──a or A, plan stale──→ Plan (new plan, nothing applied) ──a──→ Apply (confirming)
Plan ──A──→ Apply (auto-approve: skip confirmation)
               │
               ├── y → Apply (running) → Apply (success)
               │                       → Apply (error) ──Esc──→ Plan (same plan, stale)
               └── n/Esc → return to plan
```

## Command Line (CLI)

```bash
# Default: review the plan, then confirm the apply
tfui apply -project ./infra

# Auto-approve: skip review and confirmation (required for non-interactive apply)
tfui apply -project ./infra -auto-approve

# Headless: no animation. Mirrors terraform — non-interactive apply without a
# plan file requires -auto-approve, else "apply not allowed for non-interactive
# use" (exit 1), exactly as `terraform apply` behaves with no TTY.
tfui apply -project ./infra -ci -auto-approve

# Targeted: apply only specific resources
tfui apply -project ./infra -target aws_instance.web

# With chdir
tfui apply -project ./infra -chdir modules/networking
```

Without `-auto-approve`, `tfui apply` opens Plan first with any `-target` you passed; press `a` there to hand the reviewed plan to Apply.

### Output Examples

Apply writes nothing to stdout. The outcome line goes to stderr, and the exit code is the signal.

**Headless:**
```
Apply complete. Resources: 1 added, 0 changed, 0 destroyed.
```

The counts are terraform's own tally, so an apply can be reconciled against the
plan that was approved. A run that fails partway prints no tally — terraform
does not emit one — so the outcome reports what did finish instead:

```
Error: creating local_file: ...
Applied before the failure: 1 added, 0 changed, 0 destroyed.
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Equivalence

| Goal | CLI | TUI |
|------|-----|-----|
| Apply all changes | `tfui apply` | `p` → `a` → `y` |
| Apply specific resources | `tfui apply -target X` | `p` → pin X → `a` → review → `a` → `y` |
| Check apply result | Exit code + stderr outcome line | Success/error screen |

## Configuration

Apply has no options. Its default scope is the `targets` list of
[`plugin "plan"`](plan.md#configuration), so a reviewed apply and a one-shot
`-auto-approve` apply cover the same resources. A disabled Plan's `targets` are
not used. To turn the plugin off, see
[Enabling/Disabling Plugins](index.md#enablingdisabling-plugins).

## Related

- [Plan](plan.md) -- review changes before applying
- [Risk Analysis](risk.md) -- assess risk before applying
