---
layout: default
title: "tfui CLI Output: stdout, stderr and Headless Mode"
seo:
  description: "How tfui splits its output: the interactive TUI on stderr, structured output on stdout on exit, and -ci or CI=1 for headless runs that compose in pipes."
description: "Specifies what tfui reads from stdin and writes to stdout and stderr in each mode, with exit codes."
audience: "Scripts and agents calling tfui, and contributors changing output"
---

# CLI I/O Contract

**Every `tfui <command>` opens its plugin standalone, with the TUI on stderr, and writes its output to stdout on exit.
A headless run has no TUI and writes the output as soon as the plugin is done.**

This follows the fzf model: interactive UI on stderr, structured output on stdout, so a user gets full interactivity
and pipe composability at once.

## Modes

| Mode | TUI | stdout | Selected by |
|------|-----|--------|-------------|
| **Standalone** | Alt-screen on stderr; the user reviews and confirms | Plugin output on exit | Default: `tfui <command>` with a TTY on stderr |
| **Headless** | None, no keyboard input | Plugin output as soon as it is done | `-ci`, `CI=1`, an AI agent environment, or a stderr that is not a TTY |
| **Full TUI** | Alt-screen on stdout, all plugins; on stderr with `-dry-run` | Nothing; the recorded commands with `-dry-run` | `tfui` with no command |

### Mode resolution

```
if -ci OR CI=1:                    → headless
if CLAUDECODE or AI_AGENT set:     → headless (AI agent environment)
if stderr not TTY:                 → headless (nowhere to render)
otherwise:                         → standalone TUI
```

Agent environment variables match on non-empty. `CI` matches `1` exactly; `CI=true` does not match.

### What headless changes

- The macro driver runs the plugin in place of a terminal: no alt-screen, no keyboard input.
- Output is written when the plugin is ready or reaches a terminal state.
- The action verbs (`taint`, `untaint`, `import`) skip their confirmation: CLI arguments are declared intent, as in
  terraform's own prompt-free commands.
- `tfui apply` requires `-auto-approve`, as `terraform apply` does (see the table below).
- Exit codes are the same as in standalone mode.

## Rules

1. **stdout = data.** Tree views, JSON, resource lists, summaries. Never TUI rendering.
2. **stderr = TUI.** Alt-screen rendering in standalone mode, and status messages. Never data.
3. **`-json` controls format, not mode.** Both standalone and headless runs respect `-json` — it changes what's written to stdout, not whether the TUI appears.
4. **`-ci` controls mode, not format.** Disables TUI entirely. Output format determined by `-json` flag independently.
5. **A piped stdout keeps the TUI.** `tfui plan | jq` renders the TUI on stderr and sends the output to `jq` on exit.

## Full I/O Table

### Standalone mode

| Command | stdout (on exit) | stderr | Exit |
|---------|-----------------|--------|------|
| `tfui plan` | Tree view | TUI (alt-screen) | 0/2 |
| `tfui plan -json` | Plan JSON | TUI (alt-screen) | 0/2 |
| `tfui apply` | — | TUI; "Apply complete. Resources: …" on exit; a failed plan's terraform error | 0/1 |
| `tfui apply -json` | — | TUI; outcome message on exit | 0/1 |
| `tfui state` | Addresses (one/line) | TUI (alt-screen) | 0 |
| `tfui state -json` | Resource JSON array | TUI (alt-screen) | 0 |
| `tfui validate` | Diagnostics text | TUI (alt-screen) | 0/1 |
| `tfui validate -json` | Diagnostics JSON | TUI (alt-screen) | 0/1 |
| `tfui output` | `name = value` pairs | TUI (alt-screen) | 0/1 |
| `tfui output -json` | Outputs JSON | TUI (alt-screen) | 0/1 |
| `tfui init` | "Initialized successfully.", only after an init that succeeded | TUI (alt-screen) | 0/1 |
| `tfui version` | Version text | TUI (alt-screen) | 0 |
| `tfui version -json` | Version JSON | TUI (alt-screen) | 0 |
| `tfui risk` | [Risk report](#risk-report) as text | TUI (alt-screen); after it, the threshold-met line or the error, as in headless mode | 0/1/3 |
| `tfui risk -json` | Risk report as JSON | The same | 0/1/3 |

### Headless mode

| Command | stdout | stderr | Exit |
|---------|--------|--------|------|
| `tfui plan -ci` | Tree view | — | 0/2 |
| `tfui plan -ci -json` | Plan JSON | — | 0/2 |
| `tfui apply -ci -auto-approve` | — | "Apply complete. Resources: …" | 0 |
| `tfui apply -ci` (no `-auto-approve`) | — | "apply not allowed for non-interactive use" (mirrors terraform) | 1 |
| `tfui state -ci` | Addresses (one/line) | — | 0 |
| `tfui validate -ci` | Diagnostics text | — | 0/1 |
| `tfui validate -ci -json` | Diagnostics JSON | — | 0/1 |
| `tfui output -ci` | `name = value` pairs | — | 0 |
| `tfui output -ci -json` | Outputs JSON | — | 0 |
| `tfui init -ci` | "Initialized successfully." | — | 0/1 |
| `tfui version -ci` | Version text | — | 0 |
| `tfui risk -ci` (threshold off or not met) | [Risk report](#risk-report) as text | — | 0 |
| `tfui risk -ci -json` (threshold off or not met) | Risk report as JSON | — | 0 |
| `tfui risk -ci` (threshold met, from `-risk-threshold` or `tfui.hcl`) | Same complete report | `risk threshold met: high >= high` (actual levels substituted) | 3 |
| `tfui risk -ci -json` (threshold met, from `-risk-threshold` or `tfui.hcl`) | Same complete JSON report | `risk threshold met: high >= high` (actual levels substituted) | 3 |
| `tfui taint addr -ci` | — | "✓ Tainted addr" | 0 |
| `tfui untaint addr -ci` | — | "✓ Untainted addr" | 0 |
| `tfui import addr id -ci` | — | "✓ Imported id as addr" | 0 |
| <code>tfui state taint&#124;untaint ... -ci</code> | — | — | 0 |

Apply writes nothing on stdout: the exit code is the machine signal, and the outcome summary goes to stderr, the
status channel.

### Headless failures

Every plugin command reports operational failure with empty stdout and exit 1. The exception is a
[loaded plan that failed](#pre-seeded-data-on-subcommands): Plan still writes it to stdout. Terraform failures pass through
the Terraform error on stderr. An error of a risk policy has [a code](#errors-of-a-risk-policy).

| Command | stdout | stderr | Exit |
|---------|--------|--------|------|
| `tfui plan -ci` (terraform fails) | — | terraform error | 1 |
| `tfui validate -ci` (run itself fails) | — | terraform error | 1 |
| `tfui output -ci`, with or without `-json` (terraform fails) | — | terraform error | 1 |
| `tfui apply -ci -auto-approve` (fails) | — | terraform error | 1 |
| `tfui taint/untaint/import ... -ci` (fails) | — | terraform error; for several addresses, after a line such as "1 of 2 tainted" when some were changed | 1 |
| <code>tfui state taint&#124;untaint ... -ci</code> (fails) | — | the same | 1 |
| `tfui init -ci` (fails) | — | terraform error | 1 |
| `tfui risk -ci`, with or without `-json` (a broken policy, a change without a level) | — | [`risk unavailable: <code>`](#errors-of-a-risk-policy) | 1 |
| `tfui risk -ci -plan file`, with or without `-json`, the plan had failed | — | `Plan failed: terraform hit an error, so changes may be missing.`, then the policy's error if there is one | 1 |

### Full TUI mode (`tfui` no command)

| Command | stdout | stderr | Exit |
|---------|--------|--------|------|
| `tfui` | (alt-screen) | — | 0/1 |
| `tfui -plan file` | (alt-screen) | — | 0/1 |
| `tfui -state file` | (alt-screen) | — | 0/1 |
| `tfui -macro ./tape -plan file` | Commands | — | 0/1 |
| `tfui -dry-run` | Recorded commands, one per line, on exit | TUI (alt-screen) | 0/1 |
| `tfui -dry-run -json` | Recorded commands as a JSON array, on exit | TUI (alt-screen) | 0/1 |
| `tfui -dry-run` (stderr not a terminal) | — | `no TTY on stderr` error | 1 |
| `tfui -target addr` | (alt-screen), with `addr` pinned | — | 0/1 |
| `tfui -target addr -dry-run` | Recorded commands on exit; a plan carries `-target=addr` | TUI (alt-screen) | 0/1 |
| `tfui -target module.x` (a module path) | — | `is a module path` error | 1 |
| `tfui -ci` | (alt-screen) | — | 0/1 |

`-ci` has no effect on the full TUI: `tfui -ci` runs the same TUI as `tfui`, and still needs a terminal. Mode
resolution applies to commands only.

### Pre-seeded data on subcommands

`-plan` and `-state` work on any command. Pre-seeded state answers the state reads, and a pre-seeded plan answers the plan, instead of terraform ([CLI Reference](cli-reference.md)). Such a plan
[cannot be applied](../plugins/plan.md#a-plan-loaded-with--plan):

| Command | stdout (on exit) | stderr | Exit |
|---------|-----------------|--------|------|
| `tfui state -state file` | Addresses (from pre-seeded data) | TUI (alt-screen) | 0 |
| `tfui state -ci -state file` | Addresses (from pre-seeded data) | — | 0 |
| `tfui plan -plan file` | Tree view (from pre-seeded data) | TUI (alt-screen) | 0/2 |
| `tfui plan -plan file`, with or without `-ci` or `-json`, [the plan had failed](../plugins/plan.md#a-loaded-plan-that-failed) | Tree view without the `Risk:` line, or JSON as for any loaded plan | `Plan failed: terraform hit an error, so changes may be missing.`, after the TUI if there is one | 1 |
| `tfui apply -plan file`, `tfui apply -auto-approve -plan file` | — | `Nothing applied: a JSON plan cannot be applied` | 1 |
| `tfui apply -ci -auto-approve -plan file` | — | `Nothing applied: a JSON plan cannot be applied` | 1 |

### Imperative commands (direct execution, no TUI)

| Command | stdout | stderr | Exit |
|---------|--------|--------|------|
| `tfui workspace show` | Workspace name | — | 0/1 |
| `tfui workspace list` | Workspace names, one per line, after `* ` for the selected one and two spaces for the others | — | 0/1 |
| `tfui workspace select name` | — | Status message | 0/1 |
| `tfui workspace new name` | — | Status message | 0/1 |
| `tfui workspace delete name` | — | Status message | 0/1 |
| `tfui output name`, with or without `-raw` or `-json` | What `terraform output` prints | Terraform's errors | Terraform's |
| `tfui state VERB ...`, for a verb other than `taint` and `untaint` | What `terraform state VERB ...` prints | The same | Terraform's |
| `tfui force-unlock id` | Terraform's question and result | Terraform's errors | Terraform's |
| `tfui force-unlock -force id` | — | Status message | 0/1 |
| `tfui scaffold -yes` | HCL content | Status message | 0/1 |

## Exit Codes

| Code | Meaning | Scope |
|------|---------|-------|
| `0` | Success / no changes | All commands |
| `1` | Error / validation failure | All commands |
| `2` | Plan has changes, as terraform's `-detailed-exitcode`; forgets, moves, imports, output changes and action invocations count | `plan` command only |
| `3` | The highest level reaches the [threshold](../plugins/risk.md#fail-a-pipeline-on-a-level); the [report](#risk-report) is on stdout | `risk` command only |
| `130` | Interrupted by SIGINT | All commands |
| `143` | Terminated by SIGTERM | All commands |
| `129` | Hung up by SIGHUP, as when the terminal closes | All commands |

[`tfui apply` refusing a loaded plan](#pre-seeded-data-on-subcommands) exits 1. So do `tfui plan` and `tfui risk` on a
[loaded plan that failed](../plugins/plan.md#a-loaded-plan-that-failed), whether or not it has changes.

A flag or argument error that stops the command before its plugin runs exits 1. So does
[an error in `tfui.hcl`](../guides/configuration.md#what-stops-tfui), with nothing on stdout. A macro run's codes are in the
[macro language](macro-language.md#exit-codes).

### Interrupts

tfui owns SIGINT, SIGTERM and SIGHUP in the TUI and in every command that runs terraform, headless or not. The first
signal stops terraform gracefully: tfui interrupts each running terraform process once, ends the run, and waits for
terraform to exit, with no timeout, so terraform can release the state lock and write its state. The exception is a
Console evaluation: it is killed if it has not stopped 10 seconds after the interrupt, and that can leave the state lock
behind. tfui then runs plugin cleanup and exits 130 for SIGINT, 143 for SIGTERM or 129 for SIGHUP, whatever the plugin
would have returned. It writes nothing to stdout after a signal. A second signal, or any signal while tfui waits, ends
tfui at once: it kills a running Console evaluation, writes a note to stderr, runs plugin cleanup, and exits with the
code of that signal. A SIGHUP never forces the exit, because closing one terminal sends several, and after another
signal, or a quit that cut terraform off, it leaves the exit code as it is. The note is `terraform was stopped without
finishing`, or, for `force-unlock` without `-force`, `tfui state VERB` and, on a system other than Linux, for every command but a Console
evaluation, `tfui stopped without waiting for terraform, which may still be running`. A signal after terraform has
finished, while tfui writes output or runs plugin cleanup, ends tfui once cleanup has run, with the code of that signal
and without the note. tfui keeps the signals until the process exits, so one that arrives after the run returned, even a
SIGINT the parent process had set to ignore, still sets the exit code. A SIGHUP that the parent process had set to
ignore, as `nohup` does, stays ignored. On a system where terraform does not run in its own process group (anything but
Linux), terraform already receives the terminal's Ctrl+C, and tfui does not forward a SIGINT or SIGTERM again, except to
a Console evaluation, to start its 10 seconds. It does interrupt terraform on a first SIGHUP, which may have been sent
to tfui alone; when the terminal closed, terraform got the SIGHUP too and has already ended, without releasing its state
lock ([why terraform gets one interrupt](../decisions/interrupts-reach-terraform-once.md)).

`tfui force-unlock` without `-force` and `tfui state VERB` leave the terminal to terraform, which can ask a question
there. On every system,
the terminal's Ctrl+C then reaches terraform too, so tfui does not forward a SIGINT, not even one sent to tfui alone.
It interrupts terraform on a first SIGTERM or SIGHUP.

Quitting the TUI while terraform runs interrupts terraform the same way and writes
`Waiting for terraform to stop… (Ctrl+C again to force)` to stderr while tfui waits. The run was cut short, so tfui
treats it as SIGINT: no stdout, the plugin's stderr, exit 130. The same holds when a quit drops
the result a plugin verb waited for, even if terraform finished while the TUI closed. A quit after tfui took the result
keeps the run's own output and exit code, and a quit that leaves or declines a confirmation cuts nothing short. Over the
running log of `plan`, `apply` or `init`, `Ctrl+C` cancels terraform without quitting, and leaving after terraform has
ended keeps the cancelled run's own exit code and error. Leaving
`init`'s form without running init exits 0 and writes nothing. While an editor opened from the TUI holds the terminal,
tfui ignores SIGINT and SIGTERM, so a Ctrl+C there is the editor's; after a SIGHUP, the run ends once the editor has. A
macro run starts no terraform process and never waits: the first signal
stops its tape before the next command, or inside a `sleep` or `wait`.

## Plan tree view

`tfui plan` writes this to stdout unless `-json` is given:

```
+ aws_s3_bucket.logs
~ aws_iam_role.api
~ aws_security_group.web (phantom)
- aws_security_group.old
-/+ aws_instance.web
. aws_instance.legacy
~. aws_sqs_queue.jobs
+. aws_sns_topic.alerts
~ output.url

Plan: 1 to import, 2 to add, 2 to change, 2 to destroy.
Risk: high
```

Symbols: `+` create, `~` update, `-` delete, `-/+` replace, `.` forget, `~.` move, `+.` import. A resource that moves or
imports and also changes has the symbol of that change. An output that changes is `output.<name>`, after the resources,
without its value. `Risk:` appears only when a change carries risk.

The `Plan:` line is the one terraform prints for the plan:

- A replace counts as one to add and one to destroy.
- `N to import` comes first, only when the plan imports something. An import that also changes the resource counts there
  and under its change.
- ` Actions: N to invoke.` ends the line when applying invokes provider actions, which have no line in the list.
- Moves, forgets and outputs are in no count. A plan with nothing else has the line
  `Plan: 0 to add, 0 to change, 0 to destroy.`, and so does one with no changes; the list and the exit code tell them
  apart. Terraform itself prints no `Plan:` line when only outputs change or nothing does.

`(phantom)` after the address marks an update whose values differ only in null against an absent field:
[Phantom Changes](../plugins/phantom.md#what-counts-as-phantom) has the rules. It still counts as a change in the summary, the risk
and the exit code.

## Risk report

`tfui risk` writes a report when every change that must get a level has one, or when no change needs one. Otherwise it
writes only an error to stderr, also with `-json`. [Risk](../plugins/risk.md) explains the levels and the threshold.

### As JSON

```json
{
  "schema_version": "tfui.risk.report/v1",
  "input_schema_version": "tfui.risk.input/v1",
  "policy": {"kind": "custom", "id": "custom/sha256:32ae00…", "digest": "sha256:32ae00…"},
  "context": {"project": ".", "chdir": ".", "workspace": "default"},
  "plan_id": "sha256:dd08be…",
  "status": "complete",
  "overall_level": "critical",
  "counts": {"eligible": 1, "classified": 1, "not_assessed": 1},
  "levels": {"none": 0, "low": 0, "medium": 0, "high": 0, "critical": 1},
  "threshold": {"level": "high", "result": "met"},
  "resources": [
    {
      "address": "aws_db_instance.main", "deposed": null, "actions": ["delete"], "status": "classified",
      "level": "critical",
      "reasons": [{"code": "database-delete", "message": "Deletes or replaces a database.", "paths": []}]
    },
    {
      "address": "aws_s3_bucket.logs", "deposed": null, "actions": ["no-op"], "status": "not_assessed",
      "exclusion": "no_op"
    }
  ]
}
```

Every field is always present, except `level`, `reasons` and `exclusion`, which depend on `status`.

| Field | Value |
|---|---|
| `policy.kind`, `policy.id` | `builtin` and `builtin/v1`, or `custom` and `custom/` with the digest |
| `policy.digest` | `sha256:` and a hash of the names and contents of the policy's files |
| `context.project` | The project root, relative to the directory tfui was started in; `null` when it has no `tfui.hcl` |
| `context.chdir` | Where terraform runs, relative to the project root, or without one to the directory tfui was started in |
| `context.workspace` | The workspace |
| `plan_id` | `sha256:` and the SHA-256 of the plan's JSON, byte for byte |
| `status` | `complete`, or `empty` when no change needs a level |
| `overall_level` | The highest level; `null` when `status` is `empty` |
| `counts` | How many changes must get a level (`eligible`), have one (`classified`), and need none (`not_assessed`) |
| `levels` | How many changes have each level |
| `threshold.level` | The threshold, or `null` when it is `off` |
| `threshold.result` | `met`, `below`, `disabled` when the threshold is `off`, or `not_applicable` when `status` is `empty` |
| `resources` | Every change, sorted by `address` and then `deposed`, with `null` first |

| Field of a resource | Value |
|---|---|
| `address` | The resource's address, or `output.<name>` for an output |
| `deposed` | `null`, or the key of a [deposed object](risk-policy-contract.md#input) with the same address |
| `actions` | Terraform's actions, in terraform's order |
| `status` | `classified`, or `not_assessed` when the change needs no level |
| `level`, `reasons` | With `classified`: what [the policy returned](risk-policy-contract.md#result) |
| `exclusion` | With `not_assessed`, why: `pure_move`, `pure_import`, `read`, `no_op`, `forget` or `output_only`. A change that both moves and imports is a `pure_move` |

The names, values and meanings of `tfui.risk.report/v1` do not change, but new fields can appear: ignore those you do
not know. A change that would break a script gets a new `schema_version`.

### As text

```
Risk: critical
Policy: custom/sha256:32ae00…
Mutations: 1 eligible, 1 classified; 1 changes not assessed
Threshold: high (met)
delete aws_db_instance.main: critical
  database-delete: Deletes or replaces a database.
no-op aws_s3_bucket.logs: not assessed (no_op)
```

- When no change needs a level, the first line is `No eligible mutations (1 changes not assessed).`, and the threshold's
  line ends in `(not_applicable)`.
- Without a threshold, its line is `Threshold: off (disabled)`.
- `/` joins the actions of a replacement: `delete/create`. ` (deposed 00000001)` follows the address of a deposed object.
- ` [paths: [["after","memory_size"]]]` follows a reason that has paths.
- Changes that need no level come last.

### Errors of a risk policy

An error is a line `risk unavailable: <code>`, with ` for <address>` when it concerns one change; if several failed, it
names the first by address. The [policy contract](risk-policy-contract.md#error-codes) lists the codes. When terraform
fails, its own error is printed instead.

## Pipe Scenarios

### Standalone + pipe (fzf model)

```bash
# TUI renders on stderr, user reviews plan interactively.
# On quit, tree view flows to grep via stdout.
tfui plan | grep "aws_"

# TUI renders on stderr, user reviews plan interactively.
# On quit, JSON flows to jq via stdout.
tfui plan -json | jq '.resource_changes[].address'

# TUI renders on stderr for state browsing.
# On quit, addresses flow to wc.
tfui state | wc -l
```

In pipe scenarios, the TUI blocks the downstream process until the user quits. This is intentional — the user reviews interactively, then the result flows.

### Headless in scripts

```bash
# No TUI, immediate output:
CI=1 tfui plan -json | jq '.resource_changes[].address'

# Explicit -ci flag:
tfui validate -ci -json | jq '.valid'

# Auto-detected (stderr not TTY in most CI runners):
tfui plan -json > plan-output.json

# Inside an AI coding agent (CLAUDECODE / AI_AGENT set): bare invocations
# are already headless — no flags needed:
tfui plan
tfui validate
```

### Macro recording

```bash
# Headless; stdout: the terraform commands the tape would run
tfui -macro ./deploy.tape -plan ./plan.json
```

## Decisions and Tradeoffs

### Why TUI on stderr?

The fzf model is proven: render UI on stderr (or /dev/tty), emit result on stdout. This means:
- `tfui plan | jq` works — TUI is interactive while pipe stays clean
- stdout is always machine-parseable (no ANSI escape sequences mixed in)
- The TUI is feedback/interaction, stdout is data — clean Unix separation

### Why block until user quits?

The user reviews the plan interactively (expand/collapse, filter, inspect attributes), then presses `q` to exit. Only then does the output flow to stdout. This is the same UX as `fzf`, `less`, or `git log` with a pager — review, then exit, then the terminal has the result.

### Why `-ci` instead of auto-detecting stdout pipe?

When stdout is piped (`tfui plan | jq`), we still show the TUI on stderr. The user wants both: interactive review AND piped output. Auto-disabling TUI on pipe would break this.

`-ci` is the explicit "I don't want any TUI at all" signal; the other triggers are in [Mode resolution](#mode-resolution). Runners that set `CI=true`, such as GitHub Actions, run headless because their stderr is not a TTY.

### Why agent environments force headless

An AI agent may attach a terminal to the commands it runs, but nobody watches that terminal or presses a key. tfui would open the TUI there and never end. Checking for a terminal therefore does not help, so tfui checks the agent's environment variables first. There is no `-agent` flag, because `-ci` already does the same.

[Terraform for AI Coding Agents](../features/ai-agents.md) is the agent-facing overview.

### Why full TUI (`tfui` no args) uses stdout?

The full multi-plugin TUI has no single "result" to emit — it's a dashboard. Rendering on stdout (alt-screen) is standard for full-screen TUI apps. Only standalone mode (single plugin invocation) uses the stderr+stdout split, and `tfui -dry-run`, whose result is the recorded commands for review; they are shell-quoted and carry `-chdir=<dir>`, the directory terraform runs in (the `-chdir` member, else the [`basedir`](cli-reference.md#global-flags), else the project).
