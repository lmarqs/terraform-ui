---
name: add-plugin
allowed-tools: Read, Write, Edit, Bash(cp:*), Bash(mise run:*)
description: Add a plugin (a feature with its own view), or a frame (a sub-view) to an existing plugin
---

# Add a plugin

1. Read `docs/decisions/thin-interface-over-terraform.md`. The pages come first, in a pull request of their own, and the
   plugin follows them: its page `docs/plugins/<id>.md`, shaped like `docs/plugins/validate.md`, with an entry in
   `docs/_data/nav.yml`; a free key in `docs/development/views.md`, Assigned and free keys; and its ID in
   `docs/guides/configuration.md`, Turn a feature off. Check them with `mise run docs:build && mise run docs:check`.
2. Copy `plugins/version` to `plugins/<id>`. It shows the whole shape: `sdk.PluginBase`, `Init(deps *sdk.PluginDeps)`, a
   typed `Input` with `Activate`, and the output ports. Its `Configure` receives the tfui version from
   `cmd/tfui/registry.go`: return nil in yours. If yours reads the member, add `HandleContextChanged` and call
   `HandleContextChangedDefault` there, so that `p.Svc` follows the chosen directory.
3. Have the `test-writer` agent write the failing tests, then write the plugin. For more behavior, implement an optional
   interface of `pkg/sdk/plugin.go`: `OptionReader` for options in `tfui.hcl`, `Hintable` for hints, `Stackable` for frames.
   A list starts from `pkg/sdk/browser`, as `plugins/state` does.
4. Register it in `newRegistry` in `cmd/tfui/registry.go`, with its key and `MenuVisible` in `plugin.PluginMeta`.
5. For a command, use the `add-command` skill.
6. Run the Done check of `AGENTS.md`.

# Add a frame

Use one from `pkg/sdk/frames/` when it fits: filter, inspect, confirm, action, form or stream. Otherwise implement
`sdk.Frame` in the plugin's directory. Open it with `Push` on the plugin's `sdk.Stack`. The top frame gets every key;
its `Update` returns itself to stay, another frame to replace itself, or nil to close.
