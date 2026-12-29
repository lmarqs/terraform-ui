---
layout: default
title: Views
seo:
  description: "The rules a tfui view follows: what it returns, where a key hint goes, which keys are free, loading, errors, questions, scrolling and speed."
description: "Sets the rules for a view: what it returns, its layout, hints and keys, loading, errors, questions, lists and speed."
audience: "Contributors, people or agents, who add or change a view. Know Go and Bubble Tea, and look up one rule"
---

# Views

A view returns only its content, shows every state it is in, and starts no work that the user did not ask for. A key that
acts on terraform goes in the actions bar, and a key that works the interface goes in the hint bar.

What the keys do for a user is in [Keys](../reference/keys.md), what one feature does is on
[its page](../features/index.md), and how plugins and the App fit together is in [Architecture](architecture.md).

## What a view returns

`View(width, height)` returns content that fits the space it is given.

- **No title and no padding.** The App draws the border, with the plugin's name in it.
- **A placeholder when there is nothing to show**, such as `No resources found.`
- **The actions bar last**, when the view has [one](#actions-bar).

### Data and action plugins

What the user wants decides the main screen.

| | Data plugin | Action plugin |
|---|---|---|
| The user wants to | Explore data, and maybe act on items | Run one operation |
| Main screen | A list or tree | A form or a question |
| After an action | The list, loaded again | A result, one key away from where the user came from |
| Examples | State, Plan, Outputs, Validate, Risk | Init, Import, Taint, Apply |

The result of an action plugin:

- Success says what was done. Its hints only leave, show the log or lead to the next step, such as `p plan`.
- Success offers no second run and no `^r`. A user who wants one opens the plugin again.
- An error keeps what the user needs to fix it: Init's `Enter` returns to the filled form, and the others retry with
  `Ctrl+r`.

### Pickers

A picker is a list that the user opens to choose one value and leave: the project member (`plugins/chdir`) and the
workspace (`plugins/workspace`). It is a plugin of its own, registered with `NavPush`, so the view that opened it stays
below.

- `Enter` sends a `sdk.ContextSwitchRequestMsg`. Its `Closes` names the picker, and the App then shows the view below. With
  `Closes` empty the picker stays open, as after `s` in Workspaces.
- `Esc` changes nothing and closes the picker: pop its last frame or send `sdk.DeactivateMsg`.

## Layout

```
 Project: my-infra                                                 ╔╦╗╔═╗╦ ╦╦
 Chdir: modules/sa-east-1                                           ║ ╠╣ ║ ║║
 Workspace: default                                                 ╩ ╚  ╚═╝╩
┌──────────────── State Browser (30/412) [3/30] ─────────────────────────────┐
│ module.networking.aws_vpc.main                                           ▲ │
│ module.networking.aws_security_group.web                                 ┃ │
│ module.compute.aws_launch_template.app                                   │ │
│ module.storage.aws_s3_bucket.logs                                        ▼ │
│                                                                            │
│ d delete e edit t taint T untaint                                          │
└────────────────────────────────────────────────────────────────────────────┘
 Enter inspect  / filter  Space pin  ^t tree  ^r refresh  q home    terraform
```

The view draws what is inside the border. The App draws the rest:

| Part | What it shows | From the plugin |
|------|---------------|-----------------|
| Header | Project, chdir and workspace, then `stale` when the state or the configuration changed, and `locked` with who and since when | |
| Top border | Name, `(total)` or `(filtered/total)`, `⌖` with the number of pins, `[cursor/navigable]` | `sdk.Countable`, `sdk.Pinnable`, `sdk.Positionable` |
| Bottom line | The hint bar. A prompt, a question or a refusal takes its place | `Hints()` |

`CursorPosition` counts the rows that the cursor can reach. In Plan and State it returns zeros while something covers the
list, such as details or a palette, and the border then leaves the position out.

### A view started as a command

`tfui <command>`, such as `tfui plan`, [shows one view](../reference/keys.md#a-view-started-as-a-command), without a border,
Home or command bar.

- A view still opens its next step, such as Apply from Plan or Taint from State. The App refuses a `sdk.NavigateMsg` to a
  plugin that is not `NavPush`, so offer no key for one: after a taint, untaint or import there is no `p plan`.
- `Ctrl+r` reloads in place and never opens another view.
- `sdk.DeactivateMsg`, or `Esc` on the last frame, quits when there is no view to return to.

### Shared parts and styles

Draw with the shared parts, so that views look and work alike:

| To draw | Use |
|---|---|
| A list of resources with a filter, a tree and pins, and their details | `pkg/sdk/browser` |
| A form, a log, a question, a filter or the `!` palette | A frame of `pkg/sdk/frames` |
| Rows that scroll, with the gutter `▲┃│▼` | [`ui.ContentPanel`](#lists-and-scrolling) |
| A tree: `├─` and `└─` before a row, `▶` or `▼` on a module, `[*]` pinned, `[-]` partly pinned | `pkg/sdk/ui/tree` |
| Text and color | The styles of `pkg/sdk/styles.go`, whose comments say what each is for |

- An open filter is the first line of the list and stays there while the list loads again. A view never starts with
  its filter open.
- Every input ends in the cursor `█`.

## Hints and keys

### Where a hint goes

**A key that acts on terraform, or on the code of a resource, goes in the actions bar. A key that works the interface goes
in the hint bar.** A user sees at once which keys change something.

| Bar | Keys | Hints |
|---|---|---|
| Actions bar | Letters, and `!` | `d` delete, `e` edit, `t` taint, `T` untaint, `a` apply, `A` auto-apply, `n` new, `u` force-unlock, `!` batch |
| Hint bar | `Ctrl` and a letter, other punctuation, named keys, and the letters `q`, `l`, `x`, `p`, `y` and `n` | `Enter` inspect, `/` filter, `Space` pin, `^t` tree/flat, `[` collapse, `]` expand, `^w` wrap, `x` reveal/hide, `^p` pinned/all, `^r` refresh/retry, `^u` unpin all, `l` log, `p` plan after an action, `y`/`n` in a question, `Esc` back, `q` home/quit |

An open `!` palette lists its actions in the hint bar. Neither bar shows State's `m` and `n` outside the palette, or `s` of
Workspaces.

### Actions bar

- Draw it with `ui.RenderActionsBar`. A plugin without terraform actions, such as Outputs or Validate, draws none.
- It does not follow the cursor, except where a key would do nothing: Plan leaves out `e`, `t` and `T` on a row that is
  [not a resource](../plugins/plan.md#forgets-moves-imports-and-outputs), and Workspaces leaves out `d` on the current and
  the `default` workspace.
- `!` appears only with pins.
- An open filter hides the bar, because it takes those keys as text.
- Details show the actions for that one resource, without `!`.

### Hint bar

- `Hints()` of the top frame (`sdk.Stackable`) fills it, or `Hints()` of the plugin (`sdk.Hintable`) when there is no
  frame or the frame returns `nil`. Build it from `sdk.HintSet`, so a key reads the same everywhere, and add a
  `sdk.KeyHint` only for a key that the set lacks.
- **It offers only keys that work now**: no `Enter` without a row, no `x` without a sensitive value, no `^p` without a pin.
  With pins and a closed filter, `^p` takes the place of `Space` in a list, so that `q` fits in 80 columns.
  `internal/ui/hints_test.go` presses every hinted key in each state of Plan, State and Outputs, and checks what it does.
- A list, details or a log does not hint the movement keys; the gutter teaches them. A form hints `↑↓ navigate`, and
  Console `↑↓ history` and `PgUp/PgDn scroll`, because the arrows do something else there.
- An alias is never hinted, only its primary key.
- The App adapts the hints, so a plugin returns `q quit` and its own `Esc` as they are. The App writes `q home` in the full
  TUI, adds `Esc back` to an analysis view that covers another view, and leaves out an `Esc` or a `q` that it would ignore
  while terraform runs.
- In a narrow terminal, hints go whole and from the right; `Esc` and `q` go last.

During a load and after an error the bar has these hints:

| View | Loading | Error |
|------|---------|-------|
| Plan, Apply, Init | The log's: `^c cancel`, then `^c quit`, and `Esc back` once terraform is done | Plan: `^r retry`, `q`. Apply: `^r retry`, `Esc cancel`, `l log`. Init: `Enter back`, `Esc back` |
| State, Outputs, Workspaces, Validate, Import | `q` | `^r retry`, `q` |
| Risk, Phantom, Blast Radius | `Esc back` | `^r retry`, `Esc back` |
| Taint, Untaint, Force Unlock | `q` | `^r retry`, `Esc back`; Force Unlock also `q` |

- Once `q` has closed the log of a run, the hints are those of the view below: `q` in Plan, the form's in Init.
- `^r` is left out where a retry cannot help: a plan read from stdin, an applied plan file, also one from Plan, an
  invalid risk threshold, a plan with an error that Risk or Blast Radius could still assess.
- A list that loads again under an open filter hints only `Esc`.

### Text in the content

The content says what happens (`Loading terraform state...`), what failed (`Error: connection refused`) or what to do first
(`Run plan first, then apply changes here.`). Leave the keys to the bars: write no "Press r to retry". Only Home, a question
and Plan's notice to review a new plan name keys.

### Key layers

What a key does decides its form, and its form decides where it shows.

| Layer | Keys | Acts on | Shown in |
|-------|------|---------|----------|
| Terraform actions | Letter; uppercase for the inverse or automatic variant | Cursor row; for `a` and `A`, the whole plan | Actions bar |
| Batch | `!` | Pins | Actions bar |
| Views, from Home | Lowercase letter | Home only | Home's list |
| Views, from anywhere | Uppercase letter | `C` everywhere; `R`, `P`, `B` on Home and the views it lists. Text while the user types | Home's list |
| Interface controls | `Ctrl` and a letter | How the view shows, and reload | Hint bar |
| Navigation and modes | Punctuation and named keys | Where the user is | Hint bar |
| Leave | `q`, `Esc` | Everywhere | Hint bar |

- In a list, `Space` pins and `Enter` opens what the cursor is on. In a form, `Space` changes the field and `Enter` submits
  or opens a picker. Give neither key another meaning.
- A letter acts on the row under the cursor, also when there are pins; only `!` acts on the pins. The extra key tells the
  user that the action reaches several resources, and each letter always means the same.

### Assigned and free keys

Before you use a free key, add it here. The meaning is the short form; [Keys](../reference/keys.md) and each
[feature page](../features/index.md) say what a key does.

| Key | Meaning |
|-----|---------|
| `a` | Plan: apply. Home: Apply |
| `A` | Plan: apply without confirmation |
| `B` | Blast Radius |
| `C` | Context |
| `d` | Delete: State, Workspaces |
| `e` | Edit in the user's editor: State, Plan |
| `g` / `G` | Aliases of `Home` / `End` |
| `i` | Home: Init. Plan, State, Validate, Phantom Changes, Blast Radius: alias of `Enter` |
| `j` / `k` | Aliases of `↓` / `↑` |
| `l` | Log of the run: Plan, Apply |
| `m` | Move: State |
| `n` | Import: State. New: Workspaces. No: question |
| `N` | No: question |
| `o` | Home: Outputs |
| `p` | Home: Plan. After a taint, untaint or import: Plan |
| `P` | Phantom Changes |
| `q` | Close details, go Home, quit |
| `R` | Risk Analysis |
| `s` | Home: State. Workspaces: switch and stay |
| `t` / `T` | Taint / untaint: State, Plan |
| `u` | Force-unlock: State, Plan, on a lock error |
| `v` | Home: Validate |
| `w` | Home: Workspaces |
| `x` | Reveal a sensitive value: the details of Plan and State |
| `y` / `Y` | Yes: question |
| `~` | Home: Console |
| `:` | Command bar |
| `/` | Filter |
| `!` | Batch palette |
| `[` / `]` | Collapse / expand all |
| `Space`, `Enter`, `Esc` | Pin, open, back |
| `Tab` | Command bar: complete the name |
| `←` / `→` | Pan |
| `↑` / `↓`, `PgUp` / `PgDn`, `Home` / `End` | Move |
| `Ctrl+C` | Quit, or stop terraform |
| `Ctrl+h` | Backspace |
| `Ctrl+p` | Pinned rows only |
| `Ctrl+r` | Refresh, retry |
| `Ctrl+s` | Write the view's name to the debug log; not hinted |
| `Ctrl+t` | Tree or flat |
| `Ctrl+u` | Unpin all. Console: clear the input |
| `Ctrl+w` | Wrap |
| **Free** | `b`, `c`, `f`, `h`, `r`, `z`; every uppercase letter not listed |

## Loading and errors

**If the app is doing something, the user sees it. If the user did not ask for it, the app does not do it.** Work that
nobody asked for costs resources, can fail unseen and shows data of unknown age.

- Fetch when the user acts: they open a view, choose a field or press `Ctrl+r`. Do not fetch on the chance that they will,
  and do not refresh in the background.
- Return a `tea.Cmd` for anything that waits. Blocking in `Update` freezes the screen.

### Status

| Status | Meaning | The user sees |
|--------|---------|---------------|
| `sdk.StatusIdle` | No data: not opened yet, or an event dropped it | A placeholder |
| `sdk.StatusLoading` | An operation runs | [The log or a loading text](#loading) |
| `sdk.StatusDone` | Data is available | The content |
| `sdk.StatusError` | The operation failed | [The error](#errors) |

Opening an idle view loads it, and `Ctrl+r` loads a finished or failed one again. When an event drops the data, such as a
plan invalidation, a workspace switch or, in Outputs, a pin change, the view goes idle and the next entry loads it. `Esc`
back to an idle view is an entry too; for Plan it runs `terraform plan`. These load again without an entry:

- State and Outputs with the filter open, and an open analysis view after a plan invalidation.
- State after its own removal or move, even if the user left, unless it shows the error of that change.
- Workspaces after it created or deleted one.

### Loading

| Operation | What the view shows |
|-----------|---------------------|
| `plan`, `apply`, `init` | The log, in a `frames.StreamFrame` |
| Anything else | Text in `sdk.StyleFaintItalic` with the time from a `ui.Timer`, from the start: `Loading workspaces... 4s`. Console and Version show no time |

When the command ends, its result or error takes the place of the log: Plan shows its list, Apply and Init a result screen.
`l` opens the log again in Plan and Apply. A log has no actions bar, because there is nothing to act on.

### Cancellation

What `Esc` does while a view works depends on the work. A cancelled operation can stop halfway or leave a lock, while
cancelling a read only discards its result. Console is the exception: a killed evaluation
[can leave a lock](../plugins/console.md).

| The view | `Esc` on the view itself |
|----------|--------------------------|
| Runs an operation of its own, so it reports `sdk.Busy`: plan, apply, init, a state removal or move, taint, untaint, import, force-unlock, a workspace change | Nothing: it neither leaves nor stops the run |
| Waits for something it reads: the lists of State, Outputs and Workspaces, a Console evaluation, and the request of Risk, Phantom or Blast Radius | Leaves, and cancels the request |

- `App.escIgnored` applies the first row, so a plugin does not check for it. Risk, Phantom and Blast Radius are `Busy` while
  the host plans for them; the App tells them apart because they take a finished plan (`sdk.PlanCompletedHandler`).
- A view that is left during a read drops a result that still arrives. A view that an analysis view covers is not left.
- Terraform gets [one interrupt](../decisions/interrupts-reach-terraform-once.md), whatever the user presses. `StreamFrame`
  handles `Ctrl+C`, and its `Quits` tells the App which keys quit.

What the user sees is in [Leave a view while it works](../reference/keys.md#leave-a-view-while-it-works) and
[Stop terraform with Ctrl+C](../reference/keys.md#stop-terraform-with-ctrlc).

### Errors

- The error takes the place of the content, in `sdk.StyleError`, after `Error: ` or what failed, such as `Apply failed: `.
  If the failed run still has rows to show, as in Risk and Blast Radius, show both, with the hints of both.
- Show terraform's own output. Do not sanitize or summarize it.
- When only a detail fails, keep the list or the details, and show the first line of the error in them. State does so when
  it cannot inspect a resource or reveal a value.
- A lock error in Plan or State shows who holds the lock and since when, with `u force-unlock` in the actions bar.

## Questions

[Keys](../reference/keys.md#answer-a-question) says how every y/n question behaves. In code:

- In a view, ask with a summary of what will change before an action that changes infrastructure or state. Only Plan's `A`
  [skips the question](../plugins/plan.md#what-a-and-a-do).
- Ask from the plugin that runs the action, and only once. `sdk.InputConfirm` asks in the bottom line, `sdk.BatchAction`
  words a question about several resources and lists them, and a `frames.ConfirmFrame` draws the question in the view.
- A view that draws its own question implements `IsConfirming() bool`, and a frame around one that can ask, such as a
  `StreamFrame`, forwards it. The App then ignores `y` until the terminal shows the question whole.
- Show each operand with `sdk.EscapeOperand`, and give terraform the operand itself.
- Wrap a question about the pins in `FollowPins`, which closes it when the pins change.

### Accepted limits on fast input

Do not report these or add code for them:

- **A `y` pressed after a question opens but before it is drawn**, about 17 ms, answers it. Bubble Tea does not say when a
  frame is drawn.
- **A recording can replay differently** when keys were pressed while terraform ran
  ([how](../reference/macro-language.md#recording--record)).

Still a bug, whatever the keys: a change to infrastructure or state whose question never opened, or one run silently
cancelling another.

## Lists and scrolling

In a view that scrolls, the plugin decides which rows exist and where the cursor is, and `ui.ContentPanel`
(`pkg/sdk/ui/content_panel.go`) formats them: it cuts, wraps, pans, marks the cursor row and draws the gutter. Moving through
rows depends on what they mean, which differs per plugin; formatting them is the same everywhere.

| To draw | Call | To move |
|---|---|---|
| A list | `RenderWindow`, with every row. Keep the offset it returns for the next frame | `Move` |
| Text without a cursor, such as details and logs | `RenderText` | `ScrollText` |
| Rows that the plugin windowed itself, as Console does because it wraps its own history | `Render` | |

Ask the panel where a key leads, because only the panel knows how many lines a wrapped row takes.

- Get the movement from `ui.MoveFor`, so that the view lists no movement keys itself.
- Call `ResetItemScroll` when the list is rebuilt, since another item can take the cursor's place.
- Collapsing, filtering, pins and the cursor stay in the plugin. The pan, the wrap toggle and the scroll inside a tall row
  stay in the panel; do not copy them.
- Measure styled text by its display width, never with `len(line)`.

**A list draws no more rows than its pane has**, or the cursor reaches a row that nobody sees:

- Take the list's height from `ui.HeightBudget`. Subtract the lines above the list, such as the filter, from the total
  yourself.
- Cut a line above the list with `ui.FitLine`. A longer one wraps and pushes rows out.

## Speed

- A row's cost must not depend on the rows around it, since a list builds every row each frame. The tree stores each row's
  connectors when it flattens, for this reason. Check a change with
  `go test -run x -bench RenderRows ./pkg/sdk/ui/tree/`.
- The filter runs on every keystroke, with no debounce.
