# terraform-ui

A k9s-style interactive TUI for Terraform operations. Single Go binary, plugin architecture, BubbleTea framework.

## Language

### Navigation & Structure

**Project**:
The root directory where `tfui.hcl` lives. Defines the boundary of a managed terraform workspace collection.
_Avoid_: repo, root, monorepo

**Chdir**:
A selected member directory within a project. Each chdir is a terraform root module.
_Avoid_: scope, module, target, directory

**Member**:
A directory declared in `tfui.hcl` via `member "path" {}` blocks. The set of valid chdirs.
_Avoid_: child, subdirectory, component

**Workspace**:
A Terraform workspace within a chdir. Standard terraform concept, no redefinition.
_Avoid_: environment, stage

**Context**:
The complete operating environment: Project + Chdir + Workspace + resolved execution parameters (var-files, vars, parallelism, lock settings, scoped service). Represents "where am I operating and with what parameters." Replaced atomically on context switch — never patched field-by-field.
_Avoid_: session, scope, state (when meaning location), execution context, resolved options

**Return Path**:
The views, or Home, that the user comes back to when the active view ends, in order.
_Avoid_: history, navigation stack

### Run Modes

**Standalone**:
One plugin's TUI, opened by `tfui <verb>` and rendered on stderr; the plugin's output goes to stdout on exit.
_Avoid_: single-plugin mode; standalone (when meaning no `tfui.hcl` — that is **Zero-config**)

**Headless**:
A run with no TUI: data on stdout, diagnostics on stderr. `-ci` forces it; `CI=1`, an AI coding agent environment (`CLAUDECODE` or `AI_AGENT`) or a stderr that is not a terminal also selects it.
_Avoid_: CI mode, silent mode

**Zero-config**:
A run with no `tfui.hcl` and no `-project`: there is no **Project**, and the current directory is the only **Chdir**.
_Avoid_: standalone (when meaning no config)

### Plugin System

**Plugin**:
A self-contained feature module implementing `sdk.Plugin`. Owns its view logic, types, messages, and state.
_Avoid_: component, widget, module (when meaning feature)

**Frame**:
A sub-view within a plugin, managed via a stack. Controls rendering and input within that plugin's screen.
_Avoid_: page, screen, panel (when meaning sub-view within a plugin)

**Resource Browser**:
The list of resources and the detail view of one resource that the **Plan** and state **Plugins** share, with its filter, tree, pinned-only view and **Pin** toggles.
_Avoid_: resource explorer, list view

**SDK**:
The public contract (`pkg/sdk/`) that plugins depend on. The only allowed import for plugin code.
_Avoid_: API, library, framework (when referring to the plugin contract)

**Action Mode**:
The mode a plugin is in while executing-and-reporting: run → result → render → ctrl+r retry → emit success events, with a cancellable context and an elapsed timer. A plugin enters it after gathering input (confirm / form / manual entry) and returns to idle when done; it can gain or shed the mode as it evolves.
_Avoid_: verb-first (it names a mode, not a plugin class); operation, task, command

**Action Runner**:
The embeddable capability (`sdk.ActionRunner`) that provides **Action Mode**, configured per operation with an `sdk.ActionSpec` (the operation, its success events, and labels). Plugins compose it to execute-and-report; taint, untaint, import, and forceunlock use it today, with plan and state mutations as convergence candidates.
_Avoid_: operation, task, command (for the runner); verb (for the spec — it is an ActionSpec)

### UI Zones

**Actions Bar**:
A row of button chips (purple background, white text) inside the bordered plugin frame, pinned to the bottom. Shows terraform mutation keys only. Owned and rendered by the plugin.
_Avoid_: toolbar, action palette, command bar

**Hint Bar**:
The single-line footer outside the bordered frame. Shows UI/navigation keys only (ctrl+key, punctuation, Enter, Esc, q).
_Avoid_: status bar (when meaning the hint line), footer (ambiguous)

**Scroll Gutter**:
A vertical column at the right edge of the content area showing viewport position. `▲` top cap, `┃` thumb, `│` track, `▼` bottom cap. Only visible when content overflows.
_Avoid_: scrollbar (implies interactivity)

### Operations

**Plan**:
Preparation of terraform changes. Owns all planning, including targeted replans. Produces a plan file as its output artifact. Never hands off to Apply until the plan file matches the user's current intent (including pins as targets).
_Avoid_: preview, dry-run

**Apply**:
Confirmation and execution of a prepared plan. Receives the plan file the user reviewed and executes it, so the applied scope is always the reviewed scope; it never re-plans or chooses **Targets** of its own. Both the TUI and the interactive `tfui apply` reach Apply this way. `tfui apply -auto-approve` has no review and no plan file: it maps to terraform's own plan-and-apply in one run, scoped by that command's **Targets**.
_Avoid_: deploy, execute (as standalone term)

**Replan**:
Re-running `terraform plan` within the Plan plugin to incorporate changed inputs (new pins, refresh). Equivalent to `ctrl+r` but may include `-target` flags from pins. Always owned by Plan — never by Apply.
_Avoid_: re-plan inside apply, targeted apply

**Current plan**:
The reviewed plan while an apply request may still run it. It ends when the state or configuration changes, when the **Context** or a **Pin** changes, when a newer **Plan** completes, or when terraform applied it, whatever the result. Leaving Apply's confirmation does not end it, and neither does the unpin of addresses that a completed plan no longer changes. A plan that is no longer current is stale: Plan can still show it, and `a` on it is a **Replan**.
_Avoid_: valid plan, latest plan, fresh plan

**Pin**:
A user-selected resource marked for targeted operations. Pins scope `plan` to specific resources. Root `-target` starts a session with pins. A pin without its instance key selects every instance of its resource. Always a resource address — never a module path, so pinning a module row pins every resource beneath it, and a row reports itself pinned only when all of them are. Plugin-derived state — scoped to the current Context, shared across plugins within it (pin in state, consume in plan). Transient by design: a pin ends when the user removes it, when a completed plan that did not fail does not change it, when an apply finishes, or with the Context on a chdir or workspace switch. Going Home keeps it. No cross-session persistence.
_Avoid_: selection, mark, target (as noun for the set)

**Target**:
A resource address passed to terraform's `-target`. A plan's targets are the union of its **Pins** and its `-target` flags. A destroy or refresh-only plan without a **Pin** takes the last ones instead, if a completed plan unpinned them all. The flags belong to the **Context** the command started in, and end with it.
_Avoid_: pins (for the set of **Pins**), selection

**Macro**:
A recorded sequence of TUI interactions for deterministic replay. Used for automated testing.
_Avoid_: script, recording, tape (when meaning the concept — "tape" is the file format)

### Service Layer

**ExecService**:
The live terraform execution adapter. Shells out to the terraform binary.
_Avoid_: runner, executor, live service

**MacroService**:
The recording adapter. Captures commands without executing them.
_Avoid_: mock service, dry-run service, recorder

**ServiceCache**:
Typed, source-aware cache shared by both service strategies. Pre-seeded from CLI flags at startup.
_Avoid_: store, buffer, data layer

## Relationships

- A **Project** contains one or more **Members**
- A **Chdir** is exactly one **Member** selected at runtime
- A **Workspace** exists within a **Chdir**
- A **Context** is one **Project** + one **Chdir** + one **Workspace** + their resolved execution parameters; replaced atomically on switch
- A **Plugin** contains one or more **Frames** (via a stack)
- A **Pin** becomes a **Target** when Plan runs; a **Pin** targets a resource address; pins are shared across **Plugins** within the current **Context** and die on context switch
- A module row is not a **Pin** target; it resolves to the resource addresses beneath it, and one gesture toggles them as a group
- Both **ExecService** and **MacroService** read from the same **ServiceCache**
- The **Actions Bar** lives inside the bordered frame; the **Hint Bar** lives outside it
- The **Scroll Gutter** spans content rows only (not the actions bar)

### Data Flow

Data flows downstream; invalidation flows upstream. Each node receives input from its parent, derives its own state, and resets when the parent signals change.

```
Context ──→ Plan ──→ Apply
```

- **Context** is owned by the app. Plugins are downstream consumers — they read from it, never write to it.
- **Plugins derive state** from Context (pins, plan file, filtered views). When Context changes, all derived state is invalidated — full reset. The unpin a completed plan causes is the exception for Plan: that plan and its risk assessment stay current.
- **Plan produces a plan file** as its output artifact. If pins exist, Plan runs a targeted plan (`terraform plan -target=X`). The plan file is only handed to Apply when it matches the user's current intent.
- **Apply consumes the plan file**. It confirms and executes — never re-plans, never reads targets, never accesses shared options. Apply's sole input is the artifact Plan produced.
- **Invalidation flows upstream**: a state-mutating operation (state rm, taint) signals "plan is stale" — it never modifies the parent's state directly.

Architectural enforcement: see ADR-0019 (unidirectional data flow).

## Example dialogue

> **Dev:** "When the user switches **Chdir**, does the **Workspace** reset?"
> **Domain expert:** "Yes — each **Member** has its own workspace state. Switching **Chdir** reloads workspaces for that member. The **Context** changes entirely."

> **Dev:** "If I **Pin** resources in the state view, then navigate to plan, are pins still there?"
> **Domain expert:** "Yes — **Pins** are shared across **Plugins** within the current **Context**. That's how the targeted plan flow works: pin in state or plan, then plan uses those as targets."

> **Dev:** "What happens to pins when I switch **Chdir**?"
> **Domain expert:** "Gone. Pins are scoped to the **Context**. New context = fresh start. A pin on `aws_instance.web` in module A means nothing in module B."

> **Dev:** "User pins 3 resources and presses `a` to apply. Who runs the targeted plan?"
> **Domain expert:** "**Plan** does. Plan asks the host whether the plan it shows is current. If not, it **Replans** with targets, shows the new plan and applies nothing. Once the user has reviewed the full plan, the next `a` hands that plan file to **Apply**. Apply just confirms and runs."

> **Dev:** "Can Apply ever run `terraform plan` internally?"
> **Domain expert:** "Only in `tfui apply -auto-approve`, which has no review step — it maps directly to terraform's own plan-and-apply in one run. Everywhere a user reviews the plan, Apply receives that plan file and nothing else, so what runs is what was shown. All planning belongs to Plan."

## Flagged ambiguities

- "context" — Resolved: **Context** is the complete operating environment (Project+Chdir+Workspace+resolved parameters); `sdk.Context` in code is this concept.
- "standalone" — Resolved: **Standalone** is one plugin's TUI opened by a verb; running without `tfui.hcl` is **Zero-config**.
- "CI mode" — Resolved: the behavior is **Headless**; `-ci` is the flag that forces it.
- "scope" — Deprecated. Was previously used for what is now **Chdir**. Do not use in new code or documentation.
- "module" — Ambiguous: could mean a Go module, a Terraform module, or a feature. Use **Plugin** for features, **Member** for terraform root modules.
