---
layout: default
title: Keys
parent: Reference
nav_order: 5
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
| `Esc` | Closes what is open: a filter, details, a finished log or a question. In a view opened over another one, goes back to that one, but not during [a run that `Esc` does not leave](#leave-a-view-while-it-works) |
| `q` | Closes details or a log; in a view's main screen, goes Home; on Home, quits |
| `:` | Opens the command line: `:` and a view's name opens that view, `:q` quits, `:q!` quits even while terraform runs |
| `C` | Opens [Context](../plugins/context.md), to change the directory or the workspace |
| `R`, `P`, `B` | Open [Risk Analysis](../plugins/risk.md), [Phantom Changes](../plugins/phantom.md) or [Blast Radius](../plugins/blastradius.md) [over the current view](#risk-phantom-changes-and-blast-radius) |
| `Ctrl+C` | Quits; over the log of a running terraform, [stops that terraform](#stop-terraform-with-ctrlc) |
| `Ctrl+s` | Writes the name of the current view to the debug log |

On Home, a view's letter opens it, and so does `Enter` on its row. `a` opens Apply, which the menu does not list.

An open filter, a text prompt and [Console](../plugins/console.md) take the letters and `:` as text, so there they open
and close nothing. One exception: `q` leaves Console when its input is empty and nothing is being evaluated.

## Move around

These keys work in every list, details view and log. In a list they move the cursor; in details and logs they scroll.

| Key | Moves |
|-----|-------|
| `↓` / `↑` or `j` / `k` | Down / up by one |
| `PgDn` / `PgUp` | Down / up by a page |
| `Home` / `End` or `g` / `G` | To the first / last row |

- Movement stops at the first and the last row.
- A page is what the view shows at once, so nothing is skipped between two pages.
- When the selected item is taller than the view, `↓`, `↑`, `PgDn` and `PgUp` scroll inside it first.
- `PgUp` enters such an item from below at its last line, and so does `End` on the last item. The other keys enter it at
  its first line.
- A log that follows new lines stops when you move up. `End` or `G` makes it follow again.

Some places take fewer of these keys:

| Where | Keys that move |
|-------|----------------|
| Open filter | `↑` and `↓`, by one; letters are typed |
| Question in Plan or State that [lists resources](#which-resources-a-question-is-about) | All of them; they scroll the list |
| Text prompt | None; letters are typed |
| Forms and Home | `↑`, `↓`, `j` and `k` |
| Console | `PgUp` and `PgDn` scroll the output; `↑` and `↓` recall expressions |

## Keys several views share

| Key | What it does | Where |
|-----|--------------|-------|
| `Enter` or `i` | Shows the selected row's details, or opens and closes a module or an item | Lists that have details |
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
| `Ctrl+r` | Loads the view again, or retries after an error; stays in the view | Views that load something |

A key that acts on the selected row does nothing while the list is not on screen, such as during a load or after an error.
`!` acts on the pins, so it still opens on a failed plan, but not while a plan runs.

### Pins

A pin marks a resource for a [targeted plan and apply](../plugins/plan.md) and for the actions under `!`.

- A letter such as `d` or `t` acts on the selected row only, whatever is pinned. Only `!` acts on the pins.
- `Space` on a module pins every resource in it, collapsed or not. With a filter, it pins those that match.
- A module shows `[*]` when all its resources are pinned and `[-]` when some are. `Space` on `[-]` pins the rest.
- Pins stay when you go Home or open another view.
- A finished plan unpins the resources it does not change, unless [the plan failed](../plugins/plan.md#a-loaded-plan-that-failed).
  When that leaves no pin, a destroy or refresh-only plan
  [still covers the last ones](../plugins/plan.md#destroy-after-tfui-unpinned-the-resources); `Ctrl+u` ends that, and with it
  [a destroy chosen with `c`](../plugins/plan.md#how-long-a-mode-lasts), unless a `-target` is left. An apply that ends, also
  with an error, removes every pin, and so does changing the directory or the workspace.

## Filter a list

Press `/` and type. Matching is fuzzy: the letters have to appear in order, not next to each other.
In State, 3 characters or more also [find a resource by an attribute value](../plugins/state.md#find-a-resource-by-value).

- The flat list puts the best match first. The tree keeps its order and opens every module that holds a match.
- `Esc` closes the filter and keeps the matches. Press `/` again to start over.
- In Plan and State, the filter takes letters, digits and `_ - . + ~ / : @` as text. `Enter` opens the selected row, and
  `Space`, `Ctrl+t`, `Ctrl+p`, `Ctrl+w`, `[`, `]`, `←` and `→` work as in the list.
- In Plan, a filter that is exactly an action symbol, such as `+` or `-/+`, [keeps the changes of that
  action](../plugins/plan.md#filter-by-action).
- In Outputs, the filter takes every printable ASCII character except `/`, the space included, and ignores `Enter`.
- Pasted text goes into the filter once, without the characters it does not take. It never triggers a key.
- `Backspace` in an empty filter does nothing.
- `/` does nothing until the list has loaded, or in a plan without changes.
- The list can load again while you type. The filter keeps its text, unless the load fails: the error then replaces the
  list and closes the filter.

## Risk, Phantom Changes and Blast Radius

`R`, `P` and `B` work on Home and in every view that Home lists, except Console, which takes them as text. Elsewhere, as
in Apply's confirmation, they do nothing. They open over the view and leave it as it is, even while it loads.

- `Esc` returns to that view with its pins, details and form fields, without running terraform again. If the directory
  or the workspace changed meanwhile, the view loads again.
- Another of the three keys replaces the open analysis; `Esc` still returns to the first view. The key of the analysis
  that is open does nothing.
- `q`, or opening a view that is not below, such as with `C` or `:plan` over State, leaves both views. It stops what the
  one below was loading and closes its details. A command that names the view below [goes back to it](#go-back).
- `:workspace` and `:chdir` open on top. `Esc`, or `Enter` on a row, returns to the analysis.
- While terraform runs a plan, an init or a workspace change, the keys are refused and the bottom line says why. A list
  that is loading does not refuse them, but a plan that the analysis needs waits for that load to end.
  An analysis that you left with `q` while its own plan runs [opens again](#leave-a-view-while-it-works).

## Go back

- `Esc` returns to the view you came from when the current one was opened from it, such as Taint from State, but not
  [while its terraform runs](#leave-a-view-while-it-works).
- Opening a view that is still open below, by its key or a command, goes back to it and closes the views above it.
  `Esc` from there leads where it did before.
- Going back this way to a view that failed, or to a plan that a change of state or configuration made outdated, runs it
  again; Plan also reads the risk policy again. `Esc` does neither. Changed pins do not make a plan outdated: press `Ctrl+r` to plan with them.
- A key acts on what was on screen when you pressed it. If that view or question closes before tfui gets to the key,
  the key is dropped.

## Leave a view while it works

- **What terraform runs for a view goes on** when you go Home with `q`: a plan, an apply, an init, a removal or a move in
  State, a taint, an untaint, an import, a force-unlock or a workspace change. Over the log of a running plan or
  init, the first `q` only closes the log, and the next one goes Home. Until the work ends, tfui refuses to open another
  view, to taint, untaint or import, to change the directory, the workspace or the pins, and to quit with `q` or `:q`;
  the bottom line says what runs.
  `:q!` and `Ctrl+C` quit.
- **`Esc` neither leaves such a view nor stops its terraform.** It still closes what is open on top, such as a filter,
  details or a question. [`Ctrl+C`](#stop-terraform-with-ctrlc) is the only key that stops terraform.
- **The view that is working opens again** by its key or its command, and shows its log or its progress. Terraform does
  not start a second time. tfui refuses this too while a second command runs, so neither is stopped.
- **A view that only reads stops** when you leave, also with `Esc`: a load of State, Outputs, Validate or the workspaces,
  and an evaluation in Console. The next visit loads the list again.
- **Risk, Phantom Changes and Blast Radius** only read too, so `Esc` leaves and cancels the plan that runs for them. `q`
  lets that plan go on.
- **After a removal or a move in State** that succeeds, the list loads again, wherever you are.

## Stop terraform with Ctrl+C

While the log of a plan, an apply or an init is on screen:

1. `Ctrl+C` asks terraform to stop. It finishes what it must and ends by itself.
2. `Ctrl+C` again asks whether to quit tfui. `y` or `Ctrl+C` quits; `n` or `Esc` returns to the log. If terraform ends
   first, the question closes.
3. After you quit, tfui waits for terraform. `Ctrl+C` during that wait forces the exit and may leave infrastructure in a
   partial state.

Anywhere else, `Ctrl+C` quits tfui: over a finished log, and also with a prompt or the command line open. A terraform
that is still running is asked to stop, and tfui waits for it as in step 3.

## Answer a question

A view asks before it applies a plan, changes the state, deletes a workspace or removes a lock. Only
[`A` in Plan](../plugins/plan.md#what-a-and-a-do) skips the question, and not for a destroy plan. On the command line, `tfui apply -auto-approve`, the
[`tfui state` commands](../plugins/state.md#state-mutations) and `tfui workspace delete` do not ask.

`y` or `Y` confirms. `n`, `N` or `Esc` cancels. `Enter` does nothing, and `Ctrl+C` quits without confirming.

### Which resources a question is about

- In Plan and State, a question about one resource names it. A question about several gives their number and lists every
  address in place of the view, in the order tfui goes through them.
- Apply's confirmation has [a list of its own](../plugins/apply.md#confirmation): only what is destroyed or replaced, and
  not always every address.
- A long address in a list continues on the next row, and the row before it ends in `↵`.
- A character that you could not see, or could take for a space, shows as its code: a tab is `\x{9}`, and a byte that is
  not text is `\x{byte 85}`. A `\x{` that is in the address itself shows as `\x{5c}x{`. Terraform gets the address
  unchanged.

### When a question closes by itself

It then changes nothing.

- A question about the pins closes when the pins change, such as when a finished plan unpins a resource, and the bottom
  line gives the reason. A question about the selected row stays open.
- Every question and prompt closes when the directory or the workspace changes.
- A prompt for text, such as the new address of a move, stays open when the pins change. The question after it closes
  instead.

### A terminal too small for the question

tfui does not take a `y` for one of these questions while you cannot read it whole:

- A question in the bottom line closes, and the line says that the terminal is too small for it. Make the terminal larger and press
  the key again. This also happens when one address, or one character of it, does not fit. A prompt for text stays open
  at any size.
- The confirmation of an apply, the deletion of a workspace, and the question about quitting over the log of a plan, an
  apply or an init take the whole terminal when they need the room. If that is still too small, tfui asks for a larger
  terminal and ignores `y` until it is; `n` and `Esc` still cancel.

## A view started as a command

`tfui plan`, `tfui state` and the other commands that open a view show only that view, with one line on top for the
project, the directory and the workspace.

- `q` closes details or a log, then quits. While a plan, an apply or another change runs, tfui refuses to quit that way:
  use `Ctrl+C`.
- `Esc` goes back as usual, and quits from the view that the command opened, but not
  during [a run that `Esc` does not leave](#leave-a-view-while-it-works).
- `:`, `C`, `R`, `P` and `B` do nothing: there is no Home and no other view to go to.
- What a view opens as its next step still works: Plan opens Apply, and State opens Taint, Untaint and Import. After
  one of those three, `p` is not offered, because Plan cannot be opened from there.
- `Ctrl+r` works as in the full tfui.
- The view is drawn on stderr, and the terminal is restored when it closes. A command that has a result to print then
  writes it to stdout, so you can pipe it. The [CLI I/O contract](cli-io-contract.md) says what each command prints.
