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
  command (inspect, `Ctrl+r`, `d`, `m`, `t`, `T`, `n`, `!`), so none of them cancels the mutation.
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

What `Esc` does while a view works depends on what the work is. A cancelled operation can stop halfway or leave a lock
([ADR-0013](../adr/0013-plugin-owned-operation-context.md)), while cancelling a read only discards its result. Console is
the exception: a killed evaluation [can leave a lock](../plugins/console.md).

| The view | `Esc` on the view itself |
|----------|--------------------------|
| Runs its own operation, so it reports `sdk.Busy`: plan, apply, init, a state removal or move, taint, untaint, import, force-unlock, a workspace change | Nothing: it neither leaves nor stops the run |
| Waits for something it reads: the lists of State, Outputs and Workspace, Validate, a Console evaluation, and the request of Risk, Phantom or Blast Radius | Leaves, and cancels the request |

- `App.escIgnored` (`internal/ui/app.go`) applies the first row to every view, and the hint bar follows it. A plugin does
  not check for it: its `Esc` only has to be right when nothing runs.
- Risk, Phantom and Blast Radius report `sdk.Busy` while the host plans for them. The App tells them apart because they
  take a finished plan (`sdk.PlanCompletedHandler`).
- `Esc` still reaches a frame above the root one, and a question that the view draws, and closes it.
- What `q` does and what the user sees is in [Leave a view while it works](../reference/keys.md#leave-a-view-while-it-works).

Terraform gets one interrupt, whatever the user presses
([ADR-0023](../adr/0023-interrupts-reach-terraform-once.md)). `StreamFrame` therefore handles `Ctrl+C` in steps:

1. The first press calls the frame's cancel function, and the hint changes from `^c cancel` to `^c quit`.
2. The second opens a `ConfirmFrame` that asks whether to quit. The log keeps arriving behind it, and the end of the
   command closes it.
3. `y` or `Ctrl+C` there quits tfui, which waits for terraform to stop.

`StreamFrame.Quits` tells the app which keys quit. With a prompt or the command bar open over the log, and on a finished
log, `Ctrl+C` quits. What the user sees is in
[Stop terraform with Ctrl+C](../reference/keys.md#stop-terraform-with-ctrlc).

## Errors

- The error takes the place of the content, as `Error: ` and the text in `sdk.StyleError`. An action plugin puts what
  failed first: `✗ Taint failed: …`.
- Show terraform's own output. Do not sanitize or summarize it.
- When a resource cannot be inspected, State keeps its list and shows the first line of the error in it.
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
- A view that draws its own question implements `IsConfirming() bool`. The app then ignores `y` until the question is on
  screen whole, and gives it the whole terminal when its pane is too small. Until the terminal reports its size, the app
  draws nothing and ignores a `y` that would confirm.
- A frame that wraps another one that can ask, such as a `StreamFrame`, forwards `IsConfirming`. Without it the app takes a
  `y` for a question that does not fit.
- Show each operand with `sdk.EscapeOperand` and give terraform the operand itself.
- Wrap a question about the pins in `FollowPins`, which closes it when the pins change.
- The wizard of `tfui scaffold` takes the same keys, but is a program of its own and does not wait for the size.

## Input tfui does not guard against

tfui is built for someone who reads the screen and then presses a key. What random or faster input leads to is the user's
responsibility. These limits are accepted, so do not report them or add code for them:

- **A `y` pressed before the question is drawn answers it.** The gap is one screen refresh, about 17 ms, and Bubble Tea
  does not say when a frame has been drawn.
- **A recording can replay differently** when keys were pressed while terraform ran. The
  [macro language](../reference/macro-language.md#recording--record) says how, and what to check before reusing one.

This covers odd input, not harm from ordinary keys. However unusual the sequence, it is a bug when a key changes
infrastructure or state without the question it should ask, or when one run silently cancels another.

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

### What the panel promises

- ANSI-safe truncation, horizontal scrolling and wrapping that never break an escape sequence.
- One pan offset for all rows, clamped per row to `max(0, min(offset, rowWidth - viewWidth))`. A row shorter than the
  offset shows its tail, or its whole text when it fits, so the cursor row is never blank.
- Cuts by display cells on grapheme boundaries. A wide character, flag, ZWJ sequence or base with its combining marks is
  kept whole or dropped whole.
- The scroll gutter when content overflows, and a content width of the total minus the gutter.
- The cursor row in the caller's style.
- With `RenderWindow`, the first line of the cursor row on screen whenever the cursor is within the rows, until `Move`
  moves the window down a cursor block taller than the view.

### Which render call to use

- **`RenderWindow`**, for every list. It takes `ui.RenderWindowParams`: every row, the cursor and `CursorEnd`, one past
  the cursor's block (such as a row and its detail rows), the size, and the offset it returned last frame. It picks the
  window, clips it and places the gutter thumb, in rows with wrap off and in wrapped lines with wrap on. The offset it
  returns is the window's top row in both modes, so a wrap toggle or a resize never reads it in the wrong unit. With wrap
  off its output equals windowing in the plugin and calling `Render`.
- **`RenderText`**, for text without a cursor: the details of Plan and State, the inspect view, logs and the list of a
  question. It takes every row and the display line to start from, and returns the line it started from and the last one
  that a scroll reaches. `ScrollText` says where a movement leads. When wrap or the width changes, the row at the top
  stays there. The list of a question sets `MarkWraps`, which ends each row that continues in `↵`.
- **`Render`**, for rows the plugin has windowed itself, without a cursor. It takes `ui.RenderParams`: the visible rows,
  the size, the total item count for the thumb's proportion, and the window's offset in the full list for its position.
  With wrap on it wraps within the slice and counts rows for the gutter. Console, which wraps its own history, uses it.

### Moving the cursor

`Move(move, pos, count, blocks)` returns the item a movement leads to in the list `RenderWindow` last drew. `blocks` holds
one `ui.Block`, the rows of an item, per item, recorded while the plugin builds its rows; it is nil when every item takes
one row. Only the panel knows how many lines a wrapped row takes, so a plugin never computes a page itself.

- A page counts display lines, and goes only as far as the new window still touches the old one. It moves by at least
  one item. It follows the terminal size and the lines a filter takes.
- While the cursor's item is taller than the window, `Move` scrolls inside it and returns the same item
  ([#170](https://github.com/lmarqs/terraform-ui/issues/170)). Its first visible line is the one drawn as selected.
- `ResetScroll` clears that scroll and the pan. `ResetItemScroll` clears only that scroll: call it when the list rebuilds,
  since another item can take the cursor's place.
- A view that lends such an item the lines of its summary passes the usual height as `PageHeight`, because the next frame
  may not have those lines.

### The height budget

A list draws no more rows than its pane has.

- `ui.HeightBudget(total, deductions...)` takes `total`, the lines from the list's first row to the bottom of the pane,
  and the lines drawn under the list. Subtract what is above the list, such as the filter line, from `total` yourself.
- It keeps three rows for the list at the cost of what is under it, and never more than `total`, so the cursor never
  reaches a row that is not drawn.
- A line above the list takes one row. `ui.FitLine` cuts the start of a longer one, as it does for a long address in the
  details of Plan and State, because the frame would wrap it and push rows out.
- Plan and State cut their list and details with `ui.ClipHeight`, so a standalone run, which draws no frame, does not lose
  its top rows.

### What the plugin owns

- Traversal that knows the domain: collapse state, pin filtering, fuzzy scoring.
- The cursor: position, bounds, collapse-aware movement.
- The window for `Render`; with `RenderWindow`, keeping the returned offset and passing it back.
- The height left after its sibling elements.

Plan and State leave the traversal, the cursor, the list's offset and the scroll of the details to
[`pkg/sdk/browser`](architecture.md#overlays-input-and-frames).

### What keeps the panel composable

- **No lifecycle.** It has no Init/Update/View cycle: it renders when called and handles keys only when delegated, so a
  caller can place its output beside any sibling.
- **Rows in, lines out.** It never reorders, filters or collapses rows; `RenderWindow` only picks which lines of the given
  rows show.
- **State only where every caller agrees.** It holds the pan, the wrap toggle and the scroll inside an oversized cursor
  block, which only it can measure. Other vertical state varies in meaning and stays with the plugin.

### Anti-patterns

- Byte-level width math on styled content: `len(line)` instead of the visual width.
- One viewport or component owning both scroll axes, which leaves plugins fighting its lifecycle for their own vertical
  behavior.
- Callers replicating the pan offset or the wrap toggle.
- Domain-specific rendering, such as tree connectors, inside the panel.

## Performance

- A list builds the text of every row each frame, since with wrap on only the panel knows which rows fit; the panel then
  draws only the visible window.
- A row's cost must not depend on the rows around it. The tree stores each row's connector columns when it flattens, so
  rendering does not search for a row's ancestors.
- The cost of building every row grows linearly with the row count, in one expanded module and in a balanced expanded
  tree. `BenchmarkRenderRows_OneModuleWithManyLeaves` and `BenchmarkRenderRows_Balanced` build 1,000, 5,000 and 20,000
  rows: `go test -run x -bench RenderRows ./pkg/sdk/ui/tree/`.
- Flattening the tree emits only the rows of expanded modules, and counts the resources under each module row it emits.
- The filter runs on every keystroke, with no debounce.
