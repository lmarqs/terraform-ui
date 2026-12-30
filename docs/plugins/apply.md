---
layout: default
title: "Terraform Apply with Context and Pinned Resources"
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
| Apply a saved plan, without a question | — | `tfui apply prod.tfplan` |
| Apply without review or confirmation | `p` → `A` | `tfui apply -auto-approve` |

## In tfui

Press `a` in Plan after reviewing the changes. Opened from Home, Apply shows the last apply of the session, or asks you to plan first when there was none.

Apply runs every change in the plan and shows terraform's log. To apply only some resources, see [Targeting](#targeting).

### Confirmation

```text
Are you sure you want to apply these changes?
Plan: 1 to change, 1 to destroy [targeted]
Overall risk: CRITICAL
Destroys or replaces:
  aws_db_instance.main

[y]es / [n]o
```

- The counts, the marks such as `[targeted]` and `[destroy]`, and the risk are those of the Plan view.
- The risk line reads `Risk not assessed yet` when you ask to apply before the assessment ends.
- `Destroys or replaces:` lists every address; `↑` and `↓` scroll it. A deposed object shows its key, as in `aws_instance.web (deposed abcd1234)`: the live object at that address stays.

### Keys

| Key | Action | When |
|-----|--------|------|
| `y` / `n` | [Apply, or return to Plan](../reference/keys.md#answer-a-question) | Confirming |
| `Ctrl+C` | [Stop terraform](../reference/keys.md#stop-terraform-with-ctrlc) | Running |
| `l` | Show the terraform log | Done, Error |
| `Ctrl+r` | Retry | Error, after `tfui apply -auto-approve` |

The apply goes on when you [leave the view](../reference/keys.md#leave-a-view-while-it-works).

After a failed or cancelled apply of a reviewed plan, `Esc` shows that plan, now [stale](plan.md#what-a-and-a-do): `a` or `A` there makes a new plan to review.

In a standalone `tfui apply`, `n` and this `Esc` [end the command](../reference/cli-reference.md#tfui-apply) instead.

## Targeting

**In tfui:** pin resources with `Space` in Plan. Press `a`, and Plan makes a new plan with the pins as terraform targets and applies nothing yet. Press `a` again to open its confirmation, or `A` to apply it without one.

**On the command line:** `-target` limits the plan.

- `tfui apply -target X` opens Plan with that target. `a`, then `y`, applies the plan it shows.
- `tfui apply -auto-approve -target X` plans and applies in one run.
- To apply what an earlier plan showed, save it: `tfui plan -target X -out=x.tfplan`, then `tfui apply x.tfplan`. `tfui apply` alone plans every pending change.

## On the command line

```bash
# Review the plan, then confirm the apply
tfui apply

# Headless: needs -auto-approve or a plan file
tfui apply -ci -auto-approve
```

The [CLI reference](../reference/cli-reference.md#tfui-apply) has the flags.

### Output Examples

Apply writes nothing to stdout. The outcome goes to stderr, and the [exit code](../reference/cli-io-contract.md#exit-codes) is the signal. The counts are terraform's, and are left out when terraform printed none:

```text
Apply complete. Resources: 1 added, 0 changed, 0 destroyed.
```

When terraform invoked any provider actions, ` Actions: 4 invoked.` follows.

After a failed run, the outcome counts the resources that did finish, without the actions:

```text
Error: creating local_file: ...
Applied before the failure: 1 added, 0 changed, 0 destroyed.
```

## Related

- [Plan](plan.md) — review changes before applying
- [Risk Analysis](risk.md) — assess risk before applying
