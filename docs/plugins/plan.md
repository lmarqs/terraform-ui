---
layout: default
title: Terraform Plan Viewer — Tree Navigation
key: p
seo:
  description: Navigate terraform plan changes as an expandable tree with inline risk badges, attribute diffs, and targeted apply.
description: "Describes how Plan shows a plan as a list or a tree with risk badges, attribute diffs and pins."
audience: "Users reviewing a plan before they apply it, and contributors changing plan"
category: operations
default_enabled: true
---

# Plan Review

Review a `terraform plan` as a list, or as a tree with `Ctrl+t`, with a risk badge on each change. Filter it, expand any diff, and pin the resources you want to apply.

![Plan review]({{ site.baseurl }}/assets/demo/plan-review.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| See what will change | Press `p` | `tfui plan -ci` |
| Get plan as JSON | — | `tfui plan -json` |
| Plan specific resources | Press `p`, pin resources, press `Ctrl+r` | `tfui plan -target X -target Y` |
| Plan to replace a resource | — | `tfui plan -replace X` |
| Plan to destroy | — | `tfui plan -destroy` |
| See what changed outside terraform | — | `tfui plan -refresh-only` |
| Plan then apply | `p` → review → `a` → `y` | `tfui apply` |

## In tfui

Press `p` on Home. `terraform plan` starts at once against the current context.

### Keys

Plan has the [keys that several views share](../reference/keys.md#keys-several-views-share), such as `Space` to pin and `/` to filter. These are its own:

| Key | Action | When |
|-----|--------|------|
| `a` | Apply, after a confirmation ([what `a` and `A` do](#what-a-and-a-do)) | List |
| `A` | Apply at once, with no confirmation ([what `a` and `A` do](#what-a-and-a-do)) | List |
| `t` / `T` | Open [Taint or Untaint](taint.md) | List |
| `e` | Edit in [your editor](../reference/cli-reference.md#environment-variables) | List & detail |
| `!` | Taint, untaint, apply or auto-apply, for all pinned resources | List (when pins > 0) |
| `l` | Show the terraform log | After a plan ran |
| `Ctrl+r` | Plan again | Plan finished or failed |
| `Enter` | Run the plan | "Ready to plan." |
| `u` | [Force-unlock](forceunlock.md) | Locked error |

A plan goes on when you [leave the view](../reference/keys.md#leave-a-view-while-it-works). `Ctrl+C` over its log [stops it](../reference/keys.md#stop-terraform-with-ctrlc).

### Attribute diffs

The details of a change show each attribute with its old value after `-` and its new value after `+`. A string of several lines shows only its changed lines, with two unchanged lines around them. JSON in a string, such as a policy, is indented first, so the diff shows the keys that changed.

### Sensitive values

An attribute that terraform marks sensitive shows as `(sensitive)`. In the details, `x` reveals the first one. Each further press hides that one and reveals the next; after the last, `x` hides it. Closing the details hides it too.

### What `a` and `A` do

Both apply the whole saved plan: `a` opens [Apply's confirmation](apply.md#confirmation), and `A` applies without one. They apply only a plan you can see, so the first press applies nothing when:

- **Changes are hidden** by a filter, the pinned-only view or a collapsed group. The press shows every change.
- **The plan is stale.** The press plans again.

Review what the list now shows, then press `a` or `A` again.

A plan is stale after:

- you change the pins, also while the plan runs
- the state or the configuration changes, such as by an apply, even a failed or cancelled one
- a replan fails or is cancelled

If the plan goes stale after your press but before the apply starts, nothing is applied.

### Targeted plans

Pin resources with `Space`, then replan with `Ctrl+r` or `a`: terraform plans only them and what they depend on. The [pins](../reference/keys.md#pins) stay after the replan, which also keeps [the command's flags](../reference/cli-reference.md#tfui-plan).

A plan that ran with targets (pins or `-target`) and has changes shows `[targeted]` after its summary. With nothing to change it says "No changes to the targeted resources. Other resources may have changes." instead.

### Destroy and refresh-only plans

You review and apply the plans of `tfui plan -destroy` and `tfui plan -refresh-only` like any other, and every replan of the session keeps the flag. The mark `[destroy]` or `[refresh-only]` follows the summary.

A refresh-only plan lists what changed outside terraform, and `-` marks an object that no longer exists. Applying it records these changes in the state and touches no object, so its rows have no risk.

### A plan loaded with `-plan`

A plan loaded with [`-plan`](../reference/cli-reference.md#pre-seeded-data--plan--state) is for review only: `a` and `A` end in terraform's error and change nothing. To apply, run `tfui` without `-plan`, or give terraform's own plan file to [`tfui apply`](../reference/cli-reference.md#tfui-apply).

The JSON does not name the kind of the plan, so a loaded destroy plan has no `[destroy]`. A loaded plan shows `[targeted]` only when its JSON has `"complete": false`, as that of a plan made with `-target` does.

### A loaded plan that failed

When terraform hits an error while it plans, such as a failed precondition, it can still write the `-out` file. The JSON of that file has the changes terraform had worked out and `"errored": true`. Loaded with `-plan`, such a plan shows those changes under this line:

```text
Plan failed: terraform hit an error, so changes may be missing.
```

### Forgets, moves, imports and outputs

The list also shows what the plan does besides creating, updating, deleting and replacing resources:

| Marker | Change | The row says |
|--------|--------|--------------|
| `.` | Forget: the object stays and is not destroyed | `(will no longer be managed by Terraform)` |
| `~.` | Move to another address | `(moved from <address>)` |
| `+.` | Import into the state | `(imported from <id>)` |

A resource that moves or imports and also changes has the marker of that change. Its row still names the old address or the import ID.

Outputs that change follow the resources, by name and without their value. Last come the provider actions that applying invokes, after `Actions to invoke:`. A filter or the pinned-only view never leaves these rows out. You cannot pin, taint, edit or inspect them.

The summary has [terraform's counts](../reference/cli-io-contract.md#plan-tree-view), then those of moves, forgets, outputs and actions.

### Filter by action

When the whole filter text is one of these symbols, the list keeps only the changes of that action: `+` creates, `~` updates, `-` deletes, `-/+` replacements, `.` forgets, `~.` moves, `+.` imports. Any other text is a fuzzy match on the resource address.

## On the command line

```bash
# Opens Plan
tfui plan

# Headless: one line for each change, terraform's counts and the highest risk
tfui plan -ci

# JSON: terraform's own plan document
tfui plan -json

# Only these two resources
tfui plan -target aws_instance.web -target aws_s3_bucket.old
```

The [CLI reference](../reference/cli-reference.md#tfui-plan) has the flags, and the [I/O contract](../reference/cli-io-contract.md#plan-tree-view) the text output. With `-detailed-exitcode`, Plan exits `2` when the plan has changes; see [exit codes](../reference/cli-io-contract.md#exit-codes).

**`-json` prints sensitive values.** Its output is terraform's own `terraform show -json` document, unchanged, without risk and phantom marks.

## Related

- [Risk Analysis](risk.md) — risk breakdown by severity
- [Blast Radius](blastradius.md) — module-grouped impact view
