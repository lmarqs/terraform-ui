---
layout: default
parent: Features
title: "Terraform Console Inside a Terminal UI"
id: console
key: "~"
category: operations
default_enabled: true
seo:
  description: "Evaluate Terraform expressions with terraform console inside tfui, against the current chdir, without leaving the application."
description: "Describes Console, which evaluates terraform console expressions inside the TUI."
audience: "Users who want to check an expression's value against their state without leaving tfui"
---

# Console

Evaluate a terraform expression against your real state and see the answer, or terraform's error, without leaving tfui.

![Console]({{ site.baseurl }}/assets/demo/console.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Evaluate an expression | `~` → type → `Enter` | `terraform console` |
| Run an earlier expression again | `↑` → `Enter` | — |
| Read a long result | `PgUp` / `PgDn` | — |

## In tfui

Press `~` from the home menu, type an expression and press `Enter`.

### Keys

| Key | Action | When |
|-----|--------|------|
| `Enter` | Evaluate expression | Input |
| `↑` / `↓` | Recall previous expressions | Input |
| `PgUp` / `PgDn` | Scroll the output by a page | Input or evaluating |
| `Ctrl+u` | Clear current input | Input |
| `Esc` | Back to home, cancelling a running evaluation | Input or evaluating |
| `q` | Back to home (when input empty) | Empty input |

## Details and limits

Each expression runs in its own `terraform console` call, with the configured terraform binary against the current chdir and with the var-files and variables of [`tfui.hcl`](../guides/configuration.md#which-commands-get-each-setting), so each `Enter` pays terraform's startup time. An invalid expression shows terraform's error, from its heading down.

A result longer than the screen shows its end. `PgUp` and `PgDn` scroll the whole history, the prompt stays on screen, and the next result scrolls into view. A tab shows as 4 spaces, and a control character as its symbol, such as `␛` for escape, so output cannot disturb the screen.

Leaving Console with `Esc`, or quitting tfui, cancels a running evaluation. tfui interrupts terraform and, if it has not stopped after 10 seconds, kills it. Pressing `Ctrl+C` again while tfui waits kills it at once. `terraform console` holds the state lock while it evaluates, so a killed one can leave a lock behind, in a remote backend too: later commands then report the lock and its ID, and [Force Unlock](forceunlock.md) removes it. Check first that nobody else holds it.

Under `-dry-run` and `-macro` no terraform runs: Console records `terraform console </dev/null`, with its var-file and variable flags but without the expression, and shows `Not evaluated: this session only records terraform commands.` in place of a result. The prompt says so too, as `not evaluated > `, or as `not run > ` or `off>` on a narrow screen, and the hint bar reads `Enter record`.

## On the command line

Console has no tfui command. Run `terraform console` directly.

## Related

- [State Browser](state.md) — browse resources visually instead of querying
- [Outputs](output.md) — view output values without expressions
