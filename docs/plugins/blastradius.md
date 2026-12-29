---
layout: default
title: "Terraform Blast Radius by Module"
key: B
seo:
  description: "Group Terraform plan changes by module and rank each module by impact score, from its number of changes, their risk levels and any destructive operations."
description: "Describes how Blast Radius groups a plan's changes by module and scores each module."
audience: "Reviewers of a plan who want to know which modules it hits, and how hard"
category: analysis
default_enabled: true
---

# Blast Radius

See which modules a plan touches, highest impact first, so that one you did not expect to change stands out.

![Blast Radius]({{ site.baseurl }}/assets/demo/blastradius.gif)

## In tfui

Press `B` on Home or over [another view](../reference/keys.md#risk-phantom-changes-and-blast-radius). Blast Radius uses
the plan you reviewed; without one, it runs `terraform plan`.

Each row is a module with its number of changes, its score and what the plan does in it, such as `+2 ~1`. Resources
outside any module are under `root`.

| Key | What it does |
|-----|--------------|
| `Enter` | Lists the module's changes, each with its [risk level](risk.md#how-a-level-is-decided) and the reason |
| `Ctrl+r` | Tries again after an error |

The [keys that work in every view](../reference/keys.md) work here too.

## How a module gets its score

The first row that fits decides:

| Score | The module has |
|-------|----------|
| critical | A change with critical risk |
| high | A change with high risk, or at least 3 changes of which one deletes or replaces |
| moderate | A change with medium risk, or at least 3 changes |
| minimal | Anything less |

A module with a change that got no risk level shows `[unavailable]` instead of a score, and comes first.

## On the command line

Blast Radius has no command. To count the changes of each module in a script, use the plan's JSON:

```bash
tfui plan -ci -json |
  jq -r '.resource_changes[] | select(.change.actions != ["no-op"]) | .module_address // "root"' |
  sort | uniq -c
```
