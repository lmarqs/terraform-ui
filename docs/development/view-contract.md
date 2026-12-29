---
layout: default
title: View Contract
parent: Development
nav_order: 3
seo:
  description: "What a tfui view must do in code: loading, streaming, cancellation, errors, questions, pickers, scrolling and rendering cost."
description: "Sets the rules a view's code follows: what View() returns, loading and errors, questions, pickers, scrolling and cost."
audience: "Contributors writing a view or changing how one loads, scrolls or fails"
---

# View contract

A view returns only its content, shows every state it enters, and starts no work the user did not ask for. This page says
how to meet that in code. How a view looks and which keys it takes is in [TUI UX](../reference/tui-ux.md); what a user
can count on is in [Keys](../reference/keys.md); the SDK and the App are in [Architecture](architecture.md).

## What View() returns

`View(width, height)` returns content that fills the space it is given.

- No title: the app puts the plugin's name in the border.
- No padding: the box handles spacing.
- An informative placeholder when there is nothing to show.
- The actions bar last, when the view has one, drawn with `ui.RenderActionsBar`. [TUI UX](../reference/tui-ux.md#actions-bar)
  says what goes in it.

## Honest feedback

**If the app is doing something, the user sees it. If the user did not ask for it, the app does not do it.** Work that
nobody asked for costs resources, can fail unseen and shows data of unknown age.

- Every state is visible, explicit and traceable to a user action.
- Fetch when the user acts: they open a view, choose a field or press `Ctrl+r`. Do not fetch on the chance that they
  will, and do not refresh in the background.
- Keep data only when the user has seen it and it is still valid.
- Opening a view asks for its data for as long as the user stays in it. When an event drops that data, the view loads it
  again and shows that it does ([views that load on their own](#views-that-load-on-their-own)).

## State lifecycle

A plugin that works asynchronously has one of four statuses:

| Status | Meaning | The user sees |
|--------|---------|---------------|
| `StatusIdle` | No data: not opened yet, or an event dropped it | A placeholder |
| `StatusLoading` | An operation runs | [Loading text or a log](#loading) |
| `StatusDone` | Data is available | The content |
| `StatusError` | The operation failed | [The error](#errors) |

- `Idle → Loading` when the user opens the view or starts a command.
- `Loading → Done` or `Loading → Error` when the result arrives.
- `Error → Loading` and `Done → Loading` on `Ctrl+r`.

**Leaving** State, Outputs or Validate during a load abandons the request, and a result that still arrives is dropped. The
next entry shows the list, loading it when there is none; Validate runs again. A view that an analysis view covers is not
left. A running plan goes on after `q`.

### Views that load on their own

Some events drop a view's data while no key asks for it again. These views then load by themselves:

- **State with its filter open** reloads after a plan invalidation, a cleared lock, or a chdir or workspace switch. The
  user is already in the list, so no entry would load it. While a mutation runs, the reload waits for its end.
- **State after a mutation** (`state rm` or `state mv` from the view) reloads when the mutation succeeds, even if the user
  left with `q`. A failed mutation shows its error, and the next entry or `Ctrl+r` reloads. If one of the events above
  dropped the list while the mutation ran, its end reloads the list whether it succeeded or failed.
- **Outputs with its filter open** reloads after any Context change, a pin change included.
- **A view that an analysis view covered** loads when `Esc` uncovers it, if an event left it `Idle` meanwhile. For Plan
  that runs `terraform plan`.

With the filter closed and no mutation running, the events of the first and third items only drop the data, and the next
entry loads it. A pin change never drops State's list.

## Loading

| Operation | What the view shows |
|-----------|---------------------|
| `plan`, `apply`, `init` | The [log](#streaming), through `StreamFrame` |
| Anything else | Faint italic text with the elapsed time, from the start: `Loading workspaces... 4s` (`sdk.StyleFaintItalic`, `ui.Timer`) |

- While a `state rm` or `state mv` runs, the list stays and its first line says what runs:
  `Removing aws_instance.web from state... 4s`. State ignores and stops hinting the keys that start another terraform
  command (inspect, `Ctrl+r`, `d`, `m`, `t`, `T`, `n`, `x`, `!`), so none of them cancels the mutation.
- While State reads a value that `x` reveals, the details stay and their title says so:
  `aws_db_instance.main Revealing password... 4s`. The list below them stays loaded. `Esc`, `q`, another `x` and leaving
  State drop the answer.
- `Loading...` alone is what the app draws before the terminal reports its size.
- A terminal that reports an unusable size, as a PTY without a winsize does with 0x0, is drawn at 80x24. The work behind
  the view is done by then, so the view shows it.

### Streaming

`frames.StreamFrame` (`pkg/sdk/frames/stream.go`) shows the log of `plan`, `apply` and `init`.

- It follows new lines. Any upward movement stops that; `End` or `G` resumes it, and `↓`, `j` and `PgDn` leave it as it
  is.
- When the command ends, the plugin shows its result or its error in place of the log: Plan its list, Apply and Init a
  result screen. Plan and Apply reopen the log on `l`.
- It draws no actions bar, because there is nothing to act on.

### Cancellation

What `Esc` does while a view works depends on what the work is. A cancelled operation can stop halfway or leave a lock,
while cancelling a read only discards its result. Console is the exception: a killed evaluation
[can leave a lock](../plugins/console.md). Leaving a view [will stop no command](../decisions/terraform-lock-decides.md) once
[#272](https://github.com/lmarqs/terraform-ui/issues/272) is done.

| The view | `Esc` on the view itself |
|----------|--------------------------|
| Runs its own operation, so it reports `sdk.Busy`: plan, apply, init, a state removal or move, taint, untaint, import, force-unlock, a workspace change | Nothing: it neither leaves nor stops the run |
| Waits for something it reads: the lists of State, Outputs and Workspace, Validate, a Console evaluation, and the request of Risk, Phantom or Blast Radius | Leaves, and cancels the request |

- `App.escIgnored` applies the first row to every view, so a plugin does not check for it: its `Esc` only has to be right
  when nothing runs.
- Risk, Phantom and Blast Radius report `sdk.Busy` while the host plans for them. The App tells them apart because they
  take a finished plan (`sdk.PlanCompletedHandler`).

Terraform gets [one interrupt](../decisions/interrupts-reach-terraform-once.md), whatever the user presses.
`StreamFrame` handles `Ctrl+C` for `plan`, `apply` and `init`, and `StreamFrame.Quits` tells the app which keys quit. What the user sees is in
[Leave a view while it works](../reference/keys.md#leave-a-view-while-it-works) and
[Stop terraform with Ctrl+C](../reference/keys.md#stop-terraform-with-ctrlc).

## Errors

- The error takes the place of the content, as `Error: ` and the text in `sdk.StyleError`. An action plugin puts what
  failed first: `✗ Taint failed: …`.
- Show terraform's own output. Do not sanitize or summarize it.
- When a resource cannot be inspected, State keeps its list and shows the first line of the error in it.
- When a value cannot be revealed, State keeps the details with every value hidden and shows the first line of the error
  below their title, until the next key.
- A lock error in Plan or State shows who holds the lock and since when, with `u force-unlock` in the actions bar.
- `Ctrl+r` retries where a retry can help. [The hints of each view](../reference/tui-ux.md#hint-bar) follow.

## Questions

[Keys](../reference/keys.md#answer-a-question) says how every y/n question behaves. In code:

- In a view, ask with a summary of what will change before an action that changes infrastructure or state. Only Plan's `A`
  [skips the question](../plugins/plan.md#what-a-and-a-do). [Commands](../reference/keys.md#answer-a-question) may run
  without one.
- Ask from the plugin that runs the action, and only once: `sdk.InputConfirm` asks in the status bar, and `sdk.BatchAction`
  words a question about several resources and lists them, each address two spaces in and its next rows at the edge. A
  `ConfirmFrame` draws the question in the view.
- A view that draws its own question implements `IsConfirming() bool`. The app then ignores `y` until the terminal can fit
  the question whole, and gives it the whole terminal when its pane is too small. Until the terminal reports its size, the app
  draws nothing and ignores a `y` that would confirm.
- A frame that wraps another one that can ask, such as a `StreamFrame`, forwards `IsConfirming`. Without it the app takes a
  `y` for a question that does not fit.
- Show each operand with `sdk.EscapeOperand` and give terraform the operand itself.
- Wrap a question about the pins in `FollowPins`, which closes it when the pins change.
- The wizard of `tfui scaffold` takes the same keys, but is a program of its own and does not wait for the size.

## Accepted limits on fast input

Do not report these or add code for them:

- **A `y` pressed after a question opens but before it is drawn**, about 17 ms, answers it. Bubble Tea does not say when a
  frame is drawn.
- **A recording can replay differently** when keys were pressed while terraform ran
  ([how](../reference/macro-language.md#recording--record)).

Still a bug, whatever the keys: a change to infrastructure or state whose question never opened, or one run silently
cancelling another.

## Movement keys

Map a key with `ui.MoveFor` (`pkg/sdk/ui/move.go`) after the view's filter and before its own keys, so the view never
lists movement keys itself. An action that an `InspectFrame` binds to `j`, `k`, `PgDn`, `PgUp`, `Home` or `End` runs
instead of the movement; `↓`, `↑`, `g` and `G` always scroll.

## Pickers

A picker is a list that the user opens to choose one value and leave: the project member (`plugins/chdir`) and the
workspace (`plugins/workspace`). Each is a plugin of its own, registered with `NavPush`, so the view that opened it stays
below.

| Input | What happens |
|-------|--------------|
| `Enter` | Sends a `sdk.ContextSwitchRequestMsg` whose `Closes` names the picker; after the switch the app shows the view below |
| `Esc` | Closes the picker, by popping its last frame or with `sdk.DeactivateMsg`, and changes nothing; the app shows the view below. [Not while a change runs](#cancellation) |
| `q` | The app goes Home, as from any view |

- A picker whose items are in memory, such as the members, shows them at once. One that needs terraform, such as the
  workspaces, [loads](#loading) when the user opens it.
- A picker may do more than choose: `s` in the workspace picker switches and stays, by leaving `Closes` empty.
- Return a `tea.Cmd` from the key that selects. Blocking there freezes the screen.
- The member picker marks the cursor row with `▸` on its first line and indents the others by two spaces. It always wraps,
  so a long path shows whole. The workspace picker marks the current workspace with `*`.

## Scrollable content

A view that scrolls splits its rendering by axis: the plugin decides which rows exist and where the cursor is, and
`ui.ContentPanel` (`pkg/sdk/ui/content_panel.go`) formats them. Vertical navigation needs domain semantics that differ
per plugin; horizontal formatting is the same everywhere. A list can also let the panel pick its visible window,
because with wrap on only the panel knows how tall a row is ([ADR-0015](../adr/0015-content-panel-axis-split.md)).

```
┌──────────────────── Border (app) ─────────────────────┐
│  ┌──── ContentPanel (horizontal) ──────────────────┐  │
│  │  Row content (truncated/wrapped/scrolled)  │ G  │  │
│  │  Row content                               │ u  │  │
│  │  Row content [cursor highlighted]          │ t  │  │
│  │  Row content                               │ t  │  │
│  │  Row content                               │ e  │  │
│  │                                            │ r  │  │
│  └─────────────────────────────────────────────────┘  │
│  Actions bar (sibling, not owned by the panel)        │
└───────────────────────────────────────────────────────┘
  Hint bar (footer, outside the border)
```

Layers stack vertically, and each keeps to its own rows: a component never draws into a sibling's or a parent's space.

This applies to every component that scrolls: a tree, a flat list, a details view, a log. A static view, such as a status
message or a 3-line summary, has no axis to split. A new vertical paradigm, such as virtual scroll or pagination, keeps
its logic in the plugin and passes the panel pre-windowed rows.

### Which render call to use

The comments in `pkg/sdk/ui/content_panel.go` say what each call takes and returns.

- **`RenderWindow`**, for every list. It takes every row and picks the ones that show. Keep the offset it returns for the
  next frame, and ask `Move` where a key leads: only the panel knows how many lines a wrapped row takes.
- **`RenderText`**, for text without a cursor, such as details and logs. `ScrollText` says where a movement leads.
- **`Render`**, for rows the plugin has windowed itself. Console uses it, because it wraps its own history.

Call `ResetItemScroll` when the list rebuilds, since another item can take the cursor's place.

### The height budget

A list draws no more rows than its pane has, or the cursor reaches a row that nobody sees.

- `ui.HeightBudget` gives the list its height. Subtract the lines above the list, such as the filter, from the total
  yourself.
- A line above the list takes one row. Cut a longer one with `ui.FitLine`, or the frame wraps it and pushes rows out.
- Cut the list and the details with `ui.ClipHeight`, as Plan and State do: a standalone run draws no frame that would.

### Keep the panel generic

- Collapsing, filtering, pins and the cursor stay in the plugin. The panel never reorders or hides a row.
- The panel alone holds the pan, the wrap toggle and the scroll inside a tall row. Do not copy them.
- Measure styled text by its display width, never with `len(line)`.

## Performance

- A row's cost must not depend on the rows around it, since a list builds every row each frame. The tree stores each row's
  connectors when it flattens, for this reason. Check a change with
  `go test -run x -bench RenderRows ./pkg/sdk/ui/tree/`.
- The filter runs on every keystroke, with no debounce.
