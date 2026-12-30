---
layout: default
title: "tfui CLI Output: stdout, stderr and Headless Mode"
seo:
  description: "How tfui splits its output: the interactive TUI on stderr, structured output on stdout on exit, and -ci or CI=1 for headless runs that compose in pipes."
description: "Specifies what tfui writes to stdout and stderr in each mode, with exit codes."
audience: "Scripts and agents calling tfui, and contributors changing output"
---

# CLI I/O Contract

**Every `tfui <command>` opens its plugin standalone, with the TUI on stderr, and writes its output to stdout on exit.
A headless run has no TUI and writes the output as soon as the plugin is done.**

## Modes

| Mode | TUI | stdout | Selected by |
|------|-----|--------|-------------|
| **Standalone** | On stderr; the user reviews and confirms | The output, on exit | Default: `tfui <command>` with a TTY on stderr |
| **Headless** | None | The output, as soon as it is done | `-ci`, `CI=1`, an AI agent environment, or a stderr that is not a TTY |
| **Full TUI** | On stdout; on stderr with `-dry-run` | Nothing; the recorded commands with `-dry-run` | `tfui` with no command |

### Mode resolution

```
if -ci OR CI=1:                    → headless
if CLAUDECODE or AI_AGENT set:     → headless (AI agent environment)
if stderr not TTY:                 → headless (nowhere to render)
otherwise:                         → standalone TUI
```

Agent environment variables match on non-empty, because an agent can attach a terminal that nobody watches. `CI` matches
`1` exactly; `CI=true` does not match. Runners that set it, such as GitHub Actions, run headless because their stderr is not
a TTY.

`tfui` with no command opens the full TUI and needs a terminal, also with `-ci`. Only `-macro` runs it without one.

### What headless changes

- `taint`, `untaint` and `import` skip their confirmation.
- `tfui apply` requires `-auto-approve` or a plan file. Without them it exits 1 with "apply not allowed for non-interactive
  use" on stderr.
- The output and the exit codes are the same as in standalone mode.

## Rules

1. **stdout = data.** Never TUI rendering.
2. **stderr = TUI and status messages.** Never data.
3. **`-json` controls the format, and `-ci` the mode.** They work together or alone.
4. **A piped stdout keeps the TUI.** `tfui plan -json | jq` renders the TUI on stderr and sends the output to `jq` on exit.

## Full I/O Table

| Command | stdout | stdout with `-json` | stderr | Exit |
|---------|--------|---------------------|--------|------|
| `tfui plan` | [Tree view](#plan-tree-view) | Plan JSON | — | 0/1, or 0/1/2 with `-detailed-exitcode` |
| `tfui apply`, `tfui apply FILE` | — | — | "Apply complete. Resources: …" | 0/1 |
| `tfui state` | Addresses (one/line) | Array with the `address` and `type` of each resource, and `"tainted": true` on a tainted one | — | 0/1 |
| `tfui validate` | Diagnostics text | Diagnostics JSON | — | 0/1 |
| `tfui output` | `name = value` pairs | Outputs JSON | — | 0/1 |
| `tfui init` | "Initialized successfully." | The same | — | 0/1 |
| `tfui version` | Version text | Version JSON | — | 0/1 |
| `tfui risk` | [Risk report](#risk-report) as text | Risk report as JSON | With the threshold met, `risk threshold met: high >= high` (actual levels substituted) | 0/1/3 |
| `tfui taint addr` | — | — | "✓ Tainted addr", or "✓ Tainted 2 resources" | 0/1 |
| `tfui untaint addr` | — | — | "✓ Untainted addr", or "✓ Untainted 2 resources" | 0/1 |
| `tfui import addr id` | — | — | "✓ Imported id as addr" | 0/1 |
| `tfui -dry-run` | Recorded commands, one per line | JSON array of the commands | — | 0/1 |
| `tfui -macro tape` | [Recorded commands](macro-language.md#command-output-stdout), one per line | JSON array of the commands | — | [Its own](macro-language.md#exit-codes) |

### Headless failures

A command that fails exits 1, headless or not, with empty stdout and terraform's error on stderr. These write more:

- **`tfui plan -json`**, when tfui cannot read the document of a plan that terraform made, still prints the document.
- **`tfui plan` and `tfui risk` on a [loaded plan that failed](../plugins/plan.md#a-loaded-plan-that-failed)** still write
  their output. On stderr stands `Plan failed: terraform hit an error, so changes may be missing.`, then the line of a
  threshold that is met. When `tfui risk` cannot load or compile the policy, it writes only [that
  error](#errors-of-a-risk-policy).
- **`tfui validate`** that finds errors in the configuration prints them on stdout, and exits 1.
- **`tfui state`** still prints the resources when a removal or move in the view failed.
- **`tfui apply`** also says what was [applied before the failure](../plugins/apply.md#output-examples).
- **`tfui taint` and `tfui untaint`** of several addresses first say "1 of 2 tainted" when some were changed.
- **`tfui risk`** with a broken policy has [its own error](#errors-of-a-risk-policy).

### Imperative commands (direct execution, no TUI)

| Command | stdout | stderr | Exit |
|---------|--------|--------|------|
| `tfui workspace show` | Workspace name | — | 0/1 |
| `tfui workspace list` | Workspace names, one per line, after `* ` for the selected one and two spaces for the others | — | 0/1 |
| `tfui workspace select name`, `new name`, `delete name` | — | Status message | 0/1 |
| `tfui output name`, with or without `-raw` or `-json` | What `terraform output` prints | Terraform's errors | Terraform's |
| `tfui state VERB ...` | What terraform prints | The same | Terraform's |
| `tfui force-unlock id` | Terraform's question and result | Terraform's errors | Terraform's |
| `tfui force-unlock -force id` | — | Status message | 0/1 |
| `tfui scaffold -yes` | HCL content | Status message | 0/1 |

## Exit Codes

| Code | Meaning | Scope |
|------|---------|-------|
| `0` | Success | All commands |
| `1` | Error / validation failure | All commands |
| `2` | The plan has changes; forgets, moves, imports, output changes, action invocations and what a refresh-only plan records count | `plan -detailed-exitcode` only, as in terraform |
| `3` | The highest level reaches the [threshold](../plugins/risk.md#fail-a-pipeline-on-a-level); the [report](#risk-report) is on stdout | `risk` command only |
| `130` | Interrupted by SIGINT | All commands |
| `143` | Terminated by SIGTERM | All commands |
| `129` | Hung up by SIGHUP, as when the terminal closes | All commands |

A plan that failed exits 1, whether or not it has changes. A flag or argument error exits 1, and so does
[an error in `tfui.hcl`](../guides/configuration.md#what-stops-tfui), both with nothing on stdout.

### Interrupts

This holds for SIGINT, SIGTERM and SIGHUP, in the TUI and in every command that runs terraform:

- **The first signal** interrupts terraform once. tfui waits until terraform ends, with no timeout, so that it can release
  the state lock and write its state. Then tfui exits with the code of the signal, and writes nothing to stdout.
- **A second signal** ends tfui at once, with the code of that signal and a note on stderr: `terraform was stopped without
  finishing`, or `tfui stopped without waiting for terraform, which may still be running`. A SIGHUP never forces the exit.
- **Quitting the TUI while terraform runs** counts as SIGINT: tfui writes `Waiting for terraform to stop… (Ctrl+C again to
  force)` to stderr, and exits 130.
- **`Ctrl+C` over the running log** of `plan`, `apply` or `init` stops terraform without quitting. When you then leave, the
  cancelled run keeps its own exit code and error.
- **A Console evaluation** is killed if it has not stopped 10 seconds after the interrupt. That can leave the state lock
  behind.

A SIGHUP that the parent process had set to ignore, as `nohup` does, stays ignored. [Interrupts reach
terraform once](../decisions/interrupts-reach-terraform-once.md) says who interrupts terraform on each system.

Leaving `init`'s form without running init exits 0 and writes nothing.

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
without its value.

`Risk:` is the highest risk among the changes. It is missing when no change carries risk, and when
[the risk policy has an error](#errors-of-a-risk-policy).

The `Plan:` line is the one terraform prints for the plan:

- A replace counts as one to add and one to destroy.
- `N to import` comes first, only when the plan imports something. An import that also changes the resource counts there
  and under its change.
- A [refresh-only plan](../plugins/plan.md#destroy-and-refresh-only-plans) has `Plan: N changed outside terraform [refresh-only]`.
- ` Actions: N to invoke.` ends the line when applying invokes provider actions, which have no line in the list.
- Moves, forgets and outputs are in no count. A plan with nothing else has the line
  `Plan: 0 to add, 0 to change, 0 to destroy.`, and so does one with no changes.

`(phantom)` after the address marks an update whose values differ only in null against an absent field. A script that reads
addresses [strips the mark](../plugins/phantom.md#on-the-command-line). The change still counts in the summary, the risk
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

An error is a line `risk unavailable: <code>` on stderr. The [policy contract](risk-policy-contract.md#error-codes) lists the codes.

`tfui risk` then writes no report and exits 1. When the error concerns one change, its line ends in ` for <address>`; if
several failed, it names the first by address. `tfui plan` writes the line without an address, and keeps its output and its
exit code.

## Decisions and Tradeoffs

### Why TUI on stderr?

As in fzf, the UI on stderr leaves stdout to the result. So `tfui plan -json | jq` works, and no ANSI escape sequence gets into
the pipe. The full TUI has no result to print, so it uses stdout, except with `-dry-run`.

### Why `-ci` instead of auto-detecting stdout pipe?

Whoever pipes stdout can still want to review the plan first. `-ci` is the explicit "I don't want any TUI at all" signal.
