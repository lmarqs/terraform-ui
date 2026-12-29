---
layout: default
title: "Terraform TUI Comparison: tfui, TFTUI and Terraprism"
seo:
  description: "Compare terminal UIs for Terraform and OpenTofu: what lmarqs/terraform-ui, TFTUI, Terraprism and SayYoungMan/tfui do for state, plans, search and automation."
description: "Compares tfui with TFTUI, Terraprism and SayYoungMan/tfui, and says whom each one suits."
audience: "Users choosing a terminal UI for Terraform"
---

# Compare Terraform TUIs

Four terminal UIs cover much of the same ground. On this page, **tfui** means `lmarqs/terraform-ui`, the tool this site
documents.

- Choose **tfui** to work on state, plans, applies and workspaces in one tool, with a risk level on each change and
  short output for CI and coding agents.
- Choose **[TFTUI](https://github.com/idoavrah/terraform-tui)** to work mostly in the state, and to make destroy plans
  too.
- Choose **[Terraprism](https://github.com/CaptShanks/terraprism)** to find earlier plans and applies in a searchable
  history.
- Choose **[SayYoungMan/tfui](https://github.com/SayYoungMan/tfui)** to pick resources from a list and plan, apply or
  destroy only those.

## Side by side

The other columns come from each project's README, license and releases on 2026-12-29, and for SayYoungMan/tfui also from
its source. "Not documented" means that these do not mention it.

| | tfui | TFTUI | Terraprism | SayYoungMan/tfui |
|---|---|---|---|---|
| State browsing | [Module tree](../plugins/state.md) | Module tree | Grouped by type | Module tree |
| State operations | [Remove, move, import, taint, untaint](../plugins/state.md) | Remove, taint, untaint | Remove, move, taint, untaint | Taint, untaint |
| Search | Fuzzy, in plans, state and outputs; in state [also by attribute value](../plugins/state.md#find-a-resource-by-value) | Resource names and definitions, and plan text | Addresses and identifying values | Fuzzy, in resources |
| Plan review | [List or module tree, with attribute diffs](../plugins/plan.md) | Colored, searchable plan | Collapsible resources, filter by action, sort and search | Diff viewer |
| Risk level per change | [Yes, with custom policies](../plugins/risk.md) | Not documented | Not documented | Not documented |
| Marks updates that differ only in [null against absent fields](../plugins/phantom.md) | Yes | Not documented | Not documented | Not documented |
| Apply | [Full, or only pinned resources](../plugins/apply.md#targeting) | Full, or targeted plans from selected resources | Full, or `-target` on the command line | Full, or only selected resources |
| Destroy plan | No | Yes | Yes | Destroys selected resources, without a saved plan |
| Workspaces | [List, switch, create, delete](../plugins/workspace.md) | Switch | Passed through to terraform | Planned |
| Reveal sensitive values | [Yes](../plugins/state.md#sensitive-values) | Yes | Yes | Not documented |
| Plan history | No | Not documented | Yes | Planned |
| Without the UI | [Text and JSON](../reference/cli-io-contract.md) | Not documented | Prints a colored plan with `-p` | Not documented |
| OpenTofu | [Yes](../guides/configuration.md#the-terraform-binary) | Yes | Yes | Yes |
| Terragrunt | [Yes](../guides/configuration.md#the-terraform-binary) | Yes | Not documented | Planned |
| Windows | No | Runs on Python 3.10 or newer | Yes | Yes |
| License | MIT | Apache 2.0 | AGPL 3.0 | MIT |

SayYoungMan/tfui also installs a command named `tfui`. With both installed, the one that comes first on your `PATH` runs.

To try the tfui of this site, [install it](../guides/getting-started.md) and
[review a large plan](../guides/review-large-plan.md).
