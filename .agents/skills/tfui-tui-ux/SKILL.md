---
name: tfui-tui-ux
description: "tfui TUI UX rules: navigation layers, NavReplace vs NavPush vs NavSwitch, frame stack, keybinding layers, cursor vs batch action model, actions bar vs hint bar, scroll indicators, inspect view, confirmation ownership, anti-patterns. Use before editing plugins/, internal/ui/ or pkg/sdk/frames/, or any View(), Hints() or key handling."
---

This skill summarizes three pages, which own the rules. Read the one your change touches:

- `docs/reference/tui-ux.md`: how a view looks and which key it takes
- `docs/development/view-contract.md`: how a view loads, fails, asks, scrolls and stays fast
- `docs/reference/keys.md`: what a user can count on in every view

# TUI UX Rules

## Navigation Architecture

Two layers of navigation, each with distinct operation types:

### App-Level Navigation (plugin routing)

Controls which plugin occupies the screen. Three behaviors declared via `NavBehavior`; the full rules are in `docs/development/architecture.md`, Navigation:

| Behavior | Constant | Effect | Example |
|----------|----------|--------|---------|
| **Replace** | `NavReplace` (default) | Lateral switch, drops the return path | `:state`, `:plan`, `:context` |
| **Push** | `NavPush` | The view it leaves goes onto the return path; returns after completion or cancel | `:chdir`, `:workspace` |
| **Switch** | `NavSwitch` | Covers a view of the Home menu without cancelling it | `R`, `P`, `B` |

Key semantics at app level:
- `Esc` — closes the top frame, then returns to the view below, if any. On a view that runs its own terraform operation it does nothing, and the hint bar leaves it out: `docs/development/view-contract.md`, Cancellation
- `q` — closes the open sub-frames; from the main view goes home and drops the return path
- `:` — command mode, applies target's `NavBehavior`

Inter-plugin navigation: plugins emit `sdk.NavigateMsg{PluginID}` to request the app navigate to another plugin. The app applies the target's `NavBehavior`.

### Plugin-Level Navigation (frame stack)

Controls sub-views within a plugin. Input always routes to the topmost frame.

```
App: [Home] → [State Plugin (NavReplace)]
                └── Frame Stack: [List] → [Filter]
                                         → [Inspect]
```

- Input goes to the deepest leaf frame only
- `Esc` pops the innermost frame (if stack depth > 1) or triggers plugin deactivation, except on a view that runs its own operation
- `q` clears the stack to its first frame, before the app sees it as "go home"
- Each frame declares its own `Hints() []KeyHint`

SDK types (`pkg/sdk/`):
- `Frame` interface: `ID()`, `Update(msg) (Frame, Cmd)`, `View(w,h)`, `Hints()`
- `Stack`: LIFO container with `Push`, `Pop`, `Update`, `View`, `Hints`
- `Stackable` interface: on plugins that use frame-based navigation

Reusable frames (`pkg/sdk/frames/`):
- `FilterFrame`: the filter of plan and state. Takes only the characters `docs/reference/keys.md`, Filter a list, names as text; outputs has a filter of its own
- `InspectFrame`: scrollable detail + configurable action keys
- `ConfirmFrame`: blocks all input except y/n/Esc

Frame lifecycle:
- Return `nil` from `Update` → frame is popped
- Return a different `Frame` → in-place replacement
- Return self → no change

### Navigation Flow Summary

```
:state → :workspace (NavPush, state on the return path)
  ├── User presses Enter → ContextChangedEvent → request's `Closes` names the picker → back to state
  ├── User presses s → ContextChangedEvent → `Closes` empty → stays in :workspace, Esc → back to state
  ├── User presses Esc, no change running → DeactivateMsg → back to state
  └── User presses q → global handler → home (return path dropped)
```

## Keybinding Rules

Two layers — some keys act on terraform, the rest work the interface:

- Bare lowercase = terraform action on cursor resource; on Home, opens a view
- Bare uppercase = global view switch, or the inverse or automatic variant of an action (`T`, `A`)
- `Ctrl` and a letter = interface control (view modes and reload)
- `!` = terraform actions on the pins
- Any other punctuation = navigation and mode triggers
- `q` / `Esc` = leave (universal TUI convention, exception to alpha rule)

Invariants:
- In a list, `Enter` opens what the cursor is on and `Space` pins it; in a form, `Enter` submits and `Space` changes the field
- `q` shown at plugin top-level; `Esc` shown in sub-states and in views opened over another
- Plugins must NOT start in filter mode by default

Assigned and free keys: `docs/reference/tui-ux.md`, Assigned and free keys

## Action Model (cursor vs batch)

**CRITICAL: direct keys always act on the cursor item. Batch operations go through `!` palette only.**

| Layer | Keys | Location | Scope |
|-------|------|----------|-------|
| Navigate | `Enter`, `/`, `Space`, `^t`, `^r`, `q`, `Esc` | Hint bar (outside border) | — |
| Act (single) | `d`, `e`, `t`, `T`, `m`, `n` | Actions bar (inside frame) | Cursor |
| Batch | `!` (palette) | Actions bar (inside frame) | Pinned set |

- Direct action keys NEVER read the pinned set
- `!` is hidden when no pins exist
- Detail/inspect frame has no `!` (single-item actions only)
- A destructive action on several resources confirms with their number and lists every address

Pin semantics:
- PRIMARY: scoping `plan` and `apply` to specific resources
- SECONDARY: enabling batch state actions via `!` palette
- GRANULARITY: `Space` on a leaf row toggles that resource; on a module row it toggles every resource beneath it as one group — `[*]` when all are pinned, `[-]` when some are, and a partly-pinned module completes before it clears
- LIFECYCLE: pins live on the Context, shared by every plugin (pin in state, consume in plan). They survive a re-plan and going Home. A finished plan unpins the resources it does not change, unless the plan failed. An apply that ends, also with an error, and a chdir or workspace switch remove all. No cross-session persistence.

## Actions Bar (inside bordered frame)

Terraform action keys live inside the plugin frame as two-tone button chips (bold white key on purple `#bd93f9`, label on muted purple `#644e84`).

- SDK rendering primitive — plugins own when/where to show it
- Last line under the content, blank line separator above
- Left-aligned, slim: tight background, single space between buttons
- Does NOT follow the cursor, except where `docs/reference/tui-ux.md`, Actions bar, says so (Plan, Workspace)
- Contains: `d`, `e`, `t`, `T`, `a`, `A`, `m`, `n`, `u`, `!` (bare alpha + `!`)
- `!` appears only when pins > 0
- Hidden while a filter is open
- Not rendered when plugin has no terraform actions
- In inspect frame: shows single-item actions for the inspected resource

## Hint Bar (outside border, footer)

UI/navigation keys only. Always 1 line.

- Contains: `Enter`, `/`, `Space`, `^t`, `^p`, `[`, `]`, `^r`, `^w`, `^u`, `:`, `q`, `Esc`, and the letters `l` (log), `p` (plan after an action) and `y`/`n` (a question)
- Lists, details and logs do NOT show `↑↓` (scroll indicators teach this)
- Context-sensitive: content changes per frame/state
- No novel notation (no `d/D`, no `(t/T) taint/untaint`)
- Dynamic hints show target state: `^t tree` means "press to enter tree mode"

## The Split Rule

**A key that acts on terraform, `!` included = actions bar. A key that works the interface or moves around, `q`, `l`, `p`, `y` and `n` included = hint bar.**

## Scroll Indicators

- Scrollbar gutter: `▲` top cap, `┃` thumb, `│` track, `▼` bottom cap
- Only appears when content overflows the viewport
- Spans content rows only (not blank separator or actions bar)
- Lines padded to consistent width before gutter chars (prevents misalignment with styled rows)
- `[cursor/navigable]` counter in title bar whenever the list is drawn
- `(total)`, or `(filtered/total)` when they differ, also in title bar
- Counter reflects navigable items (respects collapse state and filter)

## UX Anti-patterns (do NOT introduce)

- Shift+letter = batch version of same action
- Implicit batch based on pin state
- Novel hint bar notation (slash grouping, parenthetical pairs)
- 2-line hint bars
- Auto-batch for non-destructive actions
- Terraform action keys in the hint bar (they belong in the actions bar)
- UI/navigation keys in the actions bar (they belong in the hint bar)
- A new action that comes and goes with the cursor row

## Detail/Inspect View

- Shows expanded attribute values (JSON)
- Actions bar shows single-item mutations: `d` delete, `e` edit, `t` taint, `T` untaint
- Hint bar shows UI controls: `^w` wrap, `Space` pin, `Esc` back
- Scroll gutter appears when content overflows
- `[pinned]` indicator shown if resource is pinned

## Confirmation Ownership

Confirmations belong to the plugin that EXECUTES the action, not the plugin that requests it:
- Apply confirmation → owned by apply plugin (`StatusConfirming` state)
- State delete and move confirmation → owned by state plugin (via `InputConfirm`)
- Taint, untaint, import, force-unlock and workspace delete confirm in their own plugin

`A` in plan skips the confirmation by design; `docs/plugins/plan.md`, What `a` and `A` do, says when it applies.

Never double-confirm: if plugin A requests an action from plugin B, only B confirms. Plugin A just emits the request message.

Cancelling the confirmation of a plugin opened from another view returns to that view.
