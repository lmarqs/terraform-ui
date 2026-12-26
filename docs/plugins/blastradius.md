---
layout: default
parent: Plugin Catalog — All Terraform UI Features
title: "Terraform Blast Radius by Module"
id: blastradius
key: B
seo:
  description: "Group Terraform plan changes by module and rank each module by impact score, from its number of changes, their risk levels and any destructive operations."
description: "Describes how the Blast Radius plugin groups changes by module and scores their impact."
audience: "Users who have run a plan and want to see which modules it touches most, and contributors changing blast radius"
category: analysis
default_enabled: true
---

# Blast Radius

## Overview

The Blast Radius plugin groups plan changes by terraform module and calculates an impact score for each group. Impact is derived from the number of changes, risk levels, and whether destructive operations are involved. Modules are sorted highest-impact first, giving you a quick overview of which parts of your infrastructure are most affected.

## Screenshot

![Blast Radius]({{ site.baseurl }}/assets/demo/blastradius.gif)

## Impact score

| Score | Criteria |
|-------|----------|
| **critical** | Any change with critical risk |
| **high** | Any change with high risk, or 3+ changes in the module with at least one delete or replace |
| **moderate** | 3+ changes, or any change with medium risk |
| **minimal** | Fewer than 3 changes, none above low risk |

## Interactive (TUI)

Press `B` on Home or in any view the Home menu lists to open the Blast Radius view. `Esc` returns to the view it was opened from, which is as you left it, or to Home when it was opened from Home. It assesses the plan you reviewed; with no plan run in the session, it asks the host to run `terraform plan` first. The view shows:

1. **Summary line** -- the highest module impact, the number of modules affected and the total changes
2. **Module rows** -- one per module, each with its change count, impact badge and add/change/destroy/replace counts
3. **Expanded module** -- `Enter` lists the module's changes with their risk badges

When the assessment is unusable, the summary line reads `Blast radius unavailable: incomplete risk assessment`
followed by the error code in parentheses: the assessment's own code, else the code of the first failed change.
A hint from the host for that code, such as how to recover from `source_changed`, appears on the line below.
`Ctrl+r` requests the assessment again.

### Keybindings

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

### Flow

```
Home or a view ──B──→ Blast Radius (loading) ──→ Blast Radius (list)
                            │                         │
                            │                         ├── Enter/i → Expand module changes
                            │                         ├── Esc → back to where B was pressed
                            │                         └── q → Home
                            ├── Esc → back (cancels the request)
                            │
                            └──→ Blast Radius (error: cancelled, unusable assessment,
                                 or, with no plan run, "plan unavailable: ..." for a
                                 terraform error or a policy failure with its hint)
                                    ├── Ctrl+r → Blast Radius (loading)   (request again)
                                    └── Esc → back
```

While the host runs `terraform plan` for a cold open, `Esc` cancels the request and leaves the view; `q` goes Home without cancelling it, as in Risk. A result that arrives after `Esc` is ignored, so the next `B` plans again.

A plan that completes while Blast Radius loads replaces its request with one for the completed plan, even when that plan also unpins addresses it no longer changes.

## Command Line (CLI)

Blast Radius is an analysis view within the TUI. It has no CLI command of its own.

terraform's `-json` document carries a `module_address` on each resource change inside a module; root-module changes have none. Group by it to rebuild the view:

```bash
tfui plan -project ./infra -json
```

## Equivalence

| Goal | CLI | TUI |
|------|-----|-----|
| See module-level impact | `tfui plan -json` (group by `module_address`) | Press `B` |
| Drill into module changes | `tfui plan -json \| jq` | `B` → expand module |

## Related

- [Plan](plan.md) -- flat list of all changes
- [Risk Analysis](risk.md) -- changes grouped by risk level
- [Phantom Changes](phantom.md) -- phantom changes flagged in module view
