---
layout: default
parent: Features
title: "Browse Terraform Outputs and Their JSON"
id: output
key: o
category: navigation
default_enabled: true
seo:
  description: "View the terraform output values of the current workspace in a list filterable by name, with sensitive values hidden."
description: "Describes how Outputs shows the output values of the current workspace."
audience: "Users who need an output value of the current workspace, such as an endpoint or ID, without leaving tfui"
---

# Outputs

Read every output value of the current workspace in one list. Filter it by name; sensitive values stay hidden.

![Outputs]({{ site.baseurl }}/assets/demo/output.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| List all outputs | Press `o` | `tfui output -ci` |
| Get output as JSON | — | `tfui output -json` |
| Find one output | `o` → `/` name | <code>tfui output -json &#124; jq '.&lt;name&gt;'</code> |

## In tfui

Press `o` on Home.

Values come from `terraform output -json`.

### How values show

- A string shows bare, without quotes.
- A list, map or object shows as compact JSON with sorted keys, on one line unless you turn on wrapping (`Ctrl+w`).
- Null shows as `null`.
- A number keeps every digit terraform gives.
- A multi-line string takes one row per line.
- A sensitive value shows as `(sensitive)`.
- A type shows as one word, such as `object`, without its fields.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `/` | Filter outputs by name | List |
| `←` / `→` | Scroll the list horizontally when wrapping is off | List |
| `Ctrl+w` | Toggle wrapping | List |
| `Ctrl+r` | Refresh outputs | Outputs loaded or failed |
| `Esc` | Close filter; otherwise back to Home | Filter / List |
| `q` | Back to Home; quits a standalone `tfui output` | Any, except an open filter |

Inside a selected value taller than the view, moving by one or by a page scrolls the value first.

## On the command line

```bash
tfui output -project ./infra
tfui output -project ./infra -json
tfui output -project ./infra -ci
```

`tfui output -ci` prints one `name = value` entry per output, with values as [in tfui](#how-values-show). A string
keeps its own bytes, line breaks included; on screen its other control characters show as symbols, such as `␛`.

`tfui output -json` prints terraform's own JSON, which **includes sensitive values**.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [State Browser](state.md) — browse resources vs output values
- [Workspaces](workspace.md) — switch workspace to see different outputs
