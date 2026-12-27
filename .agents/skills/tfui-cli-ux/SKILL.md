---
name: tfui-cli-ux
description: "tfui CLI UX rules: Standalone vs Headless, headless failure contract, pre-seeded -plan/-state cache, input and output ports, flag conventions and scoping, binary resolution, -- passthrough, exit codes, tfui.hcl config resolution. Use before editing cmd/ or a plugin's Input, Stdout, Stderr or ExitCode."
---

Full spec: `docs/reference/cli-ux.md`. I/O contract: `docs/reference/cli-io-contract.md`. Every command and flag:
`docs/reference/cli-reference.md`.

# CLI UX Rules

## Execution Model

Every `tfui <command>` launches its plugin as a Standalone TUI on stderr; output goes to stdout on exit. `-ci`, `CI=1`, an agent environment or a non-TTY stderr runs it Headless instead.

Two modes:
- **Standalone**: alt-screen on stderr, plugin output to stdout on exit (fzf model)
- **Headless**: no TUI, the macro driver runs the plugin, output to stdout immediately

Mode resolution (`resolveSilentStderrFrom`, see ADR-0022):
```go
if -ci OR CI=1:                → Headless
if CLAUDECODE or AI_AGENT set:  → Headless (agent environment)
if stderr not TTY:              → Headless
otherwise:                      → Standalone
```

Headless operational failures keep stdout empty and exit 1. Terraform errors pass through on stderr; Risk policy
failures use fixed diagnostics. Risk threshold matches emit a complete report and exit 3; see the I/O contract
for channels and terminal outcomes. Action verbs (taint/untaint/import) skip their confirm prelude headlessly via `Input.AutoConfirm` set at the cmd boundary.

Behavior matrix:
- `tfui plan` → TUI on stderr, tree view to stdout on quit
- `tfui plan -ci` → no TUI, tree view to stdout immediately
- `tfui plan -json` → TUI on stderr, JSON to stdout on quit
- `tfui` (no args) → full TUI on stdout (unchanged, no output)

## Pre-Seeded Cache (`-plan`, `-state`)

```bash
tfui -plan ./plan.json
tfui -state ../terraform.tfstate
terraform show -json tfplan.out | tfui -plan -
tfui -plan ./plan.json -state ./state.json
```

When `-plan` or `-state` provided:
- `ServiceCache` is pre-seeded with parsed data; `ExecService` serves reads from cache
- Header shows `[pre-seeded]` badge
- Mutating hints hidden from status bar

## Key Interfaces

Plugins receive input and produce output via hexagonal ports (ADR-0021):

**Input port** (per-plugin typed Input + Activate):
- Each plugin exports `Input` struct + `Activate(input Input) tea.Cmd`
- `--json` flows as `Input.JSON bool` — plugin decides what to do with it
- cobra wiring lives in `cmd/tfui/<plugin>_command.go`

**Output port** (optional channel-specific emitter interfaces):
- `StdoutEmitter`: `Stdout() ([]byte, error)` — bytes for stdout
- `StderrEmitter`: `Stderr() []byte` — post-quit stderr (warnings, summaries)
- `ExitCoder`: `ExitCode() int` — process exit code

## Flag Conventions

- `-json` → changes output FORMAT (JSON vs human-readable)
- `-ci` → changes execution MODE (headless vs TUI)
- Both are orthogonal: `tfui plan -ci -json` = headless + JSON

Flag scoping:
- `-plan`, `-state`, `-macro`, `-record`: available on ALL commands (persistent flags)
- On root: `-macro` drives the full multi-plugin TUI headlessly
- On subcommands: `-macro` drives the command's plugin headlessly, outputs recorded commands
- `-record <dir>`: captures ANSI frames + manifest.json (orthogonal to `-macro`)
- `-dry-run`: root only; the interactive full TUI on stderr against `MacroService` (Console says that
  it did not evaluate), recorded commands to stdout on exit for review (shell-quoted, each with `-chdir=<dir>`, the
  directory terraform runs in)
- `-target` on root: the resource addresses the full TUI starts with pinned (pins, not targets, until the user plans;
  a module path exits 1); on `plan` and `apply` it is that command's terraform target
- Root flags (`-project`, `-terraform-bin`, `-config`, `-chdir`, `-ci`, `-json`): persistent (available everywhere)
- Command-specific flags (`-target`, `-risk-threshold`, `-lock`, `-force`, `-backend`, …): local to their command
- `-lock` and `-lock-timeout` of `plan` and `apply` (`Config.LockFlags`) go over the `tfui.hcl` settings of the Context
  the session starts in, for every command that has a lock flag, and end when it switches (ADR-0019)
- Every novel flag must combine validly with every other flag — no conditional validity (see ADR-0017)

Binary resolution:
- `-terraform-bin` > `-config terraform.bin=X` > `tfui.hcl terraform { bin = "..." }` > `"terraform"`

`--` passthrough:
- `splitPassthrough()` separates args at `--`
- ExtraArgs stored for `MacroService` (recorded in command flags)
- `ExecService` does NOT forward ExtraArgs (terraform-exec typed API)

Exit codes: `0` = success, `1` = error, `2` = changes present (plan only), `130` = interrupted by SIGINT,
`143` = terminated by SIGTERM, `129` = hung up by SIGHUP (all commands). Risk-only exit `3` and its
complete-report semantics are defined in `docs/reference/cli-io-contract.md#risk-command-v1`.

Interrupts: tfui owns SIGINT/SIGTERM/SIGHUP (`cmd/tfui/interrupt.go`). The first signal interrupts terraform once,
waits for it with no timeout, runs plugin `Shutdown`, writes no stdout and exits 130/143/129; a second signal other than
SIGHUP exits at once with a note on stderr that says whether terraform was stopped, still running `Shutdown`. Outside
Linux terraform shares tfui's process group and already gets the terminal's Ctrl+C, so tfui forwards a first SIGHUP
there but no SIGINT or SIGTERM, and a forced exit can leave terraform running. A Console evaluation is the exception: tfui always interrupts it, kills it if it has not
stopped 10 seconds later, and kills it at once on a forced exit (ADR-0023).

## Config (`tfui.hcl`)

HCL format. Everything optional. No config file = Zero-config.

```hcl
terraform { bin = "terraform" }
member "modules/vpc" {}
member "modules/ecs" {}
defaults {
  parallelism = 10
  lock = true
  var_file "common/tags.tfvars" {}
  plugin "risk" { threshold = "high" }
}
```

Two modes:
- Zero-config (no tfui.hcl): the project directory is the terraform directory, with no settings
- Project (tfui.hcl found): full resolution

In both, `-chdir` may name any existing directory that holds `.tf` or `.tofu` files, declared as a `member` or not.

Resolution chain: Root defaults → Child top-level → Workspace block → CLI flags → `--` passthrough

`docs/guides/configuration.md#which-commands-get-each-setting` lists the terraform commands that get each setting; the
code's table is `internal/terraform/setting_flags.go`. A command that runs terraform without a plugin uses
`configuredService` when terraform has a flag for a setting, else `imperativeService`.

Anything tfui does not read in a `tfui.hcl` that the command checks exits 1 before terraform runs, except an invalid
`risk_policy`, which makes only risk unavailable: `docs/guides/configuration.md#what-stops-tfui`. That section also
lists the commands that run beside a rejected file.

Key functions: `config.Load(projectDir, dir, checkPlugins)`, `Settings.Resolve(workspace)`

Risk settings: `docs/reference/risk-policy-contract.md#command-threshold-and-report-v1` owns threshold values,
precedence, and the rejection of the `level` key with an error that names `threshold`. The complete-policy selector is
separate from plugin settings; consult `docs/reference/risk-policy-contract.md#source-selection` before changing
resolution.
Member plugin blocks remain rejected.
