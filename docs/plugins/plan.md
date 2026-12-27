---
layout: default
parent: Features
title: Terraform Plan Viewer — Tree Navigation
id: plan
key: p
seo:
  description: Navigate terraform plan changes as an expandable tree with inline risk badges, attribute diffs, and targeted apply.
description: "Describes how Plan shows a plan as a tree with risk badges, attribute diffs and pins."
audience: "Users reviewing a plan before they apply it, and contributors changing plan"
category: operations
default_enabled: true
---

# Plan Review

Review a `terraform plan` as a tree with a risk badge on each change. Filter it, expand any diff, and pin the resources you want to apply.

![Plan review]({{ site.baseurl }}/assets/demo/plan-review.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| See what will change | Press `p` | `tfui plan -ci` |
| Get plan as JSON | — | `tfui plan -json` |
| Plan specific resources | Press `p`, pin resources | `tfui plan -target X` |
| Plan then apply | `p` → review → `a` → `y` | `tfui apply` |

## In tfui

Press `p` on Home. `terraform plan` starts at once against the current context.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List, detail & log |
| `PgUp` / `PgDn` | Move by a page | List, detail & log |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List, detail & log |
| `Enter` / `i` | Expand/collapse a module, or inspect a change's attribute diffs | List |
| `Enter` | Run the plan | "Ready to plan." |
| `/` | Filter by address (fuzzy), or by action when the text is only an action symbol | List |
| `Space` | Pin/unpin selected resource | List & detail |
| `Ctrl+p` | Toggle pinned-only view, which ends with the last pin | List (when pins > 0) |
| `Ctrl+u` | Clear all pins | List |
| `Ctrl+t` | Toggle tree/flat view | List |
| `[` / `]` | Collapse/expand all (tree) | Tree mode |
| `←` / `→` | Horizontal pan | List & detail |
| `Ctrl+w` | Toggle line wrap | List & detail |
| `a` | Apply, after a confirmation. On a stale plan it replans and shows the new plan without applying; press `a` again on that plan (see [Applying a stale plan](#applying-a-stale-plan)). If a filter or the pinned-only view hides changes of the plan, it first shows every change; press it again to go on. Exception: [A plan loaded with `-plan`](#a-plan-loaded-with--plan) | List |
| `A` | Auto-approve (apply immediately, no confirmation). On a stale plan it replans and shows the new plan, as `a` does; press `A` again on that plan. If a filter or the pinned-only view hides changes of the plan, the first `A` shows every change and applies nothing; press `A` again to apply that same plan. If the plan goes stale after `a` or `A` but before Apply starts, Apply does not start and Plan shows the stale plan. A plan is stale after a pin change you make, an invalidation (such as after an apply, even a failed or cancelled one), or a cancelled or failed replan. A plan that an invalidation made stale shows no risk until Plan runs again; a pin change keeps a risk already shown. The App's pruning of pins with no changes leaves the plan current and keeps its risk assessment; leaving Plan for home still ends the targeted plan, so the next `p` replans. Exception: [A plan loaded with `-plan`](#a-plan-loaded-with--plan) | List |
| `t` | Taint → opens Taint | List |
| `T` | Untaint → opens Untaint | List |
| `e` | Edit in $EDITOR | List & detail |
| `!` | Batch action palette (taint, untaint; also apply and auto-apply when the plan has changes, with a title that says what an apply covers). Exception: [A plan loaded with `-plan`](#a-plan-loaded-with--plan) | List (when pins > 0) |
| `l` | Show the terraform log | After a plan ran |
| `ctrl+r` | Re-run plan (refresh). With `-plan <file>` it reads the file again and shows a read or parse error in place; with `-plan -` there is no `^r`, because the stdin snapshot cannot be read again | Plan finished or failed |
| `u` | Force-unlock | Locked error |
| `Esc` / `q` | Back to home | Always |

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

### Applying a stale plan

`a` and `A` apply only a plan you can see. On a stale plan, such as after you pin a resource, they plan again and the list shows the result with this line under its summary:

```
Nothing applied yet: review this plan, then press a or A again.
```

In a short pane, once the list is down to the row under the cursor, the risk goes first, then the actions bar, then the summary. This line goes last, from its start where it wraps, so the filter line and the row under the cursor stay. In a macro or dry run, a plan loaded with `-plan` can come back unchanged.

`a` on that plan opens Apply's confirmation, and `A` applies it. The line goes away once you ask, when the plan goes stale and when Plan runs again. A replan with nothing to change shows only its verdict, and a failed one its error. If you leave Plan before the replan ends, nothing opens when it does.

### A plan loaded with `-plan`

A plan loaded with `-plan` is JSON, so there is no plan file for terraform to apply. `a` and `A` change nothing and say `Nothing applied: a JSON plan cannot be applied`. The actions bar leaves both out, and the `!` palette of a plan with changes shows the reason instead of them.

To apply, run `tfui` without `-plan`. In a session that has a loaded plan, picking a directory in the Chdir screen also makes terraform plan there, and that plan can be applied. A macro or a dry run runs no terraform, so it records the apply of a loaded plan.

### Targeted plans

A replan keeps [the command's flags](../reference/cli-reference.md#tfui-plan).

A plan that ran with targets (pins or `-target`) and has changes shows `[targeted]` after its summary, also when the App has since unpinned those targets. With nothing to change it says "No changes to the targeted resources. Other resources may have changes." instead; a run without targets says the infrastructure is up to date.

A plan loaded with `-plan` ignores those targets. It shows `[targeted]` or the targeted message only when its JSON has `"complete": false`, as a plan made with `-target` does. A plan written by Terraform before 1.8 has no such field and shows neither.

Terraform also plans the dependencies of a target, and `a` and `A` apply the whole plan. When the App prunes pins with no changes, Plan therefore leaves the pinned-only view and shows every change.

A pin that names a resource without its instance key (`aws_instance.web`) selects every instance of it and stays while any of them changes. Those instances show as pinned, `Ctrl+p` lists them, and taint and untaint from the `!` palette act on the ones the plan changes. When their confirmation cannot name every resource in the current terminal and a filter or a collapsed module hides one, the first `t` or `T` drops the filter, expands the tree and asks nothing; repeat it to get the confirmation. When the pins that match no change in the list do not all fit in the confirmation in full, `t` and `T` change nothing and say so, with the first names, or in a terminal under 9 rows only that it is too small. After a failed or cancelled plan the list is not on the screen, so `t` and `T` ask only when the confirmation names every resource in full, and otherwise change nothing and say so. In a terminal too small for the question they change nothing either, nor do they when the question would count or cut a resource and the terminal has fewer than 9 rows, too few to show the list. A resize that leaves no room for an open question closes it. A taint or untaint question from the `!` palette also closes, changes nothing and says so when the pins change, as when a finished plan prunes one; a question about the row under the cursor stays open. `Space` on any of them drops the pin for all of them. `a` and `A` still show every change first.

The `!` palette closes when the pins change, as when a finished plan prunes one, so it never acts on an address that is no longer pinned. Open it again to act on the pins that are left.

### Forgets, moves, imports and outputs

`a` and `A` apply the whole saved plan, so the list also shows what it does besides creating, updating, deleting and replacing resources:

| Marker | Change | The row says |
|--------|--------|--------------|
| `.` | Forget: the object stays and is not destroyed | `(will no longer be managed by Terraform)` |
| `~.` | Move to another address | `(moved from <address>)` |
| `+.` | Import into the state | `(imported from <id>)` |

The text comes after the risk and `(phantom)` markers, so a narrow terminal cuts it first; the details have the whole address or ID. A change that also moves or imports keeps its own action and marker and counts once, under that action; its row and details still name the old address or the import ID. So an update that imports is not in the `to import` count, although Terraform's own summary counts it there too. A resource that is both moved and imported, with no other change, is a move.

The outputs that change are listed under the resource rows, after `Changes to Outputs:`, each as the marker of its action and its name, with no value. The cursor reaches them, but they cannot be pinned, tainted, untainted, edited or inspected. A filter or the pinned-only view never leaves one out: when no resource matches, they follow `No matching changes.`, and the summary still counts them. While the cursor is on an output or on a module row of the tree view, the actions bar leaves out `edit`, `taint` and `untaint`.

The provider actions that applying invokes are listed last, after `Actions to invoke:`, each as its address and, in parentheses, the event and resource that invoke it, as in `action.local_command.hello (AfterCreate of terraform_data.a)`. One asked for with `-invoke` has no parentheses, and no row shows a value of the action's configuration. These rows behave as output rows do: they cannot be pinned, tainted, untainted, edited or inspected, and a filter never leaves one out.

In a short terminal the list gives up its rows first, down to the cursor's row, then the summary its end; the actions bar stays. While Plan asks you to review a new plan, [another order](#applying-a-stale-plan) applies.

A pin becomes a `-target` of the next plan, and `t` and `T` run `terraform taint` and `untaint`. Terraform treats these rows as follows:

| Row | `-target` | `taint` and `untaint` |
|-----|-----------|-----------------------|
| Forget | Accepted | Accepted; a tainted resource is still only forgotten |
| Move | The new address alone fails, and Terraform's error names the old address to add as a target | Fail with "No such resource instance": the state still has the old address |
| Import | Accepted | Fail with "No such resource instance" |

### Filter by action

When the whole filter text is one of these symbols, the list keeps only the changes of that action:

| Type | Keeps |
|------|-------|
| `+` | creates |
| `~` | updates |
| `-` | deletes |
| `-/+` | replacements, both delete-then-create and create-then-delete |
| `.` | forgets |
| `~.` | moves |
| `+.` | imports |

Any other text is a fuzzy match on the resource address, so `+aws` or `-/` search addresses. The action filter combines with `Ctrl+p` (pinned only) and with tree view.

A filter narrows the list, not the apply: `a` and `A` first drop a filter that hides changes, as the keybindings above say. A collapsed tree group hides nothing in this sense, because its row counts the changes in it.

## Moving between screens

```
Home ──p──→ Plan (loading) ──→ Plan (results)
                                  │
                                  ├── Enter → expand diffs
                                  ├── Space → pin for the next plan
                                  ├── a → Apply (the reviewed plan file)
                                  ├── a, plan stale → Plan (new results) ──a──→ Apply
                                  └── q → Home
```

## On the command line

```bash
# Default: spinner with elapsed time
tfui plan -project ./infra

# Headless: tree-view text output (no animation)
tfui plan -project ./infra -ci

# JSON: terraform's own plan document
tfui plan -project ./infra -json

# Targeted: plan only specific resources
tfui plan -project ./infra -target aws_instance.web -target aws_s3_bucket.old

# With chdir
tfui plan -project ./infra -chdir modules/networking
```

### Output Examples

**Headless:**
```
+ aws_instance.web
~ aws_security_group.main
- aws_s3_bucket.old
-/+ aws_db_instance.primary

Plan: 1 to add, 2 to change, 1 to destroy.
Risk: critical
```

Replacements count under "change". The `Risk:` line shows the highest risk among the changes and is left out when no change carries risk.

**`-json`:** the output is terraform's own `terraform show -json` document, passed through unchanged. Risk and phantom analysis are not in it.

In the TUI, `tfui plan -json` lists the same changes as `tfui plan`, without a risk assessment, and prints the document when you quit. It applies nothing: `a` and `A` say `Nothing applied: plan -json only prints the plan`, the actions bar leaves both out, and the `!` palette of a plan with changes shows the reason instead of them. With `-plan`, the reason is that of [a loaded plan](#a-plan-loaded-with--plan).

When tfui cannot read the document of a plan that terraform made, it still prints the document, reports the error on stderr and exits `1`.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes). Plan exits `2` when the plan has changes; forgets, output changes, action invocations, and moves and imports with no other change count, although the tree view on stdout does not list them.

## Related

- [Apply](apply.md) — execute the planned changes
- [Risk Analysis](risk.md) — risk breakdown by severity
- [Blast Radius](blastradius.md) — module-grouped impact view
