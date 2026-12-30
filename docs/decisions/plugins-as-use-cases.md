---
layout: default
title: Plugins are use cases that know only the SDK
seo:
  description: Why a tfui plugin does not know how it is driven, whether terraform runs, or where its data came from
description: "Records why a plugin knows only the SDK, and what it is not told about the session it runs in."
audience: "Contributors, people or agents, adding or changing a plugin or a command. Know terraform; need no knowledge of the code"
---

# Plugins are use cases that know only the SDK

Every feature of tfui is a plugin: a package that does one job for the user, such as reviewing a plan. It knows
nothing about the session around it.

## What we decided

1. **From tfui's code, a plugin imports only the SDK**, `pkg/sdk`. It uses no other plugin, parses no command line, and
   asks the SDK to run terraform.
2. **It does not know how it is driven**: by keys, a command such as `tfui plan`, or a macro (a file of keys that tfui
   plays). It receives options and returns output, as JSON for `-json`, and an exit code. `tfui taint -ci` tells the plugin
   Taint not to ask for confirmation, but not that the run has no screen.
3. **It does not know whether terraform runs.** At startup tfui chooses, for the whole session, to run commands or only
   record them, as for a macro.
4. **It does not know where its data came from.** `-plan` and `-state` load a file instead of asking terraform. A delete
   there still runs `terraform state rm`, on the project's real state, not the file. A plugin may ask only whether
   the data can be read again: standard input cannot, so Plan offers no refresh.
5. **It runs its own terraform work.** It starts the command, shows its progress and result, and offers the retry. Plugins
   repeat the few lines that this takes. A rule that holds for several plugins, such as what clears the pins, lives
   once, in the SDK or the app.

## Why

- **A new way to use tfui changes no plugin.**
- **An import rule alone is not enough.** A plugin that receives the command line as text imports nothing
  forbidden, yet every flag is parsed twice.
- **A change to one plugin breaks no other.** Two plugins that look alike today change for different reasons.

## What it costs

- What a plugin needs must be added to the SDK.
- Each question needs an option to skip it, or a run with no screen waits until its time limit.
- The linter checks only imports; reviewers check the rest.
- A fix to a repeated part may be needed in several plugins.

## What we rejected

- **A plugin that defines its own command.** It would know one way it is driven.
- **A read-only mode for a loaded plan or state.** Every plugin would have to check it.
- **Choosing for each call whether to run or record.** Users could not tell which commands were real.
- **One runner in the SDK for the work of every plugin.** It needs an option for each way in which they differ, and a
  change for one can break the others.
