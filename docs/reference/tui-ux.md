---
layout: default
title: TUI UX Guidelines
parent: Reference
nav_order: 5
seo:
  description: "Design rules for the tfui terminal UI: screen layout, navigation, key bindings, hints, confirmations and colors, with a map of every key."
description: "Sets the rules every TUI view follows: layout, navigation, key bindings, hints, overlays and colors."
audience: "Contributors adding or changing a view or a key binding"
---

# TUI UX Guidelines

Three rules decide most cases: a terraform mutation is a letter key in the actions bar and everything else goes in the hint bar (§13); the user sees every state the app enters (§5); and the app does no work the user did not ask for (§9). §16 maps every key.

## 1. Layout Structure

```
 Project: ../my-infra                                              ╔╦╗╔═╗╦ ╦╦
 Chdir: modules/sa-east-1                                           ║ ╠╣ ║ ║║
 Workspace: default                                                 ╩ ╚  ╚═╝╩
┌────────────────────────────────────────────────────────────────────────────┐
│ :context                                                                   │
└────────────────────────────────────────────────────────────────────────────┘
┌──────────────── State Browser (30/412) [3/30] ─────────────────────────────┐
│ module.networking.aws_vpc.main                                           ▲ │
│ module.networking.aws_security_group.web                                  ┃ │
│ module.compute.aws_launch_template.app                                   ┃ │
│ module.compute.aws_iam_role.app                                          │ │
│ module.storage.aws_s3_bucket.logs                                        ▼ │
│                                                                            │
│ d delete  e edit  t taint  T untaint                                       │
└────────────────────────────────────────────────────────────────────────────┘
 Enter inspect  / filter  Space pin  ^t tree  ^r refresh  q quit    terraform
```

- **Header** (3 lines): left=Project/Chdir/Workspace, right=ASCII logo. Always visible.
- **Command bar**: bordered `:` input, visible only when active.
- **Content**: bordered box, view title + count embedded in top border.
- **Hint bar**: single hint line (left), binary name right-aligned faint. Shows only UI/navigation keys.
- **Actions bar**: inside the bordered frame, pinned to bottom. Shows terraform mutation keys as button chips.
- **Scroll indicators**: scroll gutter (right edge) + `[cursor/navigable]` counter in title bar.
- **No separators** — borders handle visual separation.

## 1b. Standalone Mode Layout

When invoked as `tfui <command>` (e.g., `tfui plan`, `tfui state`), the TUI runs in standalone mode with minimal chrome:

```
my-infra › modules/sa-east-1 › production                                  tfui

plugin content fills the screen
...
...

d delete  e edit  t taint  T untaint

Enter inspect  / filter  Space pin  ^t tree  ^r refresh  q quit        terraform
```

### Differences from full TUI

| Aspect | Full TUI | Standalone |
|--------|----------|------------|
| Header | 3-line (project/chdir/workspace + ASCII logo) | 1-line (project/chdir/workspace left, tfui right) |
| Border | Content border with title | No border |
| Navigation | `:` command mode, home screen, plugin switching | Disabled |
| `q` key | Close the open sub-view, such as details; from the main view go home, and from home quit | Close the open sub-view; from the main view quit |
| `esc` key | Pop frame / deactivate | Pop frame / quit when at root |
| NavPush | Works (plan→apply, state→taint) | Works identically |
| Output | None | stdout on exit (via `StdoutEmitter` interface) |

### Standalone rendering

- TUI renders on **stderr** (via `tea.WithOutput(os.Stderr)`)
- stdout stays clean for pipe output
- On quit: the plugin's `Stdout()` (`StdoutEmitter`) is written to stdout
- Alt-screen on stderr: terminal restores on exit

### Standalone navigation rules

- `:` command mode: disabled (no inter-plugin navigation)
- `C` (context switch): disabled
- `R`, `P` and `B` (analysis views): disabled
- `q`: clears sub-frames first, then quits
- `DeactivateMsg`, or `Esc` on the last frame, with nothing to return to: quits the app
- `NavigateMsg` to non-NavPush plugins: rejected
- NavPush sub-navigation works normally (plan can push apply, state can push taint)
- `ctrl+r` works as in the full TUI: it reloads or retries the current screen in place and never navigates to another plugin, so a screen with nothing to reload shows no `^r`
- A screen shows only keys that work in standalone: the Done screen of a taint, untaint or import offers no `p plan` in any standalone session, since Plan cannot be opened from there

## 2. Information Architecture

| Location | Content |
|----------|---------|
| Header left | Project (+ pinned count), Chdir, Workspace |
| Header right | ASCII logo (brand identity) |
| Content border title | View name + `(filtered/total)` count + `[cursor/navigable]` position |
| Actions bar (inside frame) | Terraform mutation keys as button chips (purple, §13) |
| Scroll gutter (inside frame) | Scroll position (§4) |
| Hint bar | UI/navigation keys only (from frame's Hints()) |
| Command bar | `:` input with autocomplete matches |

## 3. Keybinding Conventions

### Global keys (work everywhere)
| Key | Action |
|-----|--------|
| `q` | Close the open sub-view, else back to home / quit |
| `:` | Command mode (`:q` quit — guarded during ops, `:q!` force quit) |
| `/` | Filter mode |
| `C` | Context dashboard (plugin switch) |
| `R`, `P`, `B` | Risk, Phantom Changes, Blast Radius, from Home and the views its menu lists; `Esc` returns to the view below |
| `Esc` | Exit sub-state (filter, detail, overlay) |
| `ctrl+c` | Quit; a running terraform is interrupted and tfui waits for it to stop (`ctrl+c` again forces). Over a running log it cancels terraform instead ([Cancellation](#cancellation-in-streamframe)) |
| `ctrl+s` | Write the active view's name to the debug log (hidden) |

An open filter takes every key except `ctrl+c` and `ctrl+s`, and so does Console.

An analysis view covers the view it was opened from and leaves it as it is, a load in progress included:

- `Esc` returns to that view without running terraform again, with its pins, details and form fields. If the workspace or chdir changed meanwhile, the view loads again.
- `R`, `P` or `B` in another analysis view replaces it over the same view. In its own view the key does nothing.
- `q`, `C` or a command that replaces the view, such as `:state`, leaves both. It cancels what the covered view was loading and closes its sub-views, such as details or a confirmation, so the next entry starts on its main view.
- `:workspace` and `:chdir` open over the analysis view and keep both below them: `Esc` returns to the analysis view, and `Enter` on a workspace or chdir does too. So does the key of that analysis view, instead of opening it a second time. `s` in the workspace picker switches and stays in the picker.
- The keys do nothing in views the menu does not list, such as Apply's confirmation. While an operation that keeps its plugin busy runs, such as a plan, an init or a workspace change, the status bar says why the view does not open. A load that does not make its plugin busy, such as State's list, the workspace picker's list or Validate, does not refuse them; a plan the view then starts waits for that load to release the directory lock.

Opening a view that is already in the return path, by any key or command, goes back to it and closes the views above it. `Esc` from it leads where it did before. Directly below an analysis view, the view is as it was, with its pins, details and form fields. If it failed, or if its plan is outdated by a change of the state or the configuration, opening it runs it again, which `Esc` does not. Changed pins do not outdate a plan: `ctrl+r` plans with them. Plan also reads the risk policy again.

A key acts on what was on the screen when it was pressed. A request to leave a view, open another, open the editor, show a prompt or say why a batch did not start belongs to the view, details or confirmation that took the key. If that closes, a prompt or the command bar opens, the chdir or workspace changes, or the view starts a terraform operation before the App handles the request, the request is dropped. A chdir chosen in the picker counts only while the picker is open. A pin counts until a chdir or workspace change. A change of chdir or workspace also closes an open prompt, because the prompt names a resource of the old one. A workspace that terraform has already selected always reaches the App.

Every other key, and the layer it belongs to: §16.

### Movement keys

The movement keys work the same in every list, details view and log:

| Key | Moves |
|-----|-------|
| `↓` / `↑`, `j` / `k` | down / up by one |
| `PgDn` / `PgUp` | down / up by a page |
| `Home` / `End`, `g` / `G` | to the first / last row |

- In a list they move the cursor; in a details view or a log they scroll. They stop at the first and the last row.
- A page is the lines the view last had for its rows, so it follows the terminal size and the lines a filter takes. It never leaves a gap between the old screen and the new one, with wrap on or off: a list moves by the whole items that fit, at least one.
- `↓` / `↑` and `PgDn` / `PgUp` first scroll inside a selected item taller than the view, and the selection stays on it. Its first visible line is the one drawn as selected. `PgUp` enters such an item from below at its last line; the other keys enter it at its first, except `End` on the last item.
- An open filter keeps its keys: `↑` and `↓` move by one, the letters are typed and the other movement keys do nothing. In a y/n question they scroll the resources it lists, and do nothing when it lists none. A text prompt takes `g`, `G`, `j` and `k` as text and ignores the rest. Forms and the Home menu take `↑`, `↓`, `j` and `k` only. In Console, `↑` and `↓` recall expressions and `PgUp` and `PgDn` scroll the output.
- An action that an inspect frame binds to `j`, `k`, `PgDn`, `PgUp`, `Home` or `End` runs instead of the movement. `↓`, `↑`, `g` and `G` always scroll.
- The hint bar of a list, details view or log does not show them (§13).

A view maps a key with `ui.MoveFor` (`pkg/sdk/ui/move.go`) after its filter and before its own keys, so it never lists movement keys itself.

## 4. Visual Patterns

### Borders
- Content: `lipgloss.RoundedBorder()` with primary purple foreground
- Title embedded in top border line (manual construction): `View Name (filtered/total) [cursor/navigable]`
- Overlays: rounded border, centered via `lipgloss.Place()`

### Tree connectors (2-char width)
```
├─  (branch, has siblings after)
└─  (last child)
│   (ancestor continuation)
```

### Scroll Indicators
| Symbol | Meaning |
|--------|---------|
| `▲` | Gutter top cap (more content above) |
| `┃` | Gutter thumb (viewport position) |
| `│` | Gutter track (scrollable area) |
| `▼` | Gutter bottom cap (more content below) |

Gutter rules:
- Only appears when content overflows the viewport
- Spans content rows only (not the blank separator or actions bar)
- The thumb stays within the track between the caps: at the top its first cell is just below `▲`, at the bottom its last cell is just above `▼`
- Lines are padded to a consistent width before appending gutter characters (prevents misalignment with styled rows)
- `[cursor/navigable]` counter visible in the title bar whenever the list is drawn (even when content fits); details, palettes and logs that cover the list hide it
- Counter reflects navigable items (respects tree collapse state and filter)

### Other Indicators
| Symbol | Meaning |
|--------|---------|
| `*` (green) | Pinned |
| `▶` | Collapsed branch |
| `▼` | Expanded branch |
| `█` | Cursor in input field |

### Text styles

Colors are the §11 palette.

| Style | Usage |
|-------|-------|
| Bold + Primary | Titles, active keys |
| Faint | Secondary info (types, counts, hints) |
| Italic + Faint | Placeholder text, loading messages |
| Error | Error messages |
| Success | Pin indicators, confirmations |
| Background | Selected row highlight, header and hint bar background |

## 5. State Transitions & Loading

### Core Principle: Honest Feedback

The user must always know what the app is doing. Every state the app enters must be visible, explicit, and traceable to a user action. No invisible work, no silent failures, no background magic.

**The rule: if the app is doing something, the user sees it. If the user didn't ask for it, the app doesn't do it.** Opening a view asks for its data for as long as the user stays in it: when an event drops that data, the view loads it again and shows that it does ([State Lifecycle](#state-lifecycle)).

### Loading States

When the user triggers an async operation (opens a plugin, selects a field that requires I/O, runs a command), the app transitions through:

```
User Action → Loading → Done (or Error)
```

The user sees every step.

#### Visual Treatment

| Operation | What the user sees |
|-----------|-------------------|
| Streaming terraform command | `StreamFrame` — real-time log output with auto-scroll, scroll gutter |
| Non-streaming async (workspace list, etc.) | Faint italic text with elapsed time: `"Loading workspaces... 4s"` |

#### Terminal size

`"Loading..."` is the pre-first-frame placeholder only: it covers the gap before
the terminal reports its size. A terminal that reports an unusable size — a PTY
allocated without a winsize sends 0x0 — renders at a conventional 80x24 instead,
because the work behind the view is already done by then and honest feedback
means showing it.

`StreamFrame` (`pkg/sdk/frames/`) is the standard treatment for `plan`, `apply`, and `init`. It:
- Auto-scrolls to the bottom as lines arrive
- Pauses auto-scroll on any upward movement: `↑`, `k`, `PgUp`, `Home` or `g`
- Resumes auto-scroll on `End` or `G`, which jump to the bottom; `↓`, `j` and `PgDn` leave it as it is
- Stays on screen after the command finishes (success or error)
- On success: the plugin auto-navigates to its result view (plan tree, apply done state, init deactivates); the log remains accessible via `l`
- On error: plugin shows its error view; the log remains accessible via `l`

Non-streaming operations (e.g., workspace list fetch) continue using `sdk.StyleFaintItalic` with elapsed time.

#### Cancellation in StreamFrame

`plan`, `apply` and `init` behave alike. Terraform gets one interrupt
([ADR-0023](../adr/0023-interrupts-reach-terraform-once.md)).

- `^c` (first press): interrupts terraform (graceful shutdown); hint changes to `^c quit`
- `^c` (second press): opens `ConfirmFrame` overlay — "Terraform is still stopping. Quit tfui? tfui then waits for terraform; Ctrl+C there forces the exit and may leave infrastructure in a partial state. (y/n)"
  - `y` or `^c` → quits tfui, which waits for terraform to stop
  - `n` or `Esc` → dismisses overlay, returns to log
  - The log keeps arriving behind the question, and the end of the command closes it
- With a prompt, the command bar or an overlay open over the log, and on a finished log, `^c` quits

#### Hint Bar & Actions Bar During Streaming

- **Hint bar**: `^c cancel` while running; `^c quit` after the first press; `Esc back` when done
- **Actions bar**: not rendered (no content to act on during execution)

Never show content-dependent hints during loading — there's nothing to navigate or act on. Showing unavailable keys is lying to the user.

#### State Lifecycle

Every plugin that does async work follows this lifecycle:

```go
StatusIdle    → no data: not opened yet, or an event dropped it
StatusLoading → async operation in flight (user sees loading text)
StatusDone    → data available (user sees content)
StatusError   → operation failed (user sees error)
```

The usual transitions:
- `Idle → Loading`: user activates the plugin or triggers a command
- `Loading → Done`: async response arrives
- `Loading → Error`: async response is an error
- `Error → Loading`: user presses `ctrl+r` to retry
- `Done → Loading`: user presses `ctrl+r` to refresh

Leaving state, outputs or validate while a list, details or diagnostics load abandons the request, unless an analysis view only covers them, and a result that still arrives is dropped. The next entry shows the list, loading it when there is none; validate runs again. A running plan goes on in the background after `q`.

Some events drop a view's data while no key asks for it again. These views then load on their own:

- **State with its filter open** reloads after a plan invalidation, a cleared lock, or a chdir or workspace switch. The user is already in the list, so no entry would load it. While a mutation runs, the reload waits for its end.
- **State after a mutation** (`state rm` or `state mv` from the view) reloads when the mutation succeeds, even if the user left with `q`. A failed mutation shows its error instead, and the next entry or `ctrl+r` reloads. If one of the events above dropped the list while the mutation ran, its end reloads the list whether it succeeded or failed.
- **Outputs with its filter open** reloads after any context change, a pin change included.
- **A view that an analysis view covered**, such as State, Outputs, Validate or Plan, loads when `Esc` uncovers it if a context switch or another event left it `Idle` meanwhile. For Plan that runs `terraform plan`.

With the filter closed and no mutation running, the events of the first and third items only drop the data, and the next entry loads it. A pin change never drops State's list.

### Error States

- Floating modal overlay with error detail (not inline text that might be missed)
- Hints: by view, see [Hint bar rules](#hint-bar-rules); a lock error adds `u force-unlock` to the actions bar
- Error message is the raw terraform output — don't sanitize or summarize

### Other Transitions

- **Context required**: modal overlay prompting selection
- **Destructive ops**: confirmation modal with summary of what will change
- **Stale data**: prompt before destructive operations on data older than threshold

## 6. Filtering

| Aspect | Flat mode | Tree mode |
|--------|-----------|-----------|
| Algorithm | fzf FuzzyMatchV2 | fzf with score threshold (len*17) |
| Sorting | By score (best first) | Preserves hierarchy order |
| Input chars | Alphanumeric + `_` `-` `.` `+` `~` `/` | Same |
| Space key | Pin selected item | Pin selected item |
| Results | Flat list | Auto-expanded tree showing matches |
| Toggle | `ctrl+t` switches to tree | `ctrl+t` switches to flat |

### Filter rules
- An open filter takes every key except `ctrl+c` and `ctrl+s`, so `q`, `C`, `R`, `P`, `B` and `:` do not leave or switch views
- The plan and state filters accept only `a-z A-Z 0-9 _ - . + ~ /` as text; the outputs filter accepts any printable ASCII character except `/`
- In the plan and state filters, `[` and `]` collapse and expand the tree
- `/` opens a filter only where its line is drawn: once the list has loaded, and in plan only when there are changes
- Pasted text, or several characters that arrive as one key event, is filtered to the same set and applied to the query once; its characters never trigger shortcuts, even when they spell one (`enter`, `left`)
- `Esc` exits filter mode
- The result of background work never closes a filter the user is typing in: the filter keeps its text and the keys while the rows under it change. Only the error of the current operation, which replaces the list, closes it
- In the plan and state filters, `Enter` inspects (leaf) or expands (branch); the outputs filter ignores it
- Backspace on empty: stays in filter mode (doesn't exit)
- Filter bar renders at the **top** of the list (above items, below any header)

## 7. Tree Navigation

- Default view: **flat** (fzf ranked list)
- `ctrl+t`: toggle to **tree** (hierarchical with expand/collapse)
- Tree builds from `SplitTerraform()` which splits on `module.X` boundaries
- Pinned items/groups float to top within their sibling level
- `Space` on a module row pins every resource beneath it, collapsed or not — a module path is never itself a pin target. The row shows `[*]` when all are pinned, `[-]` when some are; pressing `Space` on a `[-]` row completes the group rather than clearing it
- Filter in tree mode auto-expands all branches to reveal matches

## 8. Modal/Overlay Pattern

- Render: centered box with `lipgloss.RoundedBorder()` via `lipgloss.Place()`
- Full screen replacement while active (content not visible behind)
- Captures ALL input — nothing passes through to plugins
- `Esc` or completion action dismisses
- Hint bar shows overlay-specific hints
- Used for: chdir picker, error display, confirmations

## 9. Picker Frame Pattern

A picker is an inline selection frame pushed onto a plugin's own stack. It replaces navigating away to a separate plugin — the user stays in context, `esc` pops back, and selection auto-pops to the parent frame.

### Core Principle: No Magic Behavior

Every action the app takes must be a direct, visible result of something the user did. The app never fetches data speculatively, never pre-loads behind the user's back, never does work the user didn't ask for. Reloading the view the user is in is not one of these ([State Lifecycle](#state-lifecycle)).

**Magic behavior** = the app doing something without the user triggering it. Examples:
- Fetching workspace list on `Activate()` before the user selects the workspace field
- Pre-loading data "in case" the user might need it
- Background refreshes that silently update cached state
- Invisible network calls that consume resources and may fail silently

**Explicit behavior** = every side effect traces back to a user action. Examples:
- User selects "Workspace" → app fetches workspace list → shows loading → shows picker
- User presses `ctrl+r` → app refreshes data
- User opens a plugin → app loads that plugin's data (because they asked for it)

This means a picker with async items shows a loading state — that is honest UX. The user triggered the action, they see the consequence. A brief "Loading..." is better than hidden background magic that may silently fail, waste resources, or produce stale data the user never asked for.

### Two Picker Flavors

| Flavor | Items source | On select | User sees |
|--------|-------------|-----------|-----------|
| **Sync** | Already in memory (config, static list) | Push picker frame immediately | Instant list |
| **Async** | Requires I/O (terraform CLI call) | Kick fetch → loading text → push picker on response | `"Loading..."` → list |

Both share the same picker frame once items are available. The difference is only in _when_ the fetch happens — always as a direct result of the user's action, never speculatively.

For async pickers, the loading state follows §5 exactly:
- Form field value changes to faint italic loading text (e.g., `"Loading workspaces..."`)
- Hint bar reduces to `Esc back` only
- Picker frame pushes when data arrives
- On error: field shows error, `^r` retries

### Behavior Contract

| Input | Action |
|-------|--------|
| [Movement keys](#movement-keys) | Move cursor |
| `Enter` | Confirm selection → emit event → auto-pop frame |
| `esc` | Cancel → pop frame (no event emitted) |
| `q` | Same as esc |

### Visual Design

```
▸ modules/vpc          ← cursor (StyleSelected)
  modules/ecs
  modules/rds
```

- `▸` prefix on the first visible line of the cursor item, rendered with `StyleSelected`
- Two-space indent on non-cursor items
- `ContentPanel.RenderWindow` windows the list; the picker always wraps, so a long path shows whole
- No title inside the frame (the content border shows the parent plugin name)

### Hints

```go
[]sdk.KeyHint{
    {Key: "Enter", Description: "select"},
    {Key: "esc", Description: "back"},
}
```

### Implementation

```go
// Sync picker — items already available:
func (p *Plugin) openChdirPicker() tea.Cmd {
    frame := newPickerFrame(p.members, p.current, func(selected string) tea.Cmd {
        // emit event, update state
    })
    p.stack.Push(frame)
    return nil
}

// Async picker — items require I/O:
func (p *Plugin) openWorkspacePicker() tea.Cmd {
    svc := p.svc
    return func() tea.Msg {
        // User triggered this — fetch is a direct consequence
        items, err := svc.WorkspaceList(context.Background())
        return workspaceListMsg{items: items, err: err}
    }
}

func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
    switch msg := msg.(type) {
    case workspaceListMsg:
        if msg.err != nil { /* show error */ }
        frame := newPickerFrame(msg.items, p.current, p.onSelect)
        p.stack.Push(frame)
    }
    return p, nil
}
```

### Anti-patterns

- **Background pre-loading** — fetching data the user didn't ask for. Magic behavior: invisible side effects, wasted resources, stale data. Load when the user acts, not before.
- **Navigate away to a different plugin** — breaks back navigation, loses parent context
- **Block in OnSelect callback** — the callback returns a `tea.Cmd`, never blocks the UI thread
- **Speculative caching** — caching "in case" the user opens a picker. Only cache if the user has already seen the data and it's still valid.

## 10. Home Screen

- Shows after chdir selection (or when no plugin active)
- Plugin list: Context, State Browser, Plan, Workspace, Console, Outputs, Validate, Init, then the analysis plugins that read a plan without changing it (Risk Analysis, Phantom Changes, Blast Radius). Apply is not listed; `a` activates it
- Current chdir visible in header
- Direct key activation (press letter) or j/k + Enter
- Context plugin in the list (accessed via `C` or `:context`) — manages Project + Chdir + Workspace

## 11. Color Palette (Dracula)

| Name | Value | Usage |
|------|-------|-------|
| Primary | `#bd93f9` (purple) | Borders, keys, active elements |
| Text | `#f8f8f2` (foreground) | Main content |
| Faint | `#6272a4` (comment) | Secondary info |
| Background | `#44475a` (selection) | Header and hint bar background, selected rows |
| Success | `#50fa7b` (green) | Pins, confirmations |
| Error | `#ff5555` (red) | Error text |
| Warning | `#f1fa8c` (yellow) | Risk indicators |
| Create | `#50fa7b` (green) | Plan: resources to add |
| Update | `#f1fa8c` (yellow) | Plan: resources to change |
| Delete | `#ff5555` (red) | Plan: resources to destroy |
| Replace | `#ff79c6` (pink) | Plan: resources to replace |

## 12. Plugin View Contract

Every plugin's `View(width, height)` must:
- NOT include its own title (title goes in the content border)
- NOT add padding (the bordered box handles spacing)
- Return pure content that fills the available space
- Handle empty state gracefully (show informative placeholder)
- MAY render an actions bar at the bottom (see §13) using the SDK `ActionsBar` primitive
- MAY include plugin-specific contextual hints (see §13)

### Scrollable content: split by axis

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
│  Actions bar (sibling — not owned by the panel)       │
└───────────────────────────────────────────────────────┘
  Hint bar (footer — outside border)
```

Layers stack vertically, and each keeps to its own rows: a component never draws into a sibling's or a parent's space.

**When it applies.** Every component that renders scrollable content: a tree, a flat list, a detail or inspect view,
a log tail. A static view, such as a status message or a 3-line summary, has no axis to split. A new vertical
paradigm (virtual scroll, pagination, an auto-scrolling log) puts its logic in the plugin and passes the panel
pre-windowed rows.

**The panel promises:**

- ANSI-safe truncation, horizontal scrolling (pan left/right) and wrapping, never breaking an escape sequence
- the pan offset is shared by every row but clamped per row to `max(0, min(offset, rowWidth - viewWidth))`, so a row
  shorter than the offset shows its tail, or its whole text when it fits, and the cursor row is never blank
- wrapping and panning cut by display cells on grapheme boundaries, so a wide character, flag, ZWJ sequence or base with its
  combining marks is kept whole or dropped whole
- the scroll gutter when content overflows the viewport
- cursor row highlighting with the caller's style
- with `RenderWindow`, the cursor row's first line is drawn whenever the cursor is within the rows, until
  `Move` moves the window down a cursor block taller than the view, with wrap on or off
- content width = total width minus the gutter budget

**The panel has three input paths:**

- `Render` takes `ui.RenderParams` and draws no cursor: the pre-windowed visible rows, the size, the total item count
  for the gutter thumb's proportion, and the window's offset in the full list for the gutter's position. With wrap on
  it wraps within the slice and counts rows for the gutter. Console, which wraps its own history, uses it.
- `RenderText` takes every row of a text without a cursor and the display line to start from, and returns the line it
  started from and the last one that a scroll reaches. `ScrollText` says where a movement leads. When wrap or the width
  changes, the row at the top stays there. The Plan and State detail views, the inspect view, the stream view and the list
  of a question use it. The last one sets `MarkWraps`, which ends each row that continues in `↵`.
- `RenderWindow` takes `ui.RenderWindowParams`: every row, the cursor and `CursorEnd`, one past the cursor's block
  (such as a row and its detail rows), the size, and the offset it returned last frame. It picks the window, clips it
  and places the gutter thumb, in rows with wrap off and in wrapped lines with wrap on. The offset it returns is the
  window's top row in both modes, so a wrap toggle or a resize never reads it in the wrong unit. With wrap off its
  output equals windowing in the plugin and calling `Render`. Every list uses it: Plan, State, Workspace, Risk, Blast
  Radius, Phantom, Validate, Output and the chdir picker ([#159](https://github.com/lmarqs/terraform-ui/issues/159)).

**The panel measures every move.** `Move(move, pos, count, blocks)` returns the item a movement leads to in the list
`RenderWindow` last drew. `blocks` holds one `ui.Block`, the rows of an item, per item, recorded while the plugin builds
its rows; it is nil when every item takes one row. Only the panel knows how many lines a wrapped row takes, so a plugin
never computes a page itself.

- A page counts display lines, and goes only as far as the new window still touches the old one. It moves by at least
  one item.
- While the cursor's item is taller than the window, `Move` scrolls inside it and returns the same item
  ([#170](https://github.com/lmarqs/terraform-ui/issues/170)). `ResetScroll` clears that scroll and the
  pan, `ResetItemScroll` only that scroll: a list calls it when it rebuilds, since another item can take the cursor's place.
- A view that lends such an item the lines of its summary passes the usual height as `PageHeight`, because the next
  frame may not have those lines.

**A list draws no more rows than the pane has.** `ui.HeightBudget(total, deductions...)` takes `total`, the lines from
the list's first row to the bottom of the pane, and the lines drawn under the list. The caller subtracts what is above
the list, such as the filter line, from `total` itself. That line takes one row: `ui.FitLine` cuts the start of a longer
one, and the start of a long address in the Plan and State details, because the frame would wrap it and push rows out. A list keeps three rows at the cost of what is under it, never
more than `total`, so the cursor never reaches a row that is not drawn. The Plan and State list and detail views also
cut their content with `ui.ClipHeight`, so a standalone run, which draws no frame, does not lose its top rows.

**The plugin owns:**

- domain-aware traversal: collapse state, pin filtering, fuzzy scoring
- viewport windowing for `Render`: which items show, given the cursor and the data; with `RenderWindow`, keeping the
  returned offset and passing it back
- the cursor: position, bounds, collapse-aware movement
- the height budget: the space left after its sibling elements

Plan and State delegate the traversal, the cursor, the list's offset and the detail scroll to
[`pkg/sdk/browser`](../development/architecture.md#overlays-input-and-frames).

**Rules for the panel**, each keeping it composable:

- No lifecycle. It has no Init/Update/View cycle; it renders when called and handles keys only when delegated, so a
  caller can place its output beside any sibling.
- Rows in, lines out. It never reorders, filters or collapses rows; `RenderWindow` only picks which lines of the
  given rows show.
- State only where every caller agrees. It holds the horizontal offset, the wrap toggle and the scroll inside an
  oversized cursor block, which mean the same for every caller; the block scroll is measured in wrapped lines only the
  panel knows. Other vertical state stays with the plugin because its meaning varies (tree offset, flat cursor, detail
  scroll), and the offset `RenderWindow` returns is the plugin's to store.

**Anti-patterns:**

- byte-level width math on styled content (`len(line)` instead of visual width)
- one viewport or component owning both scroll axes, which leaves plugins fighting its lifecycle for domain-specific
  vertical behavior
- making callers replicate horizontal state and pan or wrap toggling
- domain-specific rendering, such as tree connectors, inside the panel
- a component reaching into a sibling's rendering space

## 13. Hint Placement Rules

### Three layers

| Layer | Location | Content | Source |
|-------|----------|---------|--------|
| **Actions bar** | Inside bordered frame (bottom, pinned) | Terraform mutation keys as button chips | Plugin's `View()` using SDK `ActionsBar` primitive |
| **Hint bar** | Bottom line, outside the border | UI/navigation keys only | `Frame.Hints()` (Stackable) or `Plugin.Hints()` (Hintable) |
| **Inline hints** | Inside plugin view | Plugin-specific contextual keys not in standard vocabulary | Hardcoded in `View()` near relevant content |

### The split rule

**A letter key is a terraform action and goes in the actions bar; every other key (ctrl+key, punctuation, `Space`, `Enter`, `Esc`) goes in the hint bar. `q` is the one letter in the hint bar.**

The modifier (`^`) is the visual signal. Users don't need to memorize categories — they just look at whether there's a `^` prefix or not.

| Actions bar (terraform mutations) | Hint bar (UI/navigation) |
|-----------------------------------|--------------------------|
| `d` delete | `Enter` inspect |
| `e` edit | `/` filter |
| `t` taint | `Space` pin |
| `T` untaint | `^t` tree/flat |
| `a` apply | `^r` refresh |
| `A` auto-apply | `^w` wrap |
| `m` move | `^p` pinned filter |
| `n` import | `^u` clear pins |
| `u` force-unlock | `:` command |
| `!` batch | `q` quit |
| | `Esc` cancel |

### Actions bar rules
- SDK rendering primitive — plugins own placement and visibility
- Pinned to bottom of the available frame space
- Blank line separator between scrollable content and actions bar
- Styled as two-tone button chips: bold white key on purple (`#bd93f9`), label on muted purple (`#644e84`), single space between buttons
- Left-aligned (matches content indent)
- Static per frame — content does NOT change based on cursor position, except that Plan leaves out `e`, `t` and `T` on a row that is not a resource (a module, an output change or an action to invoke), and `a` and `A` for [a plan that cannot be applied](../plugins/plan.md#a-plan-loaded-with--plan)
- Not rendered when plugin has no terraform actions (output, validate, version, etc.)
- `!` batch appears only when pins > 0
- Hidden while a filter is open, because the filter takes those keys as text
- In inspect/detail frame: shows single-item actions for the inspected resource

### Hint bar rules
- Shows only UI/navigation keys from `HintSet` vocabulary
- Does NOT show `↑↓ navigate` (scroll indicators teach this implicitly)
- MUST be state-aware: return different hints per plugin status
- Done state: full UI navigation set for that plugin
- Loading and error states, where `q` reads `q home` in the full TUI and `q quit` standalone:

  | View | Loading | Error |
  |------|---------|-------|
  | plan | The log's keys (`^c cancel`), or `q` once `q` closed the log | `^r retry`, `q`; no `^r` for a plan read from stdin, which cannot be read again |
  | state, outputs, workspaces, validate, import | `q` | `^r retry`, `q` |
  | risk, phantom, blast radius | `Esc back` | `^r retry`, `Esc back`; no `^r` for an invalid risk threshold |
  | taint, untaint | `Esc back` | `^r retry`, `Esc back` |
  | force-unlock | `Esc back`, `q` | `^r retry`, `Esc back`, `q` |
  | apply | The log's keys | `Esc cancel`, `l log`; `^r retry` except for a saved plan file |
  | init | The log's keys | `Enter back`, `Esc back` |

  An open filter over a list that loads again keeps only its `Esc`
- Once loaded, risk, phantom and blast radius hint `Esc back` before `q home` when they cover a view; opened from Home they hint only `q home`
- Never show keys that don't work in the current state: no `Enter`, `Space`, `[` or `]` without a row or module to act on, no pin keys while a `state rm` or `state mv` runs, and no `q quit` in standalone while a running command makes the app refuse it. `internal/ui/hints_test.go` presses every hinted key in each state of plan, state and outputs, and checks that it does what its hint says

### Inline hint rules
- ONLY for plugin-specific keys with no `HintSet` equivalent
- NEVER duplicate the hint bar or actions bar
- Format: terse `key action` separated by double-space, styled with `sdk.StyleFaintItalic`
- Position: near the UI element they act on (proximity = comprehension)

### View content (NOT hints)
- State messages: "Loading terraform state...", "Running terraform plan..."
- Error detail: "Error: connection refused"
- Guidance: "Run plan first to analyze risk..."
- NEVER mix keybinding text with content ("Press r to retry" is wrong)

### Interface implementation
- Stackable plugins: hints come from `Frame.Hints()` on the active frame
- Non-stackable plugins: implement `Hintable` interface with `Hints() []KeyHint`
- Both must return state-appropriate hints (check plugin status in the method)
- Actions bar rendered by plugin `View()` using the SDK `ActionsBar` component

## 14. Performance

- Virtual scrolling: the panel draws only the visible window, but a list builds every row's text each frame, since
  with wrap on only the panel knows which rows fit. A row's cost must not depend on the rows around it: the tree
  stores each row's connector columns when it flattens, so rendering does not search for a row's ancestors. The cost
  of building every row grows linearly with the row count, in one expanded module and in a balanced expanded tree:
  `BenchmarkRenderRows_OneModuleWithManyLeaves` and `BenchmarkRenderRows_Balanced` in `pkg/sdk/ui/tree` build every
  row at 1,000, 5,000 and 20,000 rows, and reproduce with `go test -run x -bench RenderRows ./pkg/sdk/ui/tree/`
- Tree flatten: O(visible nodes), not O(all nodes)
- Filter: runs on every keystroke, with no debounce
- State load: show elapsed time indicator after 2s
- Context discovery: cache results, don't re-discover on every overlay open

## 15. Plugin UX Models

Plugins fall into two archetypes based on what the user is trying to accomplish. The archetype determines the flow, the "home state," and how results are presented.

### Data plugins (browse & act)

**Intent:** The user wants to explore data and optionally act on items.

**Home state:** A list/tree of items (always present after loading).

**Examples:** state, plan, output, validate, risk, phantom, blast-radius

**Flow:**
```
Activate → Loading → List/Tree (home state)
  ├── ↑↓ navigate, / filter, Enter inspect, Space pin
  ├── Action key (d, t, m, n) → confirmation → execute → refresh list
  └── ctrl+r → reload data
```

**Characteristics:**
- The user lingers here — this is a workspace
- Results (the list) ARE the home state
- Actions are targeted (cursor item or pinned set via `!`)
- After an action completes, stay on the list (updated)

### Action plugins (configure & execute)

**Intent:** The user wants to perform a one-shot operation.

**Home state:** A configuration form (the thing the user tweaks before executing).

**Examples:** init, apply (when entered from plan)

**Flow:**
```
Activate → Form (home state)
  ├── Configure fields
  └── Submit → Loading → Result (transient)
       ├── Success → auto-return to origin (one-shot is done)
       └── Error → Enter acknowledges → back to form (pre-filled for retry)
```

**Characteristics:**
- The user doesn't linger — they configure, execute, and leave
- Results are transient feedback, not a destination
- Success means the user's intent is satisfied — don't force them to dismiss a "done" screen
- Error means the user needs to fix something — return them to the form with context preserved
- `Enter` on error = "I've seen this, let me fix it" (acknowledge semantics)

### Choosing the archetype

| Question | Data plugin | Action plugin |
|----------|-------------|---------------|
| Does the user return here to browse? | Yes | No |
| Is the result the content itself? | Yes | No (result is feedback) |
| Does the user act repeatedly? | Yes (on different items) | No (one-shot, then leave) |
| After success, should user stay? | Yes (more items to explore) | No (intent satisfied) |

### UX anti-patterns for action plugins

- Lingering on a "success" screen (user must dismiss manually)
- "Re-run" as a concept (if they want to re-run, they'll re-enter the plugin)
- Showing content-navigation hints (↑↓, /, Enter inspect) on a result message
- Using `ctrl+r refresh` when there's nothing to refresh (init has no data to reload)

## 16. Keybinding Reference Map

### Design layers

| Layer | Keys | Scope | Shown in | Examples |
|-------|------|-------|----------|---------|
| Terraform verbs | bare letter (lowercase, or uppercase for the inverse/auto variant) | cursor resource | **Actions bar** | `d` delete, `t` taint, `T` untaint, `e` edit, `m` move, `n` import, `u` force-unlock, `a` apply, `A` auto-apply |
| Batch | `!` | pinned set | **Actions bar** | `!` batch palette |
| Plugin switches (home) | bare lowercase | home screen only | — (home menu) | `s` state, `p` plan, `a` apply, `w` workspace, `o` output, `v` validate, `~` console, `i` init |
| Plugin switches (global) | bare uppercase | Home and the views its menu lists (`C`: anywhere) | — | `C` context, `R` risk, `P` phantom, `B` blast radius |
| Interface controls | ctrl+key | view modes, reload | **Hint bar** | `ctrl+t` tree, `ctrl+w` wrap, `ctrl+r` refresh, `ctrl+p` pinned, `ctrl+u` unpin all |
| Navigation & modes | non-alpha / punctuation | navigation, mode triggers | **Hint bar** | `/` filter, `[` collapse, `]` expand, `:` command, `Space` pin, `Enter` inspect |
| Leave | `q` / `Esc` | universal | **Hint bar** | `q` close a sub-view, else home; `Esc` pop sub-state |

### Bare lowercase (a-z)

| Key | Assignment | Category | Context |
|-----|-----------|----------|---------|
| `a` | apply | terraform verb / plugin switch | plan view: apply; home: activate apply |
| `b` | — | **free** | |
| `c` | — | **free** | |
| `d` | delete | terraform verb | state, workspace |
| `e` | edit | terraform verb | state, plan (opens $EDITOR) |
| `f` | — | **free** | |
| `g` | jump to start | navigation (vim alias) | lists, details views, logs; `Home` is primary |
| `h` | — | **free** | |
| `i` | init | terraform verb / plugin switch | home: activate init |
| `j` | move down | navigation (vim alias) | lists, details views, logs, forms, Home menu; `↓` is primary |
| `k` | move up | navigation (vim alias) | lists, details views, logs, forms, Home menu; `↑` is primary |
| `l` | log | navigation | plan, apply: reopen the run's streamed log |
| `m` | move (rename) | terraform verb | state |
| `n` | new / import | terraform verb | state: import (navigates to import plugin); workspace: new |
| `o` | output | plugin switch | home |
| `p` | plan | plugin switch | home |
| `q` | close sub-view / home | navigation | global |
| `r` | — | **free** | note: `ctrl+r` is refresh |
| `s` | state | plugin switch | home |
| `t` | taint | terraform verb | state/plan: navigates to taint plugin |
| `u` | force-unlock | terraform verb | plan, state (only when locked) |
| `v` | validate | plugin switch | home |
| `w` | workspace | plugin switch | home |
| `x` | — | **free** | |
| `y` | confirm (yes) | confirmation | confirmation frames only |
| `z` | — | **free** | |

### Bare uppercase (A-Z)

| Key | Assignment | Category | Context |
|-----|-----------|----------|---------|
| `B` | blast radius | plugin switch (global) | Home and the views its menu lists |
| `C` | context | plugin switch (global) | always available |
| `G` | jump to end | navigation (vim alias) | lists, details views, logs; `End` is primary |
| `P` | phantom | plugin switch (global) | Home and the views its menu lists |
| `R` | risk | plugin switch (global) | Home and the views its menu lists |
| `A` | auto-apply | terraform verb | plan: apply without confirmation |
| `T` | untaint | terraform verb | state/plan: navigates to untaint plugin |
| `Y` | confirm (yes) | confirmation | confirmation frames only |
| All others | — | **free** | |

### ctrl+key

| Key | Assignment | Category |
|-----|-----------|----------|
| `ctrl+c` | quit; cancel terraform over a running log | emergency exit |
| `ctrl+h` | backspace | input (emacs convention) |
| `ctrl+p` | pinned filter toggle | view mode (only when pins > 0) |
| `ctrl+r` | refresh / retry | reload data |
| `ctrl+s` | log the active view's name | debug (hidden) |
| `ctrl+t` | tree/flat toggle | view mode |
| `ctrl+u` | unpin all | pin management |
| `ctrl+w` | line wrap toggle | view mode |

### Punctuation & special

| Key | Assignment | Category |
|-----|-----------|----------|
| `:` | command mode | mode switch |
| `/` | filter mode | mode switch |
| `!` | batch actions | mode switch (only when pins > 0) |
| `[` | collapse all | tree action |
| `]` | expand all | tree action |
| `Space` | pin / unpin | pin toggle |
| `Enter` | inspect / select | navigation |
| `Esc` | exit / cancel / pop | navigation |
| `←` `→` | horizontal pan | scroll (when wrap off) |
| `↑` `↓` | move by one | navigation (§3) |
| `PgUp` `PgDn` | move by a page | navigation (§3) |
| `Home` `End` | jump to start / end | navigation (§3) |

### Aliases (redundant bindings for accessibility)

| Primary | Alias | Rationale |
|---------|-------|-----------|
| `↓` | `j` | vim convention |
| `↑` | `k` | vim convention |
| `Home` | `g` | vim convention |
| `End` | `G` | vim convention |

### Rules

- While a filter is open, only `ctrl+c` and `ctrl+s` keep their global meaning (§6)
- In y/n confirmations, `y` or `Y` confirms; `n`, `N` or `Esc` cancels; `Enter` does nothing. `ConfirmFrame`, `InputConfirm`, the apply prompt and the scaffold wizard all follow this. `ctrl+c` quits and confirms nothing. Until the terminal reports its size the TUI draws nothing, so it ignores a `y` or `Y` that would confirm; a text prompt takes it as text. The scaffold wizard is a program of its own and does not wait for the size.
- A question that a view draws itself (Apply's confirmation, the deletion of a workspace, the quit while terraform stops) takes the whole terminal when its pane has no room for it: the header, the frame and the hints go first. Where that is still too small, tfui says "The terminal is too small for this question: make it larger" and ignores `y` until it is; `n` and `Esc` still cancel.
- A question from the status bar, the deletion of a workspace and the list of Apply's confirmation show an operand that could pass for another one escaped: a tab, a control character, or one that draws nothing or only a blank, as `\x{9}`, with its code in hexadecimal, and a byte that is not text as `\x{byte 85}`. A `\x{` that is in the operand itself shows as `\x{5c}x{`. Terraform gets the operand as it was given.
- A delete, taint or untaint question about one resource names it. A question about several gives their number and lists each address in the content area, in place of the view, in the order the action goes through them. An address starts two spaces in, and a longer one continues on the next row at the edge, so none is cut. In any status bar question, in this list and in the list of Apply's confirmation, a row that continues ends in `↵`, so two addresses that differ only in spaces there look different. The [movement keys](#movement-keys) scroll the list.
- tfui asks a y/n question of the status bar only where the terminal shows it whole and, when it lists resources, leaves a row for the list. Otherwise, on opening or after a resize, it closes, changes nothing and says "the terminal is too small for it". One address too long for the terminal is refused the same way, and so is one with a single character wider than a row, such as a letter with dozens of vowel signs: make the terminal larger. A text prompt stays open at any size.
- A delete, move, taint or untaint question about the pins closes, changes nothing and says so when the pins change, as when a finished plan prunes one. A question about the row under the cursor stays open. So does a free text prompt, such as the palette's move destination; the confirmation after it closes instead.
- Keys that act on the cursor row do nothing while the list is not drawn (loading, error). `!` follows the same rule in state; in plan it acts on the pinned set, so it still opens on a failed plan
- While a `state rm` or `state mv` runs, State ignores and stops hinting the keys that start another terraform command (inspect, `ctrl+r`, `d`, `m`, `t`, `T`, `n`, `!`), so none of them cancels it. `Esc` closes a sub-view but does not leave the list, and the first line says what runs: `"Removing aws_instance.web from state... 4s"`
- `Space` always means pin — never overloaded
- Aliases are never shown in hints (only primary is shown)
- Free keys should not be claimed without updating this map
