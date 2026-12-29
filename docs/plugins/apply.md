---
layout: default
parent: Features
title: "Terraform Apply with Context and Pinned Resources"
id: apply
key: a
seo:
  description: "Apply Terraform changes from a terminal UI: review the plan, confirm, target pinned resources, and track elapsed time."
description: "Describes how Apply applies changes: the confirmation, targets, results and exit codes."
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
| Apply all changes | `p` → `a` → `y` | `tfui apply` → `a` → `y` |
| Apply specific resources | `p` → pin X → `a` → review → `a` → `y` | `tfui apply -target X` → `a` → `y` |
| Apply without review or confirmation | `p` → `A`, except a destroy plan | `tfui apply -auto-approve` |
| Destroy everything | `p` → `c` → `d` → `a` → `y` | `tfui plan -destroy` → `a` → `y` |
| Check apply result | Success/error screen | Exit code + stderr outcome |

## In tfui

Press `a` in Plan after reviewing the changes. Opened from Home, Apply has no reviewed plan and stays idle until Plan hands it one. Plan hands it none for [a plan loaded with `-plan`](plan.md#a-plan-loaded-with--plan).

Apply runs every change in the plan and shows terraform's log with the elapsed time. To apply only some resources, see [Targeting](#targeting).

### Confirmation

```text
Are you sure you want to apply these changes?
Plan: 1 to change, 1 to destroy [targeted]
Overall risk: CRITICAL
Destroys or replaces:
  aws_db_instance.main

[y]es / [n]o
```

- For [a destroy plan](plan.md#destroy-and-refresh-only-plans), the first line is `This is a destroy plan. Are you sure you want to apply it?`
- The counts, the `[targeted]`, `[destroy]` and `[refresh-only]` marks and the risk are those of the Plan view.
- The counts include forgets, moves, imports, output changes and action invocations, as in `Plan: 1 to forget, 1 output to change`. Plan's list names them. For [a refresh-only plan](plan.md#what-a-refresh-only-plan-records) they count what changed outside Terraform, as in `Plan: 1 changed outside Terraform [refresh-only]`.
- The risk line reads `Risk not assessed yet` when you ask to apply before the assessment ends, and stays so.
- `Destroys or replaces:` lists at most 10 addresses, then `… and N more`. A deposed object shows its key, as in `aws_instance.web (deposed abcd1234)`: the live object at that address stays.
- An address longer than a row continues on the next one, and the row before ends in `↵`.
- Leaving the confirmation, with `n`, `Esc`, `q` or by opening another view, ends the request. Press `a` in Plan to ask again.

While another operation runs, such as a replan, Apply does not open and the status bar says which one.

### Confirmation on a short terminal

The confirmation cannot scroll, so on a short terminal it leaves out, in this order:

1. the blank row
2. the list of addresses, which becomes its number, as in `Destroys or replaces: 2`
3. the counts row, with its marks
4. the number

The question, which names a destroy plan, the risk and `[y]es / [n]o` always stay. Where they need it, they take the whole terminal, without the header, the frame and the hints. Where even they do not fit, Apply [asks for a larger terminal](../reference/keys.md#a-terminal-too-small-for-the-question) and ignores `y`.

The number also replaces the list when an address has a single character wider than a row.

### Result

A successful apply shows `Apply complete. Resources: …` with terraform's counts, or only `Apply complete.` when terraform printed none, and the duration. When terraform invoked any provider actions, their count follows, as in `Actions: 4 invoked.` After a failure the counts are resources only.

After a failed or cancelled apply of a reviewed plan, `Esc` shows that plan marked stale without running terraform, and `a` or `A` there makes a new plan to review; a standalone `tfui apply` quits on `Esc`. A failed `tfui apply -auto-approve` can be retried with `Ctrl+r`.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `Y` | Confirm and apply | Confirming |
| `n` / `N` / `Esc` | Cancel and return to Plan | Confirming |
| `Ctrl+C` | Cancel terraform; press it again to be asked whether to quit | Running |
| `l` | Show the terraform log | Done, Error |
| `j` / `k` / `↑` / `↓` | Move by one | Log |
| `PgUp` / `PgDn` | Move by a page | Log |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | Log |
| `Esc` | Return to the result | Finished log |
| `Ctrl+r` | Retry | Error, after `tfui apply -auto-approve` |
| `Esc` | Back to Plan; quits a standalone `tfui apply`; does nothing [while terraform applies](../reference/keys.md#leave-a-view-while-it-works) | Done, Error |
| `q` | Back to Home, where a running apply goes on; quits a standalone `tfui apply`, which tfui [refuses](../reference/keys.md#a-view-started-as-a-command) while the apply runs | Always |

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

## Targeting

**In tfui:** pin resources with `Space` in Plan. Press `a`, and Plan makes a new plan with the pins as terraform targets and applies nothing yet. Press `a` again to open its confirmation, or `A` to apply it without one, unless it is a destroy plan.

**On the command line:** `-target` limits the plan, and without it the plan covers every resource.

- `tfui apply -target X` opens Plan with that target. `a`, then `y`, applies the plan it shows.
- `tfui apply -auto-approve -target X` plans and applies in one run, with no saved plan to review.
- `tfui apply` has no `-destroy`, `-refresh-only`, `-refresh` or `-replace`. Run [`tfui plan`](../reference/cli-reference.md#tfui-plan) with them and press `a`, or choose [the plan mode](plan.md#destroy-and-refresh-only-plans) with `c`; the flags last for the later plans of that session too, until you switch to another member or workspace.
- Apply never reads a plan that an earlier `tfui plan` saved, so `tfui plan -target X && tfui apply` plans every pending change.

Either way, terraform also plans what the targets depend on.

## Moving between screens

```text
Plan ──a──→ Apply (confirming)
               ├── y ──→ Apply (running)
               └── n/Esc ──→ Plan
Plan ──A──→ Apply (running)
Plan ──a or A, plan stale──→ Plan (new plan, nothing applied)

Apply (running) ──→ Apply (success)
                └─→ Apply (error) ──Esc──→ Plan (same plan, stale)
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

```text
Apply complete. Resources: 1 added, 0 changed, 0 destroyed.
```

When terraform invoked any provider actions, their count follows:

```text
Apply complete. Resources: 1 added, 0 changed, 0 destroyed. Actions: 4 invoked.
```

The counts are terraform's own, so you can check an apply against the approved plan. Terraform prints none for a failed run, so the outcome reports the resources that did finish, without a count of actions:

```text
Error: creating local_file: ...
Applied before the failure: 1 added, 0 changed, 0 destroyed.
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Plan](plan.md) — review changes before applying
- [Risk Analysis](risk.md) — assess risk before applying
