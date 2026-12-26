---
layout: default
title: "ADR-0004: Navigation: Replace, Push and Switch with return destination"
grand_parent: Development
parent: Architecture
nav_order: 0004
seo:
  description: Decision to model plugin navigation as Replace, Push or Switch with explicit return destinations
description: "Records why plugin navigation is Replace, Push or Switch, with explicit return destinations."
audience: "Contributors changing navigation between plugins"
---

# Navigation: Replace, Push and Switch with return destination

Navigation between plugins uses three declared behaviors -- Replace (lateral switch, no history), Push (subtask with a return destination) and Switch (a look at the same plan from another angle, over the view the user is in). The return destination is explicit ("go here when done"), not implicit history ("go back one level").

This distinction exists because navigation isn't linear. Replace means "I'm somewhere else now" (state → plan). Push means "do this subtask, then bring me back" (state → workspace picker → back to state). Switch means "show me this, and leave what I was doing alone" (plan → risk → back to the same plan). Workflows can also set return destinations programmatically (plan → apply pushes plan as the return destination even though the user did not push apply).

## Consequences

- Each plugin keeps its frames on a stack (unlimited depth: list → inspect → confirm → ...). Cross-plugin navigation uses Push with a return destination.
- Return destinations stack: the app keeps one LIFO stack of them. If plugin A pushes B which pushes C, completing C returns to B, completing B returns to A. A Replace clears the stack.
- A Switch covers the view instead of leaving it: the view is not cancelled, and returning does not activate it again, because activation resets Init's form and runs terraform for a stale or failed Plan. A Context switch made meanwhile resets the view, which then does activate. Opening the covered view by name also returns to it as it was, but activates one that failed or whose plan is outdated, because the user asked for that view.
- Switching from one Switch view to another replaces it, so the return destination stays the view below both.
- Whoever clears the stack cancels the views in it and closes their sub-frames, since a covered view may still be loading or have a confirmation open.

## Considered Options

### Full browser-style history stack

Rejected -- navigation isn't linear; Replace transitions shouldn't create history entries. A user switching state → plan → state is not "going back," and a back-stack would accumulate meaningless entries.

### No return context (all Replace)

Rejected -- subtask patterns (pick a workspace, then continue what you were doing) require knowing where to return. Without it, every subtask dumps you at home.

### Per-plugin `returnTo`

Rejected in favor of a centralized navigation stack. Plugins shouldn't own routing decisions about other plugins.
