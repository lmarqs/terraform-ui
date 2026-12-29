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
| Plan specific resources | Press `p`, pin resources, press `Ctrl+r` | `tfui plan -target X` |
| Plan to replace a resource | — | `tfui plan -replace X` |
| Plan to destroy | — | `tfui plan -destroy` |
| See what changed outside terraform | — | `tfui plan -refresh-only` |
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
| `a` | Apply, after a confirmation ([what `a` and `A` do](#what-a-and-a-do)) | List |
| `A` | Apply at once, with no confirmation ([what `a` and `A` do](#what-a-and-a-do)) | List |
| `t` | Taint → opens Taint | List |
| `T` | Untaint → opens Untaint | List |
| `e` | Edit in [your editor](../reference/cli-reference.md#environment-variables) | List & detail |
| `!` | Batch action palette (taint, untaint, apply, auto-apply) | List (when pins > 0) |
| `x` | Reveal the next [sensitive value](#sensitive-values), or hide the last one | Detail of a change with sensitive attributes |
| `l` | Show the terraform log | After a plan ran |
| `Ctrl+r` | Re-run plan (refresh). With `-plan <file>` it reads the file again; with `-plan -` there is no `^r` | Plan finished or failed |
| `u` | Force-unlock | Locked error |
| `Ctrl+C` | Cancel terraform; press it again to be asked whether to quit | Running log |
| `Esc` | Close details or the log; from the list, go Home, or quit a standalone `tfui plan`, but not while the plan runs. [A running plan goes on](../reference/keys.md#leave-a-view-while-it-works) | Always |
| `q` | Close details or the log, where a running plan goes on; from the list, go Home, or quit a standalone `tfui plan`, which tfui [refuses](../reference/keys.md#a-view-started-as-a-command) while the plan runs | Always |

### Attribute diffs

The details of a change show each attribute with its old value after `-` and its new value after `+`. A string of several lines shows its changed lines instead, with two unchanged lines around them:

```text
  user_data:
      … 3 unchanged lines
      systemctl enable app
      systemctl start app
    - echo "v1" > /etc/version
    + echo "v2" > /etc/version
```

- **JSON in a string**, such as a policy, is indented first, so the diff shows the keys that changed.
- **Characters that do not print** show escaped, such as `\x1b`.

The [Risk](risk.md) details show the same diffs, where sensitive values always stay hidden.

### Sensitive values

An attribute that terraform marks sensitive shows as `(sensitive)`. In the details, `x` reveals the first one and scrolls to it. Each further press hides that one and reveals the next; after the last, `x` hides it.

A revealed value is hidden again when you close the details.

### What `a` and `A` do

Both apply the whole saved plan: `a` opens [Apply's confirmation](apply.md#confirmation), and `A` applies without one. They apply only a plan you can see, so the first press does something else when:

- **Changes are hidden** by a filter, the pinned-only view or a collapsed group. The first press shows every change and applies nothing; press again to go on.
- **The plan is stale.** The first press [plans again](#applying-a-stale-plan) and applies nothing; press again on the new plan.

If the plan goes stale after `a` or `A` but before Apply starts, Apply does not start and Plan shows the stale plan.

### Applying a stale plan

A plan is stale after:

- you change the pins, also while the plan runs
- something invalidates it, such as an apply, even a failed or cancelled one
- a replan fails or is cancelled

An invalidated plan shows no risk until Plan runs again; a pin change keeps a risk already shown.

On a stale plan, `a` and `A` plan again, and the list shows the result with this line under its summary:

```text
Nothing applied yet: review this plan, then press a or A again.
```

### A plan loaded with `-plan`

A plan loaded with `-plan` is JSON, for review only. `a` and `A` give the file to terraform, which answers `Failed to load "plan.json" as a plan file` and changes nothing.

To apply, run `tfui` without `-plan`, or give terraform's own plan file to [`tfui apply`](../reference/cli-reference.md#tfui-apply). In a session that has a loaded plan, picking a directory in the Chdir screen also makes terraform plan there, and that plan can be applied.

### A loaded plan that failed

When terraform hits an error while it plans, such as a failed precondition, it can still write the `-out` file. The JSON of that file has the changes terraform had worked out and `"errored": true`. Loaded with `-plan`, such a plan shows those changes under this line:

```text
Plan failed: terraform hit an error, so changes may be missing.
```

Each change keeps its risk badge, but the plan gets no overall risk, because a missing change could be riskier.

On the command line, `tfui plan` writes the tree view without its `Risk:` line, or the `-json` document as for any loaded plan, writes the line above to stderr and exits `1`.

### Targeted plans

Pin resources with `Space`, then replan with `Ctrl+r` or `a`: terraform plans only them. Pins stay until an apply or until you
remove them, also those of resources that the replan does not change.

A replan keeps [the command's flags](../reference/cli-reference.md#tfui-plan).

A plan that ran with targets (pins or `-target`) and has changes shows `[targeted]` after its summary. With nothing to change it says "No changes to the targeted resources. Other resources may have changes." instead.

A plan loaded with `-plan` ignores those targets, but the plan command that a macro or `tfui -dry-run` records has them. The loaded plan shows `[targeted]` or the targeted message only when its JSON has `"complete": false`, as a plan made with `-target` does, and no `"errored": true`: a [plan that failed](#a-loaded-plan-that-failed) is incomplete too.

Terraform also plans the dependencies of a target, and `a` and `A` apply the whole plan.

### Destroy and refresh-only plans

`tfui plan -destroy` and `tfui plan -refresh-only` run terraform's plans of that kind. You review and apply them like any other,
and every replan of the session keeps the flag.

- **A destroy plan** shows `[destroy]` after its summary. The plan lists every resource it destroys.
- **A refresh-only plan** shows `[refresh-only]`. It lists what changed outside terraform, and `-` marks an object that no longer
  exists. Applying it records these changes in the state and touches no object, so its rows have no risk. Its summary counts
  them:

```text
~ aws_security_group.web
- aws_instance.old

Plan: 2 changed outside terraform [refresh-only]
```

Without changes, either says `No changes.` with its mark.

The JSON of a plan does not name its kind. So a destroy plan loaded with `-plan` has no `[destroy]`, and tfui takes a loaded plan
for a refresh-only one when it has changes made outside terraform and no resource to change.

### Batch taint and untaint

The `!` palette asks about every pinned resource at once. The [rules for questions](../reference/keys.md#answer-a-question) say what it lists.

### Forgets, moves, imports and outputs

`a` and `A` apply the whole saved plan, so the list also shows what it does besides creating, updating, deleting and replacing resources:

| Marker | Change | The row says |
|--------|--------|--------------|
| `.` | Forget: the object stays and is not destroyed | `(will no longer be managed by Terraform)` |
| `~.` | Move to another address | `(moved from <address>)` |
| `+.` | Import into the state | `(imported from <id>)` |

The summary counts as Terraform does: a replacement is one to add and one to destroy, and an update that also imports is in both the `to change` and the `to import` count. After Terraform's counts come those of moves, forgets, outputs and actions.

A change that also moves or imports keeps its own action and marker; its row and details still name the old address or the import ID. The `to move` count has only moves with no other change to the resource.

Outputs and provider actions follow the resource rows:

- **Outputs that change** come after `Changes to Outputs:`, each as the marker of its action and its name, with no value.
- **Provider actions that applying invokes** come last, after `Actions to invoke:`, each as its address and, in parentheses, the event and resource that invoke it, as in `action.local_command.hello (AfterCreate of terraform_data.a)`. No row shows a value of the action's configuration.

The cursor reaches these rows, but they cannot be pinned, tainted, untainted, edited or inspected. A filter or the pinned-only view never leaves one out.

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

Any other text is a fuzzy match on the resource address. The action filter combines with `Ctrl+p` (pinned only) and with tree view.

### In a short terminal

The list gives up its rows first, down to the cursor's row, then the summary its end; the actions bar stays.

While Plan asks you to review a new plan, the order after the list is the risk, the actions bar, the summary and last the `Nothing applied yet` line, from its start where it wraps. The filter line and the row under the cursor stay.

On a [loaded plan that failed](#a-loaded-plan-that-failed), the `Plan failed` line stands above the list and outlasts every other row. Where the whole line would leave the list no row, it is cut to one row.

## Moving between screens

```text
Home ──p──→ Plan (loading) ──→ Plan (results)
                                  │
                                  ├── Enter → expand diffs
                                  ├── Space → pin for the replan
                                  ├── a → Apply (the reviewed plan file)
                                  ├── a, plan stale → Plan (new results) ──a──→ Apply
                                  └── q → Home
```

## On the command line

```bash
# Opens Plan
tfui plan -project ./infra

# Headless: tree-view text output
tfui plan -project ./infra -ci

# JSON: terraform's own plan document
tfui plan -project ./infra -json

# Targeted: plan only specific resources
tfui plan -project ./infra -target aws_instance.web -target aws_s3_bucket.old

# Replace: plan to replace one resource
tfui plan -project ./infra -replace aws_instance.web

# With chdir
tfui plan -project ./infra -chdir modules/networking
```

### Output Examples

**Headless:**

```text
+ aws_instance.web
~ aws_security_group.main
~ aws_iam_role.app (phantom)
- aws_s3_bucket.old
-/+ aws_db_instance.primary
~. aws_sqs_queue.jobs
~ output.url

Plan: 2 to add, 2 to change, 2 to destroy.
Risk: critical
```

`(phantom)` after an address marks an update whose values differ only in [null against an absent field](phantom.md#what-counts-as-phantom). A script that reads the addresses must [strip that mark](phantom.md#on-the-command-line).

The `Plan:` line has [Terraform's own counts](../reference/cli-io-contract.md#plan-tree-view). The `Risk:` line shows the highest risk among the changes and is left out when no change carries risk.

**`-json`:** the output is terraform's own `terraform show -json` document, passed through unchanged, **sensitive values included**. Risk and phantom analysis are not in it.

In the TUI, `tfui plan -json` lists the same changes as `tfui plan`, without a risk assessment, and prints the document when you quit. It applies nothing: `a` and `A` say `Nothing applied: plan -json only prints the plan`.

When tfui cannot read the document of a plan that terraform made, it still prints the document, reports the error on stderr and exits `1`.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes). A [loaded plan that failed](#a-loaded-plan-that-failed) exits `1`. Otherwise Plan exits `2` when the plan has changes.

## Related

- [Apply](apply.md) — execute the planned changes
- [Risk Analysis](risk.md) — risk breakdown by severity
- [Blast Radius](blastradius.md) — module-grouped impact view
