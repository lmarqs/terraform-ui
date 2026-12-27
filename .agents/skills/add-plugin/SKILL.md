---
name: add-plugin
allowed-tools: Read, Write, Edit, Bash(mise run:*)
description: Add a new plugin to the application
---

## Add a new plugin

Create a new plugin that implements the `Plugin` interface from `pkg/sdk/plugin.go`.

### Steps

1. **Create the plugin directory and file**

   Create `plugins/<name>/<name>.go` with the plugin implementation.

2. **Implement the Plugin interface**

   The plugin must satisfy this interface (defined in `pkg/sdk/plugin.go`):

   ```go
   type Plugin interface {
       ID() string
       Name() string
       Description() string
       Init(ctx *Context) tea.Cmd
       Update(msg tea.Msg) (Plugin, tea.Cmd)
       View(width, height int) string
       Configure(cfg map[string]interface{}) error
       Ready() bool
   }
   ```

   Optional interfaces: `Activatable`, `Countable`, `Hintable`, `OptionReader`, `Pinnable`, `Stackable`.

   Reference implementation: `plugins/state/state.go`

3. **Follow the standard plugin structure**

   ```go
   package <name>

   import (
       tea "github.com/charmbracelet/bubbletea"
       "github.com/lmarqs/terraform-ui/pkg/sdk"
   )

   type Plugin struct {
       svc     sdk.Service
       log     *slog.Logger
       pins    *sdk.PinService
       options *sdk.ResolvedOptions
       status  sdk.Status
   }

   func New(svc sdk.Service) sdk.Plugin {
       return &Plugin{svc: svc}
   }

   func (p *Plugin) ID() string          { return "<id>" }
   func (p *Plugin) Name() string        { return "<Display Name>" }
   func (p *Plugin) Description() string { return "<one-line description>" }
   func (p *Plugin) Ready() bool         { return p.status == sdk.StatusDone }

   func (p *Plugin) Configure(cfg map[string]interface{}) error {
       return nil
   }

   func (p *Plugin) Init(ctx *sdk.Context) tea.Cmd {
       p.svc = ctx.Service
       p.log = ctx.Logger
       p.pins = ctx.Pins
       p.options = ctx.Options
       return nil
   }

   func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
       return p, nil
   }

   func (p *Plugin) View(width, height int) string {
       return ""
   }
   ```

   A plugin that reads options of its `plugin` block also implements `sdk.OptionReader`: `Options() []string` names each
   one. tfui exits 1 on any other option; `enabled` is read for every plugin.

4. **Register the plugin factory in `cmd/tfui/main.go`**

   ```go
   import tfui<name> "github.com/lmarqs/terraform-ui/plugins/<name>"

   // In the plugin registration section:
   registry.RegisterFactory("<name>", tfui<name>.New, plugin.PluginMeta{
       Keybinding: "<key>", MenuVisible: true,
   })
   ```

5. **Add documentation at `docs/plugins/<name>.md`**

   Use the standard frontmatter format:

   ```yaml
   ---
   title: <Display Name>
   id: <plugin-id>
   key: <keyboard shortcut>
   description: <one-line description>
   category: <operations|analysis|navigation>
   default_enabled: true
   ---
   ```

   Open with one or two sentences on what the user gets and a demo GIF, then the sections What you can do (a task per
   row, in tfui and on the command line), In tfui (how it opens, Keys), On the command line, Configuration when it has
   settings, and Related. Write for users: "plugin" appears only as the `tfui.hcl` block.

6. **Add the feature to `docs/_data/nav.yml`**

   Under Features, in the group it belongs to, add `title`, `path: plugins/<name>.md`, `icon` and `summary`, and `opens`
   when it has no key on Home. The sidebar, the feature list and its ID table are built from this entry.

7. **Verify the build**

   Run `mise run check:build && mise run check:lint` to confirm everything compiles and passes analysis.

### Key patterns

- Plugin types are named `Plugin` by convention
- Constructor is `New(svc sdk.Service)` returning `sdk.Plugin`
- Use `sdk.Style*` from `pkg/sdk/styles.go` for formatting
- Use `strings.Builder` for render loops
- Async operations return `tea.Cmd` that produce custom message types
- Keybindings: lowercase for terraform ops, uppercase for analysis features
- Plugins import ONLY `pkg/sdk` — never `internal/`
