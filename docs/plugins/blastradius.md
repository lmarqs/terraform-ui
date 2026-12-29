---
layout: default
parent: Features
title: "Terraform Blast Radius by Module"
id: blastradius
key: B
seo:
  description: "Group Terraform plan changes by module and rank each module by impact score, from its number of changes, their risk levels and any destructive operations."
description: "Describes how Blast Radius groups changes by module and scores their impact."
audience: "Users who have run a plan and want to see which modules it touches most, and contributors changing blast radius"
category: analysis
default_enabled: true
---

# Blast Radius

See which modules a plan touches, highest impact first, with a score for each module.

![Blast Radius]({{ site.baseurl }}/assets/demo/blastradius.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| See module-level impact | Press `B` | `tfui plan -json` (group by `module_address`) |
| Drill into module changes | `B` → expand module | <code>tfui plan -json &#124; jq</code> |

## In tfui

Press `B` on Home or in any view the Home menu lists to open the Blast Radius view. `Esc` returns to the view it was opened from, which is as you left it, or to Home when it was opened from Home. It assesses the plan you reviewed; with no plan run in the session, tfui runs `terraform plan` first. The view shows:

1. **Summary line** — the highest module impact, the number of modules affected and the total changes
2. **Module rows** — one per module, each with its change count, impact badge and add/change/destroy/replace counts
3. **Expanded module** — `Enter` lists the module's changes with their risk badges

When the risk assessment cannot be used, the summary line reads `Blast radius unavailable: incomplete risk assessment`
followed by the [error code](../reference/risk-policy-contract.md#error-codes) in parentheses. A module with a change that
got no level shows `[unavailable]` in place of its score and comes first; the others keep their scores. `Ctrl+r` requests
the assessment again.

On a plan loaded with `-plan` that failed, the view starts with `Plan failed: terraform hit an error, so changes may be missing.` and gives no impact, neither the highest nor a module's. Each module shows `[unavailable]` in place of its score, because it may have more changes than the plan holds, and the modules are in address order.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `Enter` / `i` | Expand/collapse module changes | List |
| `←` / `→` | Scroll the list horizontally when wrapping is off | List |
| `Ctrl+w` | Toggle wrapping | List |
| `Ctrl+r` | Request the assessment again for the same plan, or plan again when none was retained | Cancelled, unusable or failed assessment |
| `Esc` | Back to the view it was opened from, or Home | Always |
| `q` | Back to Home | Always |

## Impact score

| Score | Criteria |
|-------|----------|
| **critical** | Any change with critical risk |
| **high** | Any change with high risk, or 3+ changes in the module with at least one delete or replace |
| **moderate** | 3+ changes, or any change with medium risk |
| **minimal** | Fewer than 3 changes, none above low risk |

Risk levels come from [Risk](risk.md#how-a-level-is-decided). Modules with the highest score come first.

### Which module a change belongs to

tfui extracts module paths from resource addresses:

| Address | Module |
|---------|--------|
| `aws_instance.web` | `root` |
| `module.vpc.aws_subnet.private` | `module.vpc` |
| `module.vpc.module.subnets.aws_subnet.a` | `module.vpc.module.subnets` |

## Moving between screens

```
Home or a view ──B──→ Blast Radius (loading) ──→ Blast Radius (list)
                            │                         │
                            │                         ├── Enter/i → Expand module changes
                            │                         ├── Esc → back to where B was pressed
                            │                         └── q → Home
                            ├── Esc → back (cancels the request)
                            │
                            └──→ Blast Radius (error: cancelled, unusable assessment,
                                 or, with no plan run or loaded, "plan unavailable: ..." for a
                                 terraform error or a policy failure with its hint)
                                    ├── Ctrl+r → Blast Radius (loading)   (request again)
                                    └── Esc → back
```

While tfui runs `terraform plan` for this view, `Esc` cancels the request and leaves the view; `q` goes Home without cancelling it, as in Risk. A result that arrives after `Esc` is ignored, so the next `B` plans again.

A plan that completes while Blast Radius loads replaces its request with one for the completed plan, even when tfui then unpins addresses that plan does not change.

## On the command line

Blast Radius has no command.

terraform's `-json` document carries a `module_address` on each resource change inside a module; root-module changes have none. Group by it to rebuild the view:

```bash
tfui plan -project ./infra -json
```

## Related

- [Plan](plan.md) — every change, as a list or a tree
- [Risk Analysis](risk.md) — changes grouped by risk level
- [Phantom Changes](phantom.md) — updates whose values are equal after normalization, marked `(phantom)` here too
