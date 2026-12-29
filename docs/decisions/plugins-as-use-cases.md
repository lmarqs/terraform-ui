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

The code does not follow everywhere yet. For example, Plan refuses to apply a loaded plan
([#271](https://github.com/lmarqs/terraform-ui/issues/271)), and views refuse to show secrets while tfui records
([#265](https://github.com/lmarqs/terraform-ui/issues/265)).

## Why

- **A new way to use tfui changes no plugin.**
- **An import rule alone is not enough.** Plugins once received the command line as text. They imported nothing forbidden,
  yet every flag was parsed twice.

## What it costs

- What a plugin needs must be added to the SDK.
- Each question needs an option to skip it, or a run with no screen waits until its time limit.
- The linter checks only imports; reviewers check the rest.

## What we rejected

- **A plugin that defines its own command.** It would know one way it is driven.
- **A read-only mode for a loaded plan or state.** Every plugin would have to check it.
- **Choosing for each call whether to run or record.** Users could not tell which commands were real.
