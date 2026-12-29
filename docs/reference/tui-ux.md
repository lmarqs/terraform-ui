---
layout: default
title: TUI UX Guidelines
parent: Reference
nav_order: 6
seo:
  description: "Design rules for the tfui terminal UI: screen layout, visual patterns, colors, where a key hint goes, and a table of assigned and free keys."
description: "Sets the rules for how a TUI view looks and which key an action takes: layout, colors, hints, key layers and free keys."
audience: "Contributors deciding how a view looks or which key it takes"
---

# TUI UX Guidelines

A key that acts on terraform goes in the actions bar; a key that works the interface goes in the hint bar. A screen shows
only keys that work in it. A new key comes from the [free ones](#assigned-and-free-keys), in the [layer](#key-layers) of what
it does.

What the keys do for a user is in [Keys](keys.md). How a view loads, fails, asks and scrolls in code is in the
[view contract](../development/view-contract.md).

## Layout

```
 Project: my-infra                                                 ╔╦╗╔═╗╦ ╦╦
 Chdir: modules/sa-east-1                                           ║ ╠╣ ║ ║║
 Workspace: default                                                 ╩ ╚  ╚═╝╩
┌────────────────────────────────────────────────────────────────────────────┐
│ :context                                                                   │
└────────────────────────────────────────────────────────────────────────────┘
┌──────────────── State Browser (30/412) [3/30] ─────────────────────────────┐
│ module.networking.aws_vpc.main                                           ▲ │
│ module.networking.aws_security_group.web                                 ┃ │
│ module.compute.aws_launch_template.app                                   ┃ │
│ module.compute.aws_iam_role.app                                          │ │
│ module.storage.aws_s3_bucket.logs                                        ▼ │
│                                                                            │
│ d delete e edit t taint T untaint                                          │
└────────────────────────────────────────────────────────────────────────────┘
 Enter inspect  / filter  Space pin  ^t tree  ^r refresh  q home    terraform
```

| Part | What it shows |
|------|---------------|
| Header, 3 lines | Left: project, chdir and workspace, then `stale` when the state or the configuration changed, and `locked` with who and since when. Right: the logo |
| Command bar | The `:` input with its matches, only while open |
| Top border | View name, `(total)` or `(filtered/total)`, `⌖` with the number of pins, `[cursor/navigable]` |
| Content | The view, with the scroll gutter at its right edge |
| Actions bar | Last line inside the border: the [terraform keys](#actions-bar) |
| Hint bar | One line under the border: the [interface keys](#hint-bar) at the left, the terraform binary's name, faint, at the right |

- Borders separate the parts; there are no separator lines.
- The header is always visible, except when a [question](keys.md#a-terminal-too-small-for-the-question) or a very short
  terminal needs its rows.
- A prompt, a question or a refusal takes the place of the hint bar.

### Standalone layout

`tfui <command>`, such as `tfui plan`, opens one view with minimal chrome: a one-line header, no border, no Home and no
command bar.

```
my-infra › modules/sa-east-1 › production                                  tfui

plugin content fills the screen
...

d delete e edit t taint T untaint

Enter inspect  / filter  Space pin  ^t tree  ^r refresh  q quit        terraform
```

- A key that opens another view does nothing, and a request to open one (`sdk.NavigateMsg`) is refused unless the target
  is a `NavPush` plugin. The steps of a workflow still work: Plan to Apply, State to Taint.
- A view shows only keys that work standalone. The result of a taint, untaint or import offers no `p plan`, and a screen
  with nothing to reload shows no `^r`.
- `Ctrl+r` reloads in place and never opens another view.
- `sdk.DeactivateMsg`, or `Esc` on the last frame, quits when there is no view to return to. `Esc` does not reach the last
  frame [while the view runs its own operation](../development/view-contract.md#cancellation).
- The view is drawn on stderr in the alternate screen, so stdout stays clean for a pipe. The plugin's `Stdout()` is
  written after the view closes.

[Keys](keys.md#a-view-started-as-a-command) describes this mode for a user.

## Data and action plugins

What the user wants from a plugin decides its flow and its main screen.

| Question | Data plugin | Action plugin |
|----------|-------------|---------------|
| What does the user want? | To explore data, and maybe act on items | To run one operation |
| What is the main screen? | A list or tree, which is also the result | A form or a confirmation |
| Does the user act repeatedly? | Yes, on different items | No: configure, run, leave |
| Where does a finished action leave the user? | On the updated list | On a result, one key away from where they came from |
| Examples | State, Plan, Outputs, Validate, Risk, Phantom, Blast Radius | Init, Import, Taint, Apply |

**A data plugin** opens, loads and shows its list. An action key asks, runs and refreshes the list. It acts on the
cursor row, or on the pins through `!` ([ADR-0011](../adr/0011-batch-through-palette-only.md)).

**An action plugin** shows its form or question, runs and shows the outcome:

- Success says what was done and hints only the keys that leave, or that lead to the next step, such as `p plan`.
- An error keeps what the user needs to fix it: Init's `Enter` returns to the filled form, and the others retry with
  `Ctrl+r`.
- A result hints no list keys, such as `/` or `Enter inspect`.
- A successful result offers no second run. A user who wants one opens the plugin again.
- `Ctrl+r refresh` does not appear where there is nothing to refresh.

## Home

- Home opens after the member is chosen, and whenever no view is open.
- The list, in order: Context, State Browser, Plan, Workspace, Console, Outputs, Validate, Init, then the analysis views,
  which read a plan without changing it: Risk Analysis, Phantom Changes, Blast Radius.
- Apply is not listed, because it needs a reviewed plan. `a` opens it.
- A letter opens its view; `↑`, `↓`, `j`, `k` and `Enter` choose from the list.

## Visual patterns

### Borders and boxes

- The content border is square, in the primary color, with the title built into its top line.
- The batch palette and Plan's mode box are rounded boxes, centered in the content area.
- Pickers, errors and confirmations draw in the content area or the bottom line.

### Tree

- A list opens flat; `Ctrl+t` switches to the tree. `tree.SplitTerraform` splits an address at each `module.X`.
- Modules come before resources at each level, both in alphabetical order. Pins do not move a row.
- A module path is never a pin: pinning a module row pins the resources in it.

| Symbol | Meaning |
|--------|---------|
| `├─` | Row with siblings after it |
| `└─` | Last child |
| `│ ` | An ancestor continues |
| `▶` / `▼` | Collapsed / expanded module |
| `[*]` | Pinned; on a module, every resource in it (green) |
| `[-]` | Some of the module's resources are pinned |

A connector is two columns wide.

### Filter line

- It is the first line of the content, above the list, and ends in `█`, the cursor of every input.
- It is drawn only once the list has loaded, and `/` opens it only there.
- Matching uses fzf's FuzzyMatchV2. The flat list sorts by score; the tree keeps its order. In Plan, a
  filter that is exactly an action symbol [selects by action](../plugins/plan.md#filter-by-action) instead.
- In State, a filter also [searches attribute values](../plugins/state.md#find-a-resource-by-value). A row that matches
  only that way has no score and ends in the attribute, such as `(matches id)`.
- Pasted text, or several characters in one key event, is text even when it spells a key, such as `enter` or `left`.

### Scroll gutter

| Symbol | Meaning |
|--------|---------|
| `▲` / `▼` | Top / bottom cap |
| `┃` | Thumb: where the window is |
| `│` | Track |

- It appears only when the content overflows, and spans the content rows, not the blank line or the actions bar.
- The thumb stays between the caps: at the top its first cell is just below `▲`, at the bottom its last is just above `▼`.
- Lines are padded to one width before the gutter, so styled rows do not shift it.
- `[cursor/navigable]` shows whenever the list is drawn, even when it fits. It counts the rows the cursor can reach, so it
  follows the filter and collapsed modules. Details, palettes and logs that cover the list hide it.

### Text styles

| Style | Use |
|-------|-----|
| Bold + Primary | Titles, active keys |
| Faint | Secondary information: types, counts, hints |
| Faint + Italic | Placeholders, loading messages |
| Error, bold | Error messages |
| Success | Pins, successful results |
| Background | Selected row, prompts and refusals in the bottom line |

## Colors

The palette is Dracula, in `pkg/sdk/styles.go`.

| Name | Value | Use |
|------|-------|-----|
| Primary | `#bd93f9` (purple) | Borders, keys, active elements |
| Text | `#f8f8f2` (foreground) | Main content |
| Faint | `#6272a4` (comment) | Secondary information |
| Background | `#44475a` (selection) | Selected row, bottom-line prompts and refusals |
| Success | `#50fa7b` (green) | Pins, successful results, low risk |
| Warning | `#f1fa8c` (yellow) | Medium risk |
| Error | `#ff5555` (red) | Errors, high risk |
| Critical | `#ff79c6` (pink) | Critical risk |
| Create | `#50fa7b` (green) | Plan: resources to add |
| Update | `#f1fa8c` (yellow) | Plan: resources to change |
| Delete | `#ff5555` (red) | Plan: resources to destroy |
| Replace | `#ff79c6` (pink) | Plan: resources to replace |

## Where a hint goes

**A key that acts on terraform goes in the actions bar. A key that works the interface or moves around goes in the hint
bar.** A user sees at once which keys change infrastructure ([ADR-0014](../adr/0014-actions-bar-split.md)).

- Terraform actions are letters, and `!`, which opens them for the pins.
- Interface keys are `Ctrl` and a letter, other punctuation, `Space`, `Enter` and `Esc`, and six letters: `q`, `l log`,
  `x reveal`, `p plan` after an action, and the `y` and `n` of a question.

| Actions bar | Hint bar |
|-------------|----------|
| `d` delete, `e` edit, `t` taint, `T` untaint, `a` apply, `A` auto-apply, `c` plan mode, `m` move, `n` import, `u` force-unlock, `!` batch | `Enter` inspect, `/` filter, `Space` pin, `^t` tree/flat, `^p` pinned/all, `[` collapse, `]` expand, `^r` refresh, `^w` wrap, `^u` unpin all, `:` command, `l` log, `x` reveal/hide, `p` plan after an action, `y`/`n` in a question, `q` home/quit, `Esc` back |

### Actions bar

- The plugin draws it with `ui.RenderActionsBar` and decides when to show it. A plugin without terraform actions, such as
  Outputs, Validate or Version, draws none.
- It is the last line under the content, left-aligned, with a blank line above.
- Each key is a chip: bold white key on `#bd93f9`, label on `#644e84`, one space between chips.
- Its content does not follow the cursor, with these exceptions:
  - Plan leaves out `e`, `t` and `T` on a row that is not a resource (a module, an output change or an action to invoke),
    `a` and `A` for [a plan that cannot be applied](../plugins/plan.md#a-plan-loaded-with--plan), `A` for a destroy plan,
    where it asks as `a` does, and `c` for a plan loaded with `-plan` and with `-json`. A plan without changes and a failed one have only `c`, after `u` on a lock error.
  - Workspace leaves out `d` on the current and the `default` workspace.
- `!` appears only with pins.
- An open filter hides the bar, because it takes those keys as text.
- Details show the actions for that one resource, without `!`.

### Hint bar

- A hint is whole or absent. When the bar is too narrow, hints go from the right, and `Esc` and `q` go last.
- It is always one line and comes from `Hints()`: of the top frame when the plugin has a frame stack (`sdk.Stackable`),
  else of the plugin (`sdk.Hintable`). Build it from `sdk.HintSet`, so a key reads the same everywhere.
- `Hints()` depends on the plugin's status. It never offers a key that does not work: no `Enter`, `Space`, `[` or `]`
  without a row or module to act on, no `x` in details without a sensitive value or while tfui records, no `^p` without
  a pin and a loaded item, no `Space`, `^u` or `x` while a `state rm` or `state mv` runs, no content keys during a load, and
  no `q quit` standalone while a running command makes the app refuse it. `internal/ui/hints_test.go` presses every
  hinted key in each state of Plan, State and Outputs, and checks that it does what its hint says.
- While a view runs its own terraform operation, `Esc` is hinted only when something is open on top of the view, because
  it [does nothing](../development/view-contract.md#cancellation) otherwise. The App leaves the hint out.
- With pins, the lists of Plan and State hint `^p pinned`, or `^p all` in the pinned-only view, in place of `Space pin`:
  the two hints together do not fit an 80-column bar. `Space` still works, and a user with a pin already
  knows it. An open filter has room for both hints.
- A list, details view or log does not hint the movement keys; the scroll gutter teaches them. A form hints
  `↑↓ navigate`, and Console `↑↓ history`, because the arrows do something else there.
- An alias is never hinted, only its primary key.
- `q` reads `q home` in the full TUI and `q quit` standalone.
- Risk, Phantom and Blast Radius, once loaded, hint `Esc back` before `q home` when they cover a view, and only `q home`
  when opened from Home.

During a load and after an error:

| View | Loading | Error |
|------|---------|-------|
| Plan | The log's keys, or `q` once `q` closed the log | `^r retry`, `q`; no `^r` for a plan read from stdin, which cannot be read again |
| State, Outputs, Workspace, Validate, Import | `q` | `^r retry`, `q` |
| Risk, Phantom, Blast Radius | `Esc back` | `^r retry`, `Esc back`; no `^r` for an invalid risk threshold |
| Taint, Untaint | `q` | `^r retry`, `Esc back` |
| Force Unlock | `q` | `^r retry`, `Esc back`, `q` |
| Apply | The log's keys | `Esc cancel`, `l log`; `^r retry` except for a saved plan file |
| Init | The log's keys, or the form's without `Esc` once `q` closed the log | `Enter back`, `Esc back` |

The log's keys are `^c cancel` while terraform runs, `^c quit` after the first press and `Esc back` when it is done. An
open filter over a list that loads again keeps only its `Esc`.

### Inline hints

- Only for a key of one plugin that `sdk.HintSet` has no word for, and never a copy of a bar.
- Written `key action`, two spaces apart, in `sdk.StyleFaintItalic`, beside the element the key acts on.

### Text in the content

The content says what happens (`Loading terraform state...`), what failed (`Error: connection refused`) or what to do
first (`Run plan first, then apply changes here.`). It never names a key: "Press r to retry" belongs in the hint bar.

## Key layers

What a key does decides its form, and its form decides where it shows.

| Layer | Keys | Acts on | Shown in |
|-------|------|---------|----------|
| Terraform actions | Letter; uppercase for the inverse or automatic variant | Cursor row | Actions bar |
| Batch | `!` | Pins | Actions bar |
| Views, from Home | Lowercase letter | Home only | Home's list |
| Views, from anywhere | Uppercase letter | `C` everywhere; `R`, `P`, `B` on Home and the views it lists | Home's list |
| Interface controls | `Ctrl` and a letter | How the view shows, and reload | Hint bar |
| Navigation and modes | Punctuation and named keys | Where the user is | Hint bar |
| Leave | `q`, `Esc` | Everywhere | Hint bar |

- In a list, `Space` pins and `Enter` opens what the cursor is on. In a form, `Space` changes the field and `Enter`
  submits or opens a picker. Give neither key another meaning.
- A letter acts on the cursor row and never on the pins.
- A view never starts with its filter open.
- Every y/n question takes the [same keys](keys.md#answer-a-question).

## Assigned and free keys

Before you use a free key, add it here. The meaning is the short form; [Keys](keys.md) and each
[feature page](../features/index.md) say what a key does.

| Key | Meaning |
|-----|---------|
| `a` | Plan: apply. Home: Apply |
| `A` | Plan: apply without confirmation, except a destroy plan |
| `B` | Blast Radius |
| `c` | Plan mode: Plan |
| `C` | Context |
| `d` | Delete: State, Workspace. Destroy: Plan's mode box |
| `e` | Edit in `$EDITOR`: State, Plan |
| `g` / `G` | Aliases of `Home` / `End` |
| `i` | Home: Init. In a list: alias of `Enter` |
| `j` / `k` | Aliases of `↓` / `↑` |
| `l` | Log of the run: Plan, Apply |
| `m` | Move: State |
| `n` | Import: State. New: Workspace. No: question. Normal: Plan's mode box |
| `N` | No: question |
| `o` | Home: Outputs |
| `p` | Home: Plan. After a taint, untaint or import: Plan |
| `P` | Phantom Changes |
| `q` | Close details, go Home, quit |
| `R` | Risk Analysis |
| `r` | Refresh-only: Plan's mode box |
| `s` | Home: State. Workspace: switch and stay |
| `t` / `T` | Taint / untaint: State, Plan |
| `u` | Force-unlock: State, Plan, on a lock error |
| `v` | Home: Validate |
| `w` | Home: Workspace |
| `x` | Reveal a sensitive value: the details of Plan and State |
| `y` / `Y` | Yes: question |
| `~` | Home: Console |
| `:` | Command bar |
| `/` | Filter |
| `!` | Batch palette |
| `[` / `]` | Collapse / expand all |
| `Space`, `Enter`, `Esc` | Pin, open, back |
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
