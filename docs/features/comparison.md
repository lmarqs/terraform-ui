---
layout: default
title: "Terraform TUI Comparison: tfui, TFTUI and Terraprism"
parent: Features — Terraform Plan Analysis Tools
nav_order: 5
seo:
  description: "Compare terminal UIs for Terraform and OpenTofu: what lmarqs/terraform-ui, TFTUI, Terraprism and SayYoungMan/tfui do for state, plans, search and automation."
description: "Compares tfui with TFTUI, Terraprism and SayYoungMan/tfui, and says which reader each one suits."
audience: "Users choosing a terminal UI for Terraform"
---

# Compare Terraform TUIs

Four terminal UIs cover much of the same ground. On this page, **tfui** means `lmarqs/terraform-ui`, the tool this site
documents.

- Choose **tfui** to work on state, plans, applies and workspaces in one binary, with a risk level on every change and
  a short plan output for CI and coding agents.
- Choose **[TFTUI](https://github.com/idoavrah/terraform-tui)** when you want the most widely used of the four.
- Choose **[Terraprism](https://github.com/CaptShanks/terraprism)** when you want plans and applies kept in a
  searchable history. tfui keeps no plan history.
- Choose **[SayYoungMan/tfui](https://github.com/SayYoungMan/tfui)** when you work on Windows, or want to pick resources
  from a list and plan, apply or destroy only those.

## Side by side

The other projects' columns come from their READMEs and licenses on 2026-12-28, and for SayYoungMan/tfui also from its
source. "Not documented" means the README does not mention it.

| | tfui | TFTUI | Terraprism | SayYoungMan/tfui |
|---|---|---|---|---|
| Main focus | State, plans by risk, apply and workspaces | State browsing | Plan viewing | Actions on selected resources |
| State browsing | [Module tree with resource details](../plugins/state.md) | Module tree with resource details | Grouped by type, with resource details | Module tree with resource details |
| State operations | [Remove, move, import, taint, untaint](../plugins/state.md) | Remove, taint, untaint | Remove, move, taint, untaint | Taint, untaint |
| Search | [Fuzzy, in plans, state and outputs; in state also by attribute value](../plugins/state.md#find-a-resource-by-value) | Resource names and definitions, and plan text | Addresses and identifying values | Fuzzy, in resources |
| Plan review | [Tree by module, with attribute diffs, by line for long text and JSON](../plugins/plan.md) | Colored, searchable plan | Collapsible resources, filter by action, sort and search | Diff viewer |
| Opens a piped plan | [Yes, with `-plan -`](../reference/cli-reference.md) | Not documented | Yes | Not documented |
| Risk level per change | [Yes, with custom policies](risk-analysis.md) | Not documented | Not documented | Not documented |
| No-op diffs marked | [Yes, in the TUI and the text output](phantom-changes.md) | Not documented | Not documented | Not documented |
| Apply | [Full, or only pinned resources](../plugins/apply.md#targeting) | Full, or targeted plans from selected resources | Full, or `-target` on the command line | Full, or only selected resources |
| Destroy plan | [Yes, all, or pinned resources and what depends on them](../plugins/plan.md#destroy-and-refresh-only-plans) | Yes | Yes | Destroys selected resources, without a saved plan |
| Workspaces | [List, switch, create, delete](../plugins/workspace.md) | Switch | Passed through to terraform | Planned |
| Reveal sensitive values | [Yes, one attribute at a time](../plugins/state.md#sensitive-values) | Yes | Yes | Not documented |
| Plan history | No | Not documented | Yes | History viewer planned |
| Without the UI | [Headless text and JSON](../reference/cli-io-contract.md) | Not documented | Prints a colored plan with `-p` | Not documented |
| OpenTofu | [Yes](../guides/configuration.md) | Yes | Yes | Yes |
| Terragrunt | [Yes](../guides/configuration.md) | Yes | Not documented | Planned |
| Windows build | No | Runs on Python | Not documented | Yes |
| Needs besides Terraform | Nothing, one binary | Python 3.10 or newer | Nothing, one binary | Nothing, one binary |
| License | MIT | Apache 2.0 | AGPL 3.0 | MIT |

## Another project named tfui

[SayYoungMan/tfui](https://github.com/SayYoungMan/tfui) is a separate project that also installs a command named
`tfui`. This site documents `lmarqs/terraform-ui`. With both installed, the one that comes first on your `PATH` runs;
`tfui version` shows which it is.

## Try tfui

[Install tfui](../guides/getting-started.md), then follow [Review a large plan](../guides/review-large-plan.md).
