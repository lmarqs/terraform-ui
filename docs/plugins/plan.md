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
| Plan to destroy | `p` → `c` → `d` | `tfui plan -destroy` |
| Plan to update only the state | `p` → `c` → `r` | `tfui plan -refresh-only` |
| Plan to replace a resource | — | `tfui plan -replace X` |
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
| `A` | Apply at once, with no confirmation unless it is a destroy plan ([what `a` and `A` do](#what-a-and-a-do)) | List |
| `c` | Choose the [plan mode](#destroy-and-refresh-only-plans), normal, destroy or refresh-only, and plan again | Plan finished, failed or cancelled; not with `-plan` or `-json` |
| `t` | Taint → opens Taint | List |
| `T` | Untaint → opens Untaint | List |
| `e` | Edit in $EDITOR | List & detail |
| `!` | Batch action palette (taint, untaint; also apply and, except for a destroy plan, auto-apply when the plan has changes, with a title that says what an apply covers). Exception: [A plan loaded with `-plan`](#a-plan-loaded-with--plan) | List, also of a failed plan, but not while a plan runs (when pins > 0) |
| `x` | Reveal the next [sensitive value](#sensitive-values), or hide the last one | Detail of a change with sensitive attributes |
| `l` | Show the terraform log | After a plan ran |
| `Ctrl+r` | Re-run plan (refresh). With `-plan <file>` it reads the file again and shows a read or parse error in place; with `-plan -` there is no `^r`, because the stdin snapshot cannot be read again | Plan finished or failed |
| `u` | Force-unlock | Locked error |
| `Ctrl+C` | Cancel terraform; press it again to be asked whether to quit | Running log |
| `Esc` | Close details or a finished log; from the list, go Home, or quit a standalone `tfui plan`; does nothing [while terraform plans](../reference/keys.md#leave-a-view-while-it-works) | List, detail & finished log |
| `q` | Close details or the log, where a running plan goes on; from the list, go Home, or quit a standalone `tfui plan`, which tfui [refuses](../reference/keys.md#a-view-started-as-a-command) while the plan runs | Always |

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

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

- **JSON in a string**, such as a policy, is indented first, so the diff shows the keys that changed. When only its formatting changed, the old and the new value show whole.
- **A final newline** shows as an empty last line, except in indented JSON, where the diff leaves it out.
- **Characters that do not print** show escaped, such as `\x1b`; in changed lines a tab shows as 4 spaces.

The [Risk](risk.md) details show the same diffs, where sensitive values always stay hidden.

### Sensitive values

An attribute that terraform marks sensitive shows as `(sensitive)`. In the details, `x` reveals the first one and scrolls to it. Each further press hides that one and reveals the next; after the last, `x` hides it.

A revealed value is hidden again when you close the details or another view opens, also one on top such as Risk.

While tfui records, with `-record` or `-macro`, values stay hidden, because the frames go to disk. `x` then only says `Values stay hidden while tfui records`.

### What `a` and `A` do

Both apply the whole saved plan: `a` opens [Apply's confirmation](apply.md#confirmation), and `A` applies without one, except that a [destroy plan](#destroy-and-refresh-only-plans) always asks. They apply only a plan you can see, so the first press does something else when:

- **Changes are hidden** by a filter, the pinned-only view or a collapsed group. The first press shows every change and applies nothing; press again to go on.
- **The plan is stale.** The first press [plans again](#applying-a-stale-plan) and applies nothing; press again on the new plan.
- **The plan came from `-plan`.** It [cannot be applied](#a-plan-loaded-with--plan).

If the plan goes stale after `a` or `A` but before Apply starts, Apply does not start and Plan shows the stale plan.

### Applying a stale plan

A plan is stale after:

- you change the pins
- something invalidates it, such as an apply, even a failed or cancelled one
- a replan fails or is cancelled

An invalidated plan shows no risk until Plan runs again; a pin change keeps a risk already shown. When a plan finishes, tfui unpins the resources it does not change, unless the [plan failed](#a-loaded-plan-that-failed). The unpin leaves the plan current, with its risk, and so does going Home and coming back.

On a stale plan, `a` and `A` plan again, and the list shows the result with this line under its summary:

```text
Nothing applied yet: review this plan, then press a or A again.
```

The line goes away once you press `a` or `A` again, when the plan goes stale and when Plan runs again. A replan with nothing to change shows only its verdict, and a failed one its error. If you leave Plan before the replan ends, nothing opens when it does.

In a macro or dry run, a plan loaded with `-plan` can come back unchanged.

### A plan loaded with `-plan`

A plan loaded with `-plan` is JSON, so there is no plan file for terraform to apply. `a` and `A` change nothing and say `Nothing applied: a JSON plan cannot be applied`. The actions bar leaves both out, and the `!` palette of a plan with changes shows the reason instead of them.

To apply, run `tfui` without `-plan`. In a session that has a loaded plan, picking a directory in the Chdir screen also makes terraform plan there, and that plan can be applied. A macro or a dry run runs no terraform, so it records the apply of a loaded plan, unless that [plan failed](#a-loaded-plan-that-failed).

### A loaded plan that failed

When terraform hits an error while it plans, such as a failed precondition, it can still write the `-out` file. The JSON of that file has the changes terraform had worked out and `"errored": true`. Loaded with `-plan`, such a plan shows those changes under this line:

```text
Plan failed: terraform hit an error, so changes may be missing.
```

With no changes to show, the line takes the place of the up-to-date message. Each change keeps its risk badge, but the plan gets no overall risk, because a missing change could be riskier.

`a` and `A` say `Nothing applied: terraform cannot apply a plan that failed`, because terraform refuses to apply such a plan. The actions bar leaves both out, and the `!` palette of a plan with changes shows the reason instead of them.

Such a plan unpins nothing, because it may only have left a pinned resource out.

On the command line, `tfui plan` writes the tree view without its `Risk:` line, or the `-json` document as for any loaded plan, writes the line above to stderr and exits `1`.

A plan that terraform makes for tfui and that fails shows terraform's error instead.

### Targeted plans

A replan keeps [the command's flags](../reference/cli-reference.md#tfui-plan).

A plan that ran with targets (pins or `-target`) and has changes shows `[targeted]` after its summary, also when tfui has since unpinned those targets. With nothing to change it says "No changes to the targeted resources. Other resources may have changes." instead; a normal plan without targets says the infrastructure is up to date.

A plan loaded with `-plan` ignores those targets, but the plan command that a macro or a dry run records has them, so its apply covers no more than you asked for. The loaded plan shows `[targeted]` or the targeted message only when its JSON has `"complete": false`, as a plan made with `-target` does, and no `"errored": true`: a [plan that failed](#a-loaded-plan-that-failed) is incomplete too. A plan written by Terraform before 1.8 has no such field and shows neither.

Terraform also plans the dependencies of a target, and `a` and `A` apply the whole plan. So when a finished plan unpins the resources it does not change, Plan leaves the pinned-only view and shows every change.

### Destroy and refresh-only plans

A destroy plan destroys every resource, or the pins and `-target` addresses together with every resource that depends on them. A refresh-only plan only updates the state. Ask for one in either way:

- **In Plan,** press `c`, then `d` for destroy, `r` for refresh-only or `n` for normal. Plan runs again at once and applies nothing. Above the choices, the box says what the next plan covers: every resource, or how many targets, with a reminder that a destroy also takes what depends on them. `Esc` or `q` closes it and changes nothing.
- **On the command line,** run `tfui plan -destroy` or `tfui plan -refresh-only`.

Such a plan shows `[destroy]` or `[refresh-only]` after its summary, following `[targeted]`, and after its message when it has no changes. A destroy plan with nothing to destroy says "No changes. No objects need to be destroyed." The log and the message of a running plan name the mode too, and a failed, cancelled or locked run shows it above the error, also following `[targeted]`. The label is that of the plan on the screen, which `a` and `A` apply, and [Apply's confirmation](apply.md#confirmation) repeats it.

`A` opens the confirmation for a destroy plan, as `a` does, so the actions bar and the `!` palette do not offer `auto-apply` there. Leaving the confirmation keeps the plan.

A plan loaded with `-plan` ignores the flags, shows no such label and has no `c`. With `-macro`, `tfui plan` [refuses it together with those flags](../reference/cli-reference.md#tfui-plan).

The label comes from tfui's own flags and `c`. So tfui refuses to plan, and to apply without a saved plan, while the environment variable `TF_CLI_ARGS` or the one of that command (`TF_CLI_ARGS_plan`, `TF_CLI_ARGS_apply`) holds `-destroy` or `-refresh-only`, and names the variable. With `TF_CLI_ARGS`, a live run does not start at all. A macro or a dry run then prints no command and exits 1. `-target` and `-replace` in those variables take effect, and the plan lists what they change. tfui does not name them: the box of `c` does not count such a target, and `[targeted]` shows only with Terraform 1.8 or later, which marks the plan as incomplete.

[Risk](risk.md), [Blast Radius](blastradius.md) and [Phantom Changes](phantom.md) show the plan on the screen, whatever its mode. A plan that they make themselves is a normal one.

### How long a mode lasts

- **A mode chosen with `c`** goes over the flags. It holds for `Ctrl+r`, for a retry after a failed, cancelled or locked run, and after a pin change. It ends when something invalidates the plan, such as an apply, a taint or a force-unlock; the next plan is then in the mode of the flags, or a normal one. A plan still on the screen keeps its label.
- **A destroy chosen with `c`** also ends when you unpin its last target and no `-target` is left, so `Ctrl+r` never widens it to every resource. To destroy everything, press `c` and `d` again: the box then says `covers every resource`.
- **`-destroy`, `-refresh-only`, `-refresh` and `-replace`** last for every plan of the session. That includes the plans after an apply: with `-replace`, the next plan replaces the resource again. To plan without them, quit and run `tfui plan`.
- **Switching** to another member or workspace ends both.

With `c`, an explicit `-refresh` still holds for `n` and `d`, and `-replace` for all three. Terraform refuses `-replace` in a destroy or refresh-only plan, and Plan shows its error.

### Destroy after tfui unpinned the resources

When a finished plan changes none of the pinned resources, tfui unpins them all. A destroy or refresh-only plan after that still covers those resources, not every one, and shows `[targeted]`. A normal plan covers everything, and the box of `c` tells the two apart.

`Ctrl+u`, a new pin, an apply or a switch to another member or workspace ends this. The next destroy plan you ask for covers the pins there are then, or every resource without one. After `Ctrl+u`, `Ctrl+r` [no longer plans a destroy chosen with `c`](#how-long-a-mode-lasts), but it does with `-destroy`. When tfui leaves some of the pins, only those count.

### What a refresh-only plan records

A refresh-only plan lists the objects that changed outside Terraform, each as the marker of its action and its address, with no value:

```text
Changed outside Terraform:
  - local_file.a

Plan: 1 changed outside Terraform [refresh-only]
```

`-` marks an object that no longer exists, and `~.` one that a `moved` block gave this address. Applying the plan with `a` or `A` updates the state to match and changes no object. So these rows carry no risk, and Apply's confirmation counts them but does not name them under `Destroys or replaces:`.

The rows come first, before the outputs that change. The cursor reaches them, but they cannot be pinned, tainted, untainted, edited or inspected. A resource you had pinned stays pinned when the plan lists it here.

Without such an object and without a change to an output, the plan says "No changes outside Terraform.", or "No changes outside Terraform to the targeted resources. Other resources may have changed." when it is targeted.

When a `moved` block is the only difference, terraform has nothing to apply, and the plan says the same.

A refresh-only plan loaded with `-plan` lists the same rows. When it has none, tfui cannot tell its mode and shows the message of a normal plan.

A normal plan does not list what changed outside Terraform. The exception is one loaded with `-plan` that covers no resource, and that changes only outputs or whose JSON has no `applyable` field: it looks like a refresh-only plan, so tfui shows it as one.

### Pins without an instance key

A pin that names a resource without its instance key (`aws_instance.web`) selects every instance of it, and stays while any of them changes:

- Those instances show as pinned, and `Ctrl+p` lists them.
- `Space` on any of them drops the pin for all of them.
- Taint and untaint from the `!` palette act on the ones the plan changes.

### Batch taint and untaint

The `!` palette asks about every pinned resource at once. The question lists each address in place of the view, those that no change matches last, and the movement keys scroll it. It does so too while a filter or a collapsed module hides some, or after a failed or cancelled plan.

When the pins change, as when a finished plan unpins a resource, the palette and its question close and change nothing. Open the palette again to act on the pins that are left. The [rules for questions](../reference/keys.md#answer-a-question) also say what happens when one does not fit the terminal.

### Forgets, moves, imports and outputs

`a` and `A` apply the whole saved plan, so the list also shows what it does besides creating, updating, deleting and replacing resources:

| Marker | Change | The row says |
|--------|--------|--------------|
| `.` | Forget: the object stays and is not destroyed | `(will no longer be managed by Terraform)` |
| `~.` | Move to another address | `(moved from <address>)` |
| `+.` | Import into the state | `(imported from <id>)` |

The text comes after the risk and `(phantom)` markers, so a narrow terminal cuts it first; the details have the whole address or ID.

A change that also moves or imports keeps its own action and marker and counts once, under that action; its row and details still name the old address or the import ID. So an update that imports is not in the `to import` count, although Terraform's own summary counts it there too. A resource that is both moved and imported, with no other change, is a move.

Outputs and provider actions follow the resource rows:

- **Outputs that change** come after `Changes to Outputs:`, each as the marker of its action and its name, with no value.
- **Provider actions that applying invokes** come last, after `Actions to invoke:`, each as its address and, in parentheses, the event and resource that invoke it, as in `action.local_command.hello (AfterCreate of terraform_data.a)`. One asked for with `-invoke` has no parentheses, and no row shows a value of the action's configuration.

The cursor reaches these rows, but they cannot be pinned, tainted, untainted, edited or inspected. A filter or the pinned-only view never leaves one out: when no resource matches, they follow `No matching changes.`, and the summary still counts them. While the cursor is on one of them or on a module row of the tree view, the actions bar leaves out `edit`, `taint` and `untaint`.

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

A filter narrows the list, not the apply: `a` and `A` first drop a filter that hides changes and expand a collapsed group, as [described above](#what-a-and-a-do).

### In a short terminal

The list gives up its rows first, down to the cursor's row, then the summary its end; the actions bar stays.

While Plan asks you to review a new plan, the order after the list is the risk, the actions bar, the summary and last the `Nothing applied yet` line, from its start where it wraps. The filter line and the row under the cursor stay.

On a [loaded plan that failed](#a-loaded-plan-that-failed), the `Plan failed` line stands above the list and outlasts every other row. Where the whole line would leave the list no row, it is cut to one row.

## Moving between screens

```text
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

# Destroy: plan to destroy everything
tfui plan -project ./infra -destroy

# Refresh-only: plan to update the state, not the infrastructure
tfui plan -project ./infra -refresh-only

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

Plan: 1 to add, 3 to change, 1 to destroy.
Risk: critical
```

`(phantom)` after an address marks an update whose values are [equal after normalization](phantom.md#what-counts-as-phantom). Normalization ignores the order of a list, which can matter, as in the arguments of a command. A script that reads the addresses must [strip that mark](phantom.md#on-the-command-line).

Replacements count under "change". The `Risk:` line shows the highest risk among the changes and is left out when no change carries risk.

A [refresh-only plan](#what-a-refresh-only-plan-records) lists what changed outside Terraform instead:

```text
Changed outside Terraform:
- local_file.a

Refresh only: 1 object changed outside Terraform.
```

**`-json`:** the output is terraform's own `terraform show -json` document, passed through unchanged. Risk and phantom analysis are not in it.

In the TUI, `tfui plan -json` lists the same changes as `tfui plan`, without a risk assessment, and prints the document when you quit. It applies nothing: `a` and `A` say `Nothing applied: plan -json only prints the plan`, the actions bar leaves both out, and the `!` palette of a plan with changes shows the reason instead of them. With `-plan`, the reason is that of [a loaded plan](#a-plan-loaded-with--plan).

When tfui cannot read the document of a plan that terraform made, it still prints the document, reports the error on stderr and exits `1`.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes). A [loaded plan that failed](#a-loaded-plan-that-failed) exits `1`. Otherwise Plan exits `2` when the plan has changes; objects that a refresh-only plan records count, and so do forgets, output changes, action invocations, and moves and imports with no other change, although the tree view on stdout does not list those.

## Related

- [Apply](apply.md) — execute the planned changes
- [Risk Analysis](risk.md) — risk breakdown by severity
- [Blast Radius](blastradius.md) — module-grouped impact view
