---
layout: default
title: Architecture
seo:
  description: Internal architecture of terraform-ui
description: "Explains how the SDK, app internals and plugins fit together, and which way dependencies point."
audience: "Contributors before a change that crosses packages"
---

# Architecture

tfui is a [Bubble Tea](https://github.com/charmbracelet/bubbletea) app in which every feature is a plugin that depends
only on a public SDK, and one command builder: whatever the user does ends in a terraform command.

The rules for a view are in [Views](views.md), and how to test in [Testing](testing.md).

## Dependency Direction

```
plugins/*  ───→  pkg/sdk  ←───  internal/*
```

Plugins import `pkg/sdk`, never `internal/` or each other ([why](../decisions/plugins-as-use-cases.md));
`mise run check:lint` enforces it. `internal/` implements the SDK's interfaces, and `cmd/tfui` wires everything.

| Part | Where |
|------|-------|
| Plugin interface, events, Context, frames, widgets | `pkg/sdk` |
| The list and details that Plan and State share | `pkg/sdk/browser` |
| Root model: routing, Context, busy-guard | `internal/ui` |
| Active view and return path | `internal/navigation` |
| Whether the reviewed plan may still be applied | `internal/planreview` |
| Risk assessments and the plans the host runs | `internal/riskassess`, `internal/riskpolicy` |
| Running or recording terraform | `internal/terraform` |
| `tfui.hcl` | `internal/config` |
| Tapes, recording, headless runs | `internal/macro` |
| Commands, flags, plugin registration | `cmd/tfui` |

## Plugin System

A plugin implements `sdk.Plugin` and any optional interface of the SDK. One that a command can start is a use case with two ports
([why](../decisions/plugins-as-use-cases.md)): a typed `Input` that the command fills from its flags, and
`StdoutEmitter`, `StderrEmitter` and `ExitCoder` for what it returns.

### PluginDeps and Context

`Init` receives `sdk.PluginDeps`, which does not change while tfui runs. Everything that shapes a terraform command is in
`sdk.Context` instead: directory, workspace, pins, settings and a `Service` bound to them. The app replaces the Context
whole on every change ([why](../decisions/context-replaced-whole.md)), so a plugin reads it at the start of each
operation, keeps no copy, and reacts through `ContextChangedHandler`.

Pins are the user's selection; targets are terraform's `-target` flags. Only the Context turns one into the
other. Apply gets no targets, because terraform ignores `-target` on a saved plan and applies all of it
([why](../decisions/apply-runs-the-reviewed-plan.md)). Pins are always resource addresses: pinning a module row pins every
resource under it.

### Event Bus

Plugins talk through typed events, each with its handler interface
([why](../decisions/events-between-plugins.md)). What a plugin asks of the app is a message instead, such as
`NavigateMsg` or `ContextSwitchRequestMsg`.

### Risk assessment

A plugin gets risk only by asking the app for an assessment. The app then:

1. finds and compiles the policy of the directory and workspace. A broken policy ends here, before terraform runs;
2. runs `terraform plan`, unless the plugin gave a plan;
3. evaluates the policy once for each change, and checks each result;
4. reads the policy again, and reports `source_changed` if it differs.

It announces the result as an event, unless the plan was invalidated or the Context changed meanwhile.

A plugin that needs a plan and no risk, as Phantom does, asks for the plan alone, which reads no policy. Both requests
return an ID at once: keep the event that carries the ID of your pending request and ignore the others.

What must hold when you change any of this:

- **A failure never shows as a level,** not even as `none`: the user would take the change for safe.
- **A row is found by address and deposed key.** While terraform replaces a resource, the old copy can have the address of
  the new one.
- **Only the plugin that made a request cancels it,** so leaving one view does not stop another's request.
- **Policies and scripts depend on the [input and result](../reference/risk-policy-contract.md) and the
  [report](../reference/cli-io-contract.md#risk-report).** A change that breaks them needs a new version.

The records say why policies are [in Rego](../decisions/risk-policies-in-rego.md) and see
[one change at a time](../decisions/each-mutation-classified-alone.md).

## Plugin Loading

Plugins are compiled in. Each one is registered with its key, whether Home lists it, and how it enters the screen.

## Navigation

A view enters in one of three ways: `NavReplace` drops the return path, `NavPush` puts the view it leaves on it, and
`NavSwitch` covers a Home view without cancelling it. There is no history as in a browser, because a user who goes from
State to Plan and then to State is not going back. A step of a workflow, such as Plan to Apply, keeps the view it came
from whatever its registration says. `internal/navigation` decides and runs nothing; the app carries the change out.

**Busy-guard.** The app refuses every action that may start terraform or change its inputs while a plugin is busy:
terraform then holds the directory. The guard also refuses between the end of a change
and the moment it invalidates the plan, or Plan would open on the old one. Two things pass it: going back to the view
that is itself busy, and the Context switch that follows a workspace terraform already selected. `:q!` skips it.

**Late requests.** The user can press more keys before a request arrives. Each key acts on what the
user saw when they pressed it, or is dropped.

### Action Mode

Taint, untaint, import and force-unlock run one operation and report it. The SDK owns the run, its timer, retry,
result and success events; the plugin supplies the operation and its labels.

### Overlays, Input and Frames

A plugin asks the app for input and gets the answer back. A plugin with several screens keeps them on a stack: the top
frame gets the keys and draws. The reusable frames are in `pkg/sdk/frames`.

Plan and State show their resources with `pkg/sdk/browser`, which owns the list and the details: filter, tree, cursor,
window, pins, and their keys and hints. The plugin supplies the items and their rows, handles its own keys first and passes
the rest on.

## Terraform Integration

`sdk.Service` has two implementations, chosen once at startup, and plugins cannot tell which one runs
([why](../decisions/plugins-as-use-cases.md)):

- **`ExecService`** runs terraform or tofu, one command at a time per directory.
- **`MacroService`** records each change as a command and runs nothing. After the tape, tfui prints the commands.

Both use one builder for each command, so a recorded command is the one that would run, and both read through one cache,
which `-plan` and `-state` fill at startup ([why](../decisions/plugins-as-use-cases.md)).

## Entry Point

A command fills a plugin's `Input` and runs that plugin alone; bare `tfui` runs the full app through the same pipeline. `workspace` and `force-unlock` run terraform without a plugin. Whether a run is interactive or headless, and
whether it runs or records terraform, are independent
([why](../decisions/plugins-as-use-cases.md)).

At startup the session chooses the directory, loads its settings, asks terraform for the workspace, builds the Context, and
only then starts the command or the member picker.

## Config Resolution & Propagation

`internal/config` is the only way from `tfui.hcl` to a Context. Settings combine three levels: root defaults, member, and the
overrides of the workspace. The `terraform`, `member` and `plugin` blocks take effect only at startup.

It alone turns a path from a flag or `tfui.hcl` into a directory; nothing else joins paths to it.

## Macro Engine

A driver runs the app without a terminal, for tapes, headless commands and tests. The recorder writes a tape from a session;
[Macro language](../reference/macro-language.md) says what a tape can hold and when a replay differs.

## Plan → Pin → Apply

This flow crosses most of the parts above:

1. Plan runs `terraform plan` with the pins as targets and saves a plan file. The app unpins what the plan no longer
   changes; the plan stays current.
2. `internal/planreview` calls a plan current until the state or configuration changes, the Context changes other than by
   that unpin, or a newer plan completes. Plan asks it each time and keeps no answer.
3. `a` or `A` on a plan that is not current plans again and applies nothing. On a current one it sends the plan file to
   Apply, and the app drops the request if the plan stopped being current on the way.
4. Apply asks, unless the key was `A`, and applies the file. Whether that succeeds or fails, the app clears the pins and
   ends the plan, because terraform may have changed something.
