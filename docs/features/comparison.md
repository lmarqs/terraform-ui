---
layout: default
title: "Terraform TUI Comparison: tfui, TFTUI and Terraprism"
parent: Features — Terraform Plan Analysis Tools
nav_order: 5
seo:
  description: "Compare terminal UIs for Terraform: what tfui, TFTUI and Terraprism each do for plan review, state, risk and automation, and when to choose each."
description: "Compares tfui with TFTUI and Terraprism, and says which reader each one suits."
audience: "Users choosing a terminal UI for Terraform"
---

# Compare Terraform TUIs

Three terminal UIs cover most of the same ground, each from a different starting point:

- Choose **tfui** to review plans by risk, apply only the changes you picked, or give CI and coding agents a short
  plan output.
- Choose **[TFTUI](https://github.com/idoavrah/terraform-tui)** when your day starts from the state: browsing it,
  searching it and reading resources. It is the most widely used of the three.
- Choose **[Terraprism](https://github.com/CaptShanks/terraprism)** when you want every plan and apply kept in a
  searchable history, or a viewer you can pipe a plan into. tfui keeps no plan history.

## Side by side

The TFTUI and Terraprism columns come from each project's README and license on 2026-12-24. "Not documented" means
the README does not mention it.

| | tfui | TFTUI | Terraprism |
|---|---|---|---|
| Main focus | Plan review and targeted apply | State browsing | Plan viewing |
| Plan review | [Tree by module, with attribute diffs](../plugins/plan.md) | Colored, searchable plan | Collapsible resources, filter by action, sort and search |
| Risk level per change | [Yes, with custom policies](risk-analysis.md) | Not documented | Not documented |
| No-op diffs marked | [Yes](phantom-changes.md) | Not documented | Not documented |
| Targeted apply | [Pin resources in the plan](../plugins/apply.md#targeting) | Targeted plans from selected resources | Pass `-target` on the command line |
| State operations | [Remove, move, taint, untaint](../plugins/state.md) | Remove, taint, untaint | Remove, move, taint, untaint |
| Plan history | No | Not documented | Yes |
| Without the UI | [Headless text and JSON](../reference/cli-io-contract.md) | Not documented | Prints a colored plan with `-p` |
| OpenTofu | [Yes](../guides/configuration.md) | Yes | Yes |
| Needs besides Terraform | Nothing, one binary | Python 3.10 or newer | Nothing, one binary |
| License | MIT | Apache 2.0 | AGPL 3.0 |

## Another project named tfui

[SayYoungMan/tfui](https://github.com/SayYoungMan/tfui) is a separate project that also installs a command named
`tfui`. This site documents `lmarqs/terraform-ui`. With both installed, the one that comes first on your `PATH` runs;
`tfui version` shows which it is.

## Try tfui

[Install tfui](../guides/getting-started.md), then follow [Review a large plan](../guides/review-large-plan.md).
