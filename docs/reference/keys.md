---
layout: default
title: Keys
seo:
  description: "The tfui keys that work the same on every screen: moving, filtering, pinning, going back, stopping terraform and answering a confirmation."
description: "Lists the keys that work the same in every view, and what filters, questions and Ctrl+C do with them."
audience: "Users who know one view and want to know what its keys do in the others"
---

# Keys

These keys do the same thing in every view that has them. The bottom line of the screen shows the ones that work right
now. A view's own keys, such as `d` in State, are on [its page](../features/index.md).

## Keys that work everywhere

| Key | What it does |
|-----|--------------|
| `Esc` | Closes what is open: a filter, details, a finished log or a question. In a view opened over another one, goes back to that one |
| `q` | Closes details or a log; in a view's main screen, goes Home; on Home, quits |
| `:` | Opens the command line: `:` and a view's name opens that view, `:q` quits, `:q!` quits even while terraform runs |
| `C` | Opens [Context](../plugins/context.md), to change the directory or the workspace |
| `R`, `P`, `B` | Open [Risk Analysis](../plugins/risk.md), [Phantom Changes](../plugins/phantom.md) or [Blast Radius](../plugins/blastradius.md) [over the current view](#risk-phantom-changes-and-blast-radius) |
| `Ctrl+C` | Quits; over the log of a running terraform, [stops that terraform](#stop-terraform-with-ctrlc) |
| `Ctrl+s` | Writes the name of the current view to the debug log |

On Home, a view's letter opens it, and so does `Enter` on its row. `a` opens Apply, which the menu does not list.

An open filter, a text prompt and [Console](../plugins/console.md) take the letters and `:` as text. One exception: `q`
leaves Console when its input is empty and nothing is being evaluated.

## Move around

These keys work in every list, details view and log:

| Key | Moves |
|-----|-------|
| `↓` / `↑` or `j` / `k` | Down / up by one |
| `PgDn` / `PgUp` | Down / up by a page |
| `Home` / `End` or `g` / `G` | To the first / last row |

A log that follows new lines stops when you move up. `End` or `G` makes it follow again.

Some places take fewer of these keys:

| Where | Keys that move |
|-------|----------------|
| Open filter | `↑` and `↓` |
| Forms and Home | `↑`, `↓`, `j` and `k` |
| Console | `PgUp` and `PgDn` scroll the output; `↑` and `↓` recall expressions |

## Keys several views share

| Key | What it does | Where |
|-----|--------------|-------|
| `Enter`, or `i` except in Risk | Shows the selected row's details, or opens and closes a module or an item | Lists that have details |
| `/` | [Filters](#filter-a-list) the list | Plan, State, Outputs |
| `Space` | [Pins](#pins) or unpins the selected row; in a form, changes the selected field | Plan, State and their details; forms |
| `Ctrl+u` | Unpins everything | Plan, State |
| `Ctrl+p` | Shows only the pinned rows, or all again; needs a pin | Plan, State |
| `!` | Opens the actions for all [pinned resources](#pins); needs a pin | Plan, State |
| `Ctrl+t` | Switches between the flat list and the tree of modules | Plan, State |
| `[` / `]` | Collapses / expands every module of the tree | Plan, State |
| `Ctrl+w` | Turns line wrapping on or off | Lists and details with long rows |
| `←` / `→` | Scrolls sideways while wrapping is off | Lists and details with long rows |
| `x` | Reveals the next sensitive value ([Plan](../plugins/plan.md#sensitive-values), [State](../plugins/state.md#sensitive-values)), and hides it after the last | Details in Plan and State |
| `Ctrl+r` | Loads the view again, or retries after an error | Views that load something |

### Pins

A pin marks a resource. Plan and State each have their own pins:

| | What the pins are for | What removes them all |
|---|---|---|
| Plan | [Targets of the replan](../plugins/plan.md#targeted-plans), and the actions under `!` | An apply that ends, also with an error, unless you changed the pins while it ran |
| State | The [actions under `!`](../plugins/state.md#batch-actions) | A batch action that succeeds |

`Ctrl+u`, and changing the directory or the workspace, also remove them. Going Home or to another view does not.

- A letter such as `d` or `t` acts on the selected row only, whatever is pinned. Only `!` acts on the pins.
- `Space` on a module pins every resource in it, collapsed or not. With a filter, it pins those that match.
- A module shows `[*]` when all its resources are pinned and `[-]` when some are. `Space` on `[-]` pins the rest.

## Filter a list

Press `/` and type. Matching is fuzzy: the letters have to appear in order, not next to each other. `Esc` closes the
filter and keeps the matches. Press `/` again to start over.

- **Plan and State** take letters, digits and `_ - . + ~ / : @` as text. `Enter` opens the selected row, and
  `Space`, `Ctrl+t`, `Ctrl+p`, `Ctrl+w`, `[`, `]`, `←` and `→` work as in the list.
- **Plan** also [filters by action](../plugins/plan.md#filter-by-action), and **State**
  [by an attribute value](../plugins/state.md#find-a-resource-by-value).
- **Outputs** takes every printable ASCII character except `/`, the space included, and ignores `Enter`.

## Risk, Phantom Changes and Blast Radius

`R`, `P` and `B` work on Home and in every view that Home lists, except Console. They open over the view and leave it as
it is, even while it loads.

- `Esc` returns to that view with its pins, details and form fields, without running terraform again.
- Another of the three keys replaces the open analysis; `Esc` still returns to the first view.
- `q`, or opening another view, such as with `C`, leaves both views. Only `:workspace` and `:chdir` open on top.

## Go back

- `Esc` returns to the view you came from when the current one was opened from it, such as Taint from State.
- Opening a view that is still open below, by its key or a command, also goes back to it. That runs a view again that
  failed, and a plan that a change of state or configuration made outdated. `Esc` does not. After you change the pins,
  press `Ctrl+r` to plan with them.

## Leave a view while it works

- **What terraform runs for a view goes on** when you leave it, with `Esc`, with `q` or for another view. The exception is
  Console, where `Esc` stops the evaluation.
- **You can work in other views meanwhile,** and change the pins. Terraform decides what can run at the same time.
- **The view that is working opens again** by its key or its command, and shows its log or its progress. Terraform does
  not start a second time.
- **The directory and the workspace stay** during a plan, an apply or another change: tfui refuses to switch until it ends.
- **`q` and `:q` do not quit tfui** during a plan, an apply or another change. `:q!` and `Ctrl+C` quit, and
  [stop terraform](#stop-terraform-with-ctrlc).
- **A plan that runs only for Risk, Phantom Changes or Blast Radius** is the exception: `q` quits during it, and a change of
  the pins in Plan, the directory or the workspace stops it.

## Stop terraform with Ctrl+C

While the log of a plan, an apply or an init is on screen:

1. `Ctrl+C` asks terraform to stop. It finishes what it must and ends by itself.
2. `Ctrl+C` again asks whether to quit tfui. `y` or `Ctrl+C` quits; `n` or `Esc` returns to the log.
3. After you quit, tfui waits for terraform. `Ctrl+C` during that wait forces the exit and may leave infrastructure in a
   partial state.

Anywhere else, `Ctrl+C` quits tfui. A terraform that is still running is asked to stop, and tfui waits for it as in step 3.

## Answer a question

A view asks before it applies a plan, changes the state, deletes a workspace or removes a lock. Only
[`A` in Plan](../plugins/plan.md#what-a-and-a-do) skips the question. On the command line, `tfui apply -auto-approve`, `tfui apply FILE`, the
[`tfui state` commands](../plugins/state.md#state-mutations) except `replace-provider`, and `tfui workspace delete` do not ask.

`y` or `Y` confirms. `n`, `N` or `Esc` cancels. `Enter` does nothing, and `Ctrl+C` quits without confirming.

In Plan and State, a question about several resources gives their number and lists every address; the
[keys that move](#move-around) scroll the list. Apply's confirmation lists [only what is destroyed or
replaced](../plugins/apply.md#confirmation). A character that you could not see, or could take for a space, shows as its
code: a tab is `\t`.

tfui takes no `y` in a terminal too small to show the whole question, and says so. Make the terminal larger; if the
question has closed, press the key again.

## A view started as a command

`tfui plan`, `tfui state` and the other commands that open a view show only that view, with one line on top for the
project, the directory and the workspace.

- `q` closes details or a log, then quits. While a plan, an apply or another change runs, tfui refuses to quit that way:
  use `Ctrl+C`.
- `Esc` goes back as usual, and quits from the view that the command opened, but not from Validate or
  while a plan, an apply or another change runs.
- `:`, `C`, `R`, `P` and `B` do nothing.
- What a view opens as its next step still works: Plan opens Apply, and State opens Taint, Untaint and Import.
- When the view closes, a command that has a result to print
  [writes it to stdout](cli-io-contract.md), so you can pipe it.
