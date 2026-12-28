---
layout: default
parent: Features
title: "Terraform Import from a Terminal UI"
id: import
key: "—"
category: action
default_enabled: true
seo:
  description: "Import existing infrastructure into Terraform state from tfui. The Import screen mirrors terraform import and returns to where you started when done."
description: "Describes how Import brings existing infrastructure into state."
audience: "Users adopting a resource created outside terraform into state"
---

# Import

Bring infrastructure that already exists under terraform's control, like `terraform import`, with the address filled in from State.

![Import]({{ site.baseurl }}/assets/demo/import.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Import a resource | From state: `n` → `Enter` → type ID → `Enter` → `y` | `tfui import <address> <id>` |

## In tfui

Import has no key on Home. Press `n` in State to import with the address under the cursor filled in.

When it finishes or you cancel, `Esc` returns you to the screen you came from.

### Keys

| Key | Action | When |
|-----|--------|------|
| `Enter` | Submit the address, then the ID; an empty answer cancels | Prompt |
| `y` / `Y` | Confirm import | Confirming |
| `n` / `N` / `Esc` | Cancel | Confirming |
| `p` | Navigate to plan (not offered by standalone `tfui import`, which has no Plan) | Done |
| `Ctrl+r` | Retry | Error |
| `Esc` | Back to the screen you came from; does nothing [while terraform runs](../reference/keys.md#leave-a-view-while-it-works) | Idle, Done, Error |

## How it runs

```
Prompts → Confirming → Loading → Done/Error
```

1. tfui asks "Resource address:" (filled in when you came from State), then "Resource ID:".
2. It asks "Import \<id\> as \<address\>?" A question that does not fit the terminal [closes and changes nothing](../reference/keys.md#a-terminal-too-small-for-the-question).
3. On `y`, it runs `terraform import <address> <id>` with the var-files, variables and lock settings of [`tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting).
4. When it finishes, the plan is marked stale: Plan re-plans the next time you open it. `Esc` returns you to where you started; `p` opens Plan instead.

When the address came from the pins (State's `!` palette) and the pins change, the question closes and imports nothing. The prompts stay open, but if the resource is no longer pinned when you submit the ID, the question does not open.

## On the command line

```bash
tfui import <address> <id>
```

With a terminal attached, tfui asks for confirmation; a [headless run](../reference/cli-io-contract.md#mode-resolution) imports without asking.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [State Browser](state.md) — browse resources and import from context
- [Plan](plan.md) — see the effect of importing (resource now tracked)
