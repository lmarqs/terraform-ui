---
layout: default
title: "ADR-0001: SDK isolation: plugins reach the app only through pkg/sdk"
grand_parent: Development
parent: Architecture
nav_order: 0001
seo:
  description: Architecture decision to enforce plugin isolation through a public SDK boundary
description: "Records why plugins reach the app only through pkg/sdk and never import internal/."
audience: "Contributors adding a plugin or moving code across pkg/sdk"
---

# SDK isolation: plugins reach the app only through pkg/sdk

Plugins reach the app only through `pkg/sdk/`. Besides it they import BubbleTea, which owns their model and commands, and the standard library without `os/exec`; they never import `internal/` packages or cobra ([ADR-0021](0021-plugins-as-use-cases.md) says why the driving adapters stay out). This boundary exists for two reinforcing reasons: (1) hexagonal architecture -- separating core contract from infrastructure keeps the system refactorable without breaking plugins, and (2) third-party plugin enablement -- external developers need a stable, well-defined surface to build against.

## Consequences

- Anything a plugin needs from the app must first be exposed in `pkg/sdk`.
- Go gates `internal/` at the module boundary, so once plugins become separate Go modules they physically cannot access internals. Today plugins share the module, so the compiler does not stop the import; `depguard` in `.golangci.yaml` does. `mise run check:lint` fails when a non-test file in `plugins/` imports `internal/`, `cmd/`, another plugin, cobra or `os/exec`, or when one in `pkg/` imports `internal/`, `cmd/`, `plugins/` or cobra. The plugin-edit hook (`.claude/settings.json`) and the `arch-checker` agent remain for what it cannot see.

## Considered Options

### Single `pkg/sdk` module (chosen)

One import, one version, simple mental model for plugin authors. Sub-packages (`sdk/ui`, `sdk/frames`) organize internally without introducing independent versioning.

### Multi-module SDK

`pkg/sdk/service`, `pkg/sdk/events`, `pkg/sdk/ui` as separate Go modules. Rejected -- independent versioning only pays off if consumers pin different versions, and there's no realistic scenario for that. Coordination cost outweighs benefit at this project's scale.

### No boundary

Plugins import freely. Rejected outright -- defeats the entire plugin architecture; internal refactoring would break plugins.
