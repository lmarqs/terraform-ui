---
layout: default
parent: Features
title: "Terraform Phantom Changes: Spot No-Op Diffs"
id: phantom
key: P
seo:
  description: "Find Terraform plan updates whose values differ only in list order or in null against absent fields, and see the reason for each one."
description: "Describes how Phantom Changes detects and explains updates whose values are equal after normalization."
audience: "Users reviewing a plan full of diffs that look the same on both sides"
category: analysis
default_enabled: true
---

# Phantom Changes

Find the updates whose old and new values are equal once tfui ignores the order of lists and treats null and absent alike, with the reason for each.

Order can matter, as in a command's arguments, so read the diff before you leave one out ([issue #264](https://github.com/lmarqs/terraform-ui/issues/264)).

![Phantom Changes]({{ site.baseurl }}/assets/demo/phantom.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Identify phantom changes | Press `P`, or look for the `(phantom)` mark in Plan | `(phantom)` mark in the text output of `tfui plan` |
| See phantom explanations | `P` → expand change | — |

## In tfui

Press `P` (uppercase) on Home or in any view the Home menu lists to open the Phantom Changes view. `Esc` returns to the
view it was opened from, which is as you left it, or to Home when it was opened from Home.
The screen fills as soon as a plan exists:

- After a plan ran in this session (`:plan`), the view lists that plan's phantom changes at once.
- With no plan in this session, opening the view asks tfui to run `terraform plan` for the active chdir and
  workspace, with the targets `:plan` would use, and shows `Loading plan...` with the elapsed time until it ends.
  With `-plan`, the plan is served from the loaded file instead of running terraform.
- `Esc` while it loads cancels the request. A plan that ends after `Esc` is ignored, so the next `P` plans again.
- If that plan cannot be produced, the view shows `plan unavailable` with terraform's error. `Ctrl+r` retries, and
  `Esc` leaves the view.
- On a plan loaded with `-plan` that failed, the view starts with `Plan failed: terraform hit an error, so changes may be missing.`, and its counts cover only the changes in that plan.
- The plan needs no risk policy: a [risk](risk.md) policy that fails to load leaves the view's plan untouched.
- A change of chdir, workspace or pins drops the plan, and the view returns to its empty state until the next plan
  or the next opening with `P`.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `Enter` / `i` | Expand/collapse phantom details | List |
| `←` / `→` | Scroll the list horizontally when wrapping is off | List |
| `Ctrl+w` | Toggle wrapping | List |
| `Ctrl+r` | Ask for the plan again | Plan unavailable |
| `Esc` | Back to the view it was opened from, or Home, cancelling a running plan | Always |
| `q` | Back to Home | Always |

## What counts as phantom

A phantom change is an `update` action whose before and after values are equal after normalization. Two causes are
detected:

- **Null vs absent** — a field inside an object attribute set to `null` on one side and missing on the other
- **Array ordering** — tags or list attributes serialized in different orders

tfui normalizes both sides of each changed attribute before comparing:

1. Strip null values — treats an object field set to `null` as equivalent to a missing one
2. Sort arrays — compares arrays by content regardless of order
3. Recursive normalization — applies both steps to nested objects and arrays
4. Equality — compares the normalized values

If every changed attribute is equal after normalization, the change is marked as phantom. Deletes, creates and
replaces are never phantom, and neither is an update with no attribute diff.

The rules are fixed.

## Where phantoms show

- In the [Plan](plan.md) review, a phantom change is marked `(phantom)` in faint italic text, and its
  inspect view says `Phantom:  yes (no real change detected)`.
- In the text output of `tfui plan`, `(phantom)` follows the address.
- In the [Risk](risk.md) view, a phantom change keeps the risk level of its action and resource type.
- In the [Blast Radius](blastradius.md) view, a phantom change is marked `(phantom)` in its module.
- This screen lists only the phantom changes, each with its explanation.

## Moving between screens

```
Home or a view ──P──→ Phantom Changes (loading) ──→ Phantom Changes (list)
                            │                         │
                            │                         ├── Enter/i → Expand phantom details
                            │                         ├── Esc → back to where P was pressed
                            │                         └── q → Home
                            ├── Esc → back (cancels the plan)
                            └── plan unavailable → Ctrl+r retries, Esc → back
```

## On the command line

Phantom Changes has no command. The text output of `tfui plan` marks each phantom change after its address:

```text
~ aws_iam_role.app
~ aws_s3_bucket.logs (phantom)

Plan: 0 to add, 2 to change, 0 to destroy.
```

A phantom change still counts in the summary, the risk and the exit code. `tfui plan -json` prints terraform's own
document, without the mark. The explanation of each phantom change is only in the TUI.

A script that reads addresses from the text output strips only a trailing ` (phantom)`, because the key in an address
can hold spaces, or it reads them from `tfui plan -json`.

## Related

- [Plan](plan.md) — see all changes including phantoms
- [Risk Analysis](risk.md) — a phantom keeps the level of its action and type
- [Blast Radius](blastradius.md) — changes grouped by module
