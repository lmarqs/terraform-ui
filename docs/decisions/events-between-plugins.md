---
layout: default
title: Plugins talk through events, and every result reaches every plugin
seo:
  description: Why tfui's plugins never call each other, and why a result goes to every plugin instead of the one on screen
description: "Records why plugins talk through typed events, and why a result is delivered to every plugin."
audience: "Contributors, people or agents, adding an event or work that a plugin starts. Know terraform; need no knowledge of the code"
---

# Plugins talk through events, and every result reaches every plugin

A plugin is one feature of tfui, such as Plan or State. Plugins never call each other: they send messages through the
app, the part of tfui that runs them.

## What we decided

| Message | Example | Who receives it |
|---|---|---|
| Event: something happened | A plan completed | Every plugin that handles it |
| Result: the answer to a plugin's work | The list State asked for | Every plugin; the others ignore it |
| Request: do something | Open Apply with this plan | The app |
| Timer tick: redraws a running clock | | The plugin on the screen |

Each event is a Go type of its own, and one file lists them all. An event says what changed; what is true now, such as the
chosen directory, a plugin reads from [the Context](context-replaced-whole.md).

## Why

- **A result must reach the plugin that asked.** If results went only to the plugin on the screen, a user who
  opens another plugin during a plan would lose the result, and Plan would stay loading forever.
- **Plugins come and go without changing each other.** Plan announces a plan without knowing who uses it.
- **Ticks sent to every plugin would multiply**, so only the one on screen gets them. Each tick starts the next.

## What it costs

- Every plugin must ignore the others' results.
- A new event needs code in several places.

## What we rejected

- **Events named by text**, such as `"plan.completed"`. The compiler would miss a misspelled name.
- **Addressing each result to its plugin.** More code wherever work starts, for no visible gain.
