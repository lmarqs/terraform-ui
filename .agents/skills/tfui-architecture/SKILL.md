---
name: tfui-architecture
description: "Which docs section covers which part of tfui's code. Use before editing pkg/sdk/ or internal/, or when designing a plugin, event or SDK addition."
---

# Architecture: where to look

Read `docs/decisions/thin-interface-over-terraform.md` first, then the row your change touches. Sections without a
page are in `docs/development/architecture.md`.

| Change | Read |
|--------|------|
| An import between packages | Dependency Direction |
| A plugin or an optional interface | Plugin System, Plugin Loading |
| Context, pins, targets, scoped service | PluginDeps and Context; Config Resolution & Propagation |
| An event or its handler | Event Bus |
| Opening, leaving or blocking a view | Navigation |
| An overlay, frame or form | Overlays, Input and Frames |
| A terraform operation | Terraform Integration; `add-terraform-feature` skill |
| The session or a command's start | Entry Point; `add-command` skill |
| Macros, recordings | Macro Engine; `docs/reference/macro-language.md` |
| A plugin test | `docs/development/testing.md`, Plugin Test Harness |
| The reason for a rule | `docs/decisions/index.md`; `docs/adr/index.md` for the records not moved yet |
