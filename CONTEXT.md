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
Running `terraform plan` again from Plan, with the pins as `-target`, or without targets when nothing is pinned.
_Avoid_: next plan, targeted apply

**Current plan**:
The reviewed plan while an apply request may still run it. It ends when the state or configuration changes, when the **Context** or a **Pin** in Plan changes, when a newer **Plan** completes, or when terraform applied it, whatever the result. Leaving Apply's confirmation does not end it. A plan that is no longer current is stale: Plan can still show it, and `a` on it is a **Replan**.
_Avoid_: valid plan, latest plan, fresh plan

**Pin**:
A resource the user marks in a list. In Plan, the pins are the targets of the **Replan**, and an apply clears them. In State, the pins are what the `!` actions act on, and never become targets. The two lists share no pins. The code still keeps one list for both ([#273](https://github.com/lmarqs/terraform-ui/issues/273)).
_Avoid_: selection, mark

**Target**:
An address passed to terraform's `-target`, from a pin in Plan or typed on the command line.
_Avoid_: pin (for an address typed on the command line)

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
- A **Pin** in Plan becomes a **Target** on a **Replan**; a **Pin** in State never does
- A **Pin** is a resource address; it belongs to the current **Context** and ends with it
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
- **Plugins derive state** from Context (pins, plan file, filtered views). When Context changes, all derived state is invalidated — full reset.
- **Plan produces a plan file** as its output artifact. If resources are pinned in Plan, it runs a targeted plan (`terraform plan -target=X`). The plan file is only handed to Apply when it matches the user's current intent.
- **Apply consumes the plan file**. It confirms and executes — never re-plans, never reads targets, never accesses shared options. Apply's sole input is the artifact Plan produced.
- **Invalidation flows upstream**: a state-mutating operation (state rm, taint) signals "plan is stale" — it never modifies the parent's state directly.

Why: [Apply runs the plan the user reviewed](docs/decisions/apply-runs-the-reviewed-plan.md).

## Example dialogue

> **Dev:** "When the user switches **Chdir**, does the **Workspace** reset?"
> **Domain expert:** "Yes — each **Member** has its own workspace state. Switching **Chdir** reloads workspaces for that member. The **Context** changes entirely."

> **Dev:** "If I **Pin** resources in the state view, then navigate to plan, are they pinned there?"
> **Domain expert:** "No. The pins in State are for the actions of State, such as delete and taint. To choose targets, pin in Plan and **Replan**."

> **Dev:** "What happens to pins when I switch **Chdir**?"
> **Domain expert:** "Gone. Pins are scoped to the **Context**. New context = fresh start. A pin on `aws_instance.web` in module A means nothing in module B."

> **Dev:** "User pins 3 resources in Plan and presses `a` to apply. Who runs the targeted plan?"
> **Domain expert:** "**Plan** does. Plan asks the host whether the plan it shows is current. If not, it **Replans** with targets, shows the new plan and applies nothing. Once the user has reviewed the full plan, the next `a` hands that plan file to **Apply**. Apply just confirms and runs."

> **Dev:** "Can Apply ever run `terraform plan` internally?"
> **Domain expert:** "Only in `tfui apply -auto-approve`, which has no review step — it maps directly to terraform's own plan-and-apply in one run. Everywhere a user reviews the plan, Apply receives that plan file and nothing else, so what runs is what was shown. All planning belongs to Plan."

## Flagged ambiguities

- "context" — Resolved: **Context** is the complete operating environment (Project+Chdir+Workspace+resolved parameters); `sdk.Context` in code is this concept.
- "standalone" — Resolved: **Standalone** is one plugin's TUI opened by a verb; running without `tfui.hcl` is **Zero-config**.
- "CI mode" — Resolved: the behavior is **Headless**; `-ci` is the flag that forces it.
- "scope" — Deprecated. Was previously used for what is now **Chdir**. Do not use in new code or documentation.
- "module" — Ambiguous: could mean a Go module, a Terraform module, or a feature. Use **Plugin** for features, **Member** for terraform root modules.
