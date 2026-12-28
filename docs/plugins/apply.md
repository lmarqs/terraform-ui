---
layout: default
parent: Features
title: "Terraform Apply with Context and Pinned Resources"
id: apply
key: a
seo:
  description: "Apply Terraform changes from a terminal UI: review the plan, confirm, target pinned resources, and track elapsed time."
description: "Describes how Apply applies changes: confirmation, pins and its settings."
audience: "Users applying changes after reviewing a plan, and contributors changing apply"
category: operations
default_enabled: true
---

# Apply

Apply the plan you reviewed, after a confirmation that says what changes, how risky it is and what it destroys.

![Apply]({{ site.baseurl }}/assets/demo/apply.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Apply all changes | `p` → `a` → `y` | `tfui apply` |
| Apply specific resources | `p` → pin X → `a` → review → `a` → `y` | `tfui apply -target X` |
| Check apply result | Success/error screen | Exit code + stderr outcome |

## In tfui

Press `a` in Plan after reviewing the changes. Opened from Home, Apply has no reviewed plan and stays idle until Plan hands it one. Plan hands it none for [a plan loaded with `-plan`](plan.md#a-plan-loaded-with--plan).

Apply runs every change in the plan and shows the elapsed time. Pins become terraform targets of the plan, which also covers what they depend on.

### Confirmation

```
Are you sure you want to apply these changes?
Plan: 1 to change, 1 to destroy [targeted]
Overall risk: CRITICAL
Destroys or replaces:
  aws_db_instance.main

[y]es / [n]o
```

- The counts, the `[targeted]` mark and the risk are those of the Plan view. The counts include forgets, moves, imports, output changes and action invocations, as in `Plan: 1 to forget, 1 output to change`; Plan's list names them. The line reads `Risk not assessed yet`, and stays so, when you ask to apply before the assessment ends.
- `Destroys or replaces:` lists at most 10 addresses, then `… and N more`. A deposed object shows its key, as in `aws_instance.web (deposed abcd1234)`: the live object at that address stays. An address longer than a row continues on the next one, and the row before ends in `↵`.
- On a short terminal the blank row goes first, then a list that does not fit whole becomes its number, as in `Destroys or replaces: 2`, and then the counts row goes, with its `[targeted]` mark; make the terminal taller to see the list. The number also replaces the list when an address has a single character wider than a row. The smallest terminals show only the question, the risk and `[y]es / [n]o`, without the header, the frame and the hints. Where even those do not fit, Apply [asks for a larger terminal](../reference/tui-ux.md#rules) and ignores `y`.
- Leaving the confirmation, with `n`, `Esc`, `q` or by opening another view, ends the request. Press `a` in Plan to ask again.

While another operation runs, such as a replan, Apply does not open and the status bar says which one.

### Result

A successful apply shows `Apply complete. Resources: …` with terraform's counts, or only `Apply complete.` when terraform printed none, and the duration.

After a failed or cancelled apply of a reviewed plan, `Esc` shows that plan marked stale without running terraform, and `a` or `A` there makes a new plan to review; a standalone `tfui apply` quits on `Esc`. A failed `tfui apply -auto-approve` can be retried with `ctrl+r`.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm and apply | Confirming |
| `n` / `N` / `Esc` | Cancel and return to Plan | Confirming |
| `l` | Show the terraform log | Done, Error |
| `j` / `k` / `↑` / `↓` | Move by one | Log |
| `PgUp` / `PgDn` | Move by a page | Log |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | Log |
| `Esc` | Return to the result | Finished log |
| `ctrl+r` | Retry | Error, after `tfui apply -auto-approve` |
| `Esc` | Back to Plan; quits a standalone `tfui apply` | Done, Error |
| `q` | Back to home | Always |

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

## Targeting

**CLI:** `tfui apply -target=X` opens the plan view with those targets, and `a` applies the saved plan. Without `-target`, that plan covers every resource. `tfui apply -auto-approve -target=X` has no saved plan: terraform plans and applies in one run, with the command's targets. Without `-target`, `tfui apply -auto-approve` applies every pending change. Apply never reads a plan an earlier `tfui plan` saved, so `tfui plan -target X && tfui apply` plans every pending change.

**TUI:** Pin resources with `Space` in the Plan view. Press `a` and Plan shows a new plan with the pins as terraform targets, with nothing applied. Press `a` again to confirm and apply it, or `A` to apply it without a confirmation.

## Moving between screens

```
Plan ──a──→ Apply (confirming)
Plan ──a or A, plan stale──→ Plan (new plan, nothing applied) ──a──→ Apply (confirming)
Plan ──A──→ Apply (auto-approve: skip confirmation)
               │
               ├── y → Apply (running) → Apply (success)
               │                       → Apply (error) ──Esc──→ Plan (same plan, stale)
               └── n/Esc → return to plan
```

## On the command line

```bash
# Review the plan, then confirm the apply
tfui apply -project ./infra

# Skip review and confirmation (required for non-interactive apply)
tfui apply -project ./infra -auto-approve

# Headless: no animation. As with terraform without a TTY, leaving out
# -auto-approve fails with "apply not allowed for non-interactive use" (exit 1).
tfui apply -project ./infra -ci -auto-approve

# Apply only specific resources
tfui apply -project ./infra -target aws_instance.web

# With chdir
tfui apply -project ./infra -chdir modules/networking
```

Without `-auto-approve`, `tfui apply` opens Plan first; press `a` there to hand the reviewed plan to Apply.
`tfui apply` [refuses a plan loaded with `-plan`](../reference/cli-reference.md#tfui-apply), with `-auto-approve` too.

### Output Examples

Apply writes nothing to stdout. The outcome goes to stderr, and the exit code is the signal. A successful run prints the same sentence as the success screen:

```
Apply complete. Resources: 1 added, 0 changed, 0 destroyed.
```

The counts are terraform's own, so you can check an apply against the approved plan. Terraform prints none for a failed run, so the outcome reports what did finish:

```
Error: creating local_file: ...
Applied before the failure: 1 added, 0 changed, 0 destroyed.
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Plan](plan.md) — review changes before applying
- [Risk Analysis](risk.md) — assess risk before applying
