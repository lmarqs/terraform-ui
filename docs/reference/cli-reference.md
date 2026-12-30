---
layout: default
title: CLI Reference — tfui Commands and Flags
seo:
  description: Complete command-line reference for tfui. All commands, flags and environment variables.
description: "Lists every tfui command and flag, with the environment variables that change its behavior."
audience: "Users scripting tfui, and contributors changing the CLI"
---

# CLI Reference

## Usage

```
tfui [flags]
tfui [command] [flags]
```

Each command opens its view standalone, with the TUI on stderr, or runs headless. The
[CLI I/O contract](cli-io-contract.md) says which mode a run takes, what each command writes to stdout and stderr,
and the exit codes.

## Commands

Phantom Changes and Blast Radius are views (`P`, `B`) with no command of their own.

### `tfui` (no command)

Opens the full TUI: Home and every view.

```bash
tfui                           # in the current directory
tfui -project ./infra          # rooted at ./infra
tfui -plan ./plan.json         # with a loaded plan (see Pre-seeded data)
tfui -state ./state.json       # with a loaded state
tfui -dry-run                  # records terraform commands instead of running them
tfui -target aws_instance.web  # every plan has this target
```

| Flag | Default | Description |
|------|---------|-------------|
| `-dry-run` | `false` | Record terraform commands instead of running them; print them to stdout on exit |
| `-target` | | Target of every plan of the session, as in [`tfui plan`](#tfui-plan) |

With `-dry-run`, no terraform command runs and no state changes. The TUI needs a terminal on stderr. On exit, stdout gets
the recorded commands, one per line, or a JSON array with `-json`. Reads come only from `-plan` and `-state`: without them
the plan, the state, the outputs and the diagnostics are empty, which does not mean there is nothing to change.

Each printed command runs as written in a POSIX shell. It carries `-chdir=<dir>`, the directory terraform runs in, right
after the binary: `terraform -chdir=/work/modules/vpc state rm 'aws_instance.web["a"]'`. Review the commands before
piping them to a shell.

A subcommand rejects `-dry-run`, except [`tfui state VERB`](#tfui-state), where it is the flag of terraform.

### `tfui plan`

Run terraform plan and [review it](../plugins/plan.md).

```bash
tfui plan                           # TUI: review the plan, tree view to stdout on exit
tfui plan -ci                       # No TUI: tree view to stdout
tfui plan -json                     # JSON instead of the tree view, with or without -ci
tfui plan -target=aws_instance.web -target=aws_s3_bucket.logs  # Plan only these addresses
tfui plan -replace=aws_instance.web # Plan to replace this resource
tfui plan -destroy                  # Plan to destroy
tfui plan -refresh-only             # Plan only what changed outside terraform
tfui plan -refresh=false            # Plan without refreshing the state first
tfui plan -lock=false               # Skip state locking for this run
tfui plan -lock-timeout=30s         # Retry a held lock for 30s
tfui plan -var 'region=eu-west-1'   # Set a variable
tfui plan -var-file=prod.tfvars     # Read variables from a file
tfui plan -parallelism=5            # At most 5 concurrent operations
tfui plan -out=prod.tfplan          # Save the plan in this file, which tfui does not delete
```

Repeat `-target`, `-replace`, `-var` and `-var-file` for more than one. A comma in `-target` or `-replace` is part of the
address, and quoted index keys work as typed: `-target='module.a["x y"]'`.

These flags last for the session, replans included, until you switch the directory or the workspace:

- `-target` adds to the pins.
- After you apply a plan made with `-replace`, the next plan replaces the resource again.
- `-lock` and `-lock-timeout` win over `tfui.hcl` in every command that
  [takes a lock setting](../guides/configuration.md#which-commands-get-each-setting), such as an apply or a taint that you
  start from the plan.
- `-var`, `-var-file` and `-parallelism` win over `tfui.hcl` in every plan and apply. The last `-var` or `-var-file` that
  sets a variable wins. Terraform reads a relative path from
  [the directory it runs in](../guides/configuration.md#name-the-directory), not from yours.

**Do not put a secret in `-var`.** A macro prints the value in its commands, terraform writes it to
[its own log](#terraforms-log), and other users of the machine can see it in the process list. Set `TF_VAR_<name>` in the
environment instead, and declare the variable `sensitive`. Otherwise the plan, tfui's screen and the frames that `-record`
saves show the value wherever a resource or an output uses it.

### `tfui risk`

Give each planned change a [risk level](../plugins/risk.md), and print a [report](cli-io-contract.md#risk-report).

```bash
tfui risk -ci -plan ./plan.json
tfui risk -ci -plan ./plan.json -json -risk-threshold high
```

`-risk-threshold` (`off`, `none`, `low`, `medium`, `high`, `critical`; default `off`) overrides the Risk `threshold` setting for
this run. When the highest level reaches it, the command [exits 3](cli-io-contract.md#exit-codes).

Without `-plan`, tfui runs `terraform plan`.

### `tfui apply`

Run terraform apply.

```bash
tfui apply                          # TUI: review the plan, confirm, watch the apply
tfui apply prod.tfplan              # TUI: applies this saved plan at once, without asking
tfui apply -auto-approve            # TUI: plans and applies in one run, without review or question
tfui apply -ci -auto-approve        # No TUI: the same
tfui apply -target=aws_instance.web # Review and apply only this address
```

`-target`, `-lock`, `-lock-timeout`, `-var`, `-var-file` and `-parallelism` work as in [`tfui plan`](#tfui-plan), also with
`-auto-approve`.

`tfui apply` opens [Plan](../plugins/plan.md), and `a` there applies that saved plan after a confirmation. The session ends
when you leave Apply.

`tfui apply FILE` applies exactly the saved plan and does not ask. tfui never deletes the file. Terraform reads a relative
path from [the directory it runs in](../guides/configuration.md#name-the-directory).

A [headless](cli-io-contract.md#mode-resolution) apply requires `-auto-approve` or a plan file. Without them, tfui exits 1
with "apply not allowed for non-interactive use". Under `-macro` neither is needed, because nothing runs.

### `tfui state`

Browse the state. With a verb, run the `terraform state` command of that name instead.

```bash
tfui state                          # TUI: browse the state, addresses to stdout on exit
tfui state -ci                      # No TUI: addresses to stdout
tfui state -json                    # JSON instead of addresses, with or without -ci
tfui state list -id=i-123           # terraform state list -id=i-123
tfui state rm -dry-run a.b c.d      # terraform state rm -dry-run a.b c.d
tfui state pull > backup.tfstate    # terraform state pull
tfui state taint <address>...       # terraform taint, per address
tfui state untaint <address>...     # terraform untaint, per address
```

`tfui state VERB` opens no TUI, in a terminal too. Terraform gets the verb and everything behind it, and
reads your terminal or pipe; the exit code is terraform's. **`show` and `pull` print sensitive values**.

- **Flags:** the [global flags](#global-flags) of tfui work before and behind the verb, except `-state`. Behind the verb it
  is terraform's flag: `tfui state rm -state=old.tfstate a.b` changes that file, not the project's state.
- **Locking:** `rm`, `mv`, `push`, `replace-provider`, `taint` and `untaint` lock as
  [`tfui.hcl` says](../guides/configuration.md#which-commands-get-each-setting), unless you pass `-lock` or
  `-lock-timeout`.

`taint` and `untaint` are verbs of tfui only. They run once for each address, in order, and stop at the first that fails,
with its exit code.

### `tfui taint`, `tfui untaint`

Mark resources for replacement, or clear the mark.

```bash
tfui taint <address>...            # TUI: confirm, then terraform taint
tfui taint <address>... -ci        # No TUI: taints at once
tfui untaint <address>...          # TUI: confirm, then terraform untaint
```

### `tfui import`

Import existing infrastructure into state.

```bash
tfui import <address> <id>         # TUI: confirm, then terraform import
tfui import <address> <id> -ci     # No TUI: imports at once
```

### `tfui validate`

Run terraform validate.

```bash
tfui validate                      # TUI: browse the errors and warnings
tfui validate -ci                  # No TUI: errors and warnings to stdout
tfui validate -ci -json            # No TUI: JSON to stdout
```

### `tfui output`

Show terraform outputs. With a name, it prints that value and opens no TUI, in a terminal too.

```bash
tfui output                        # TUI: browse the outputs
tfui output -ci                    # No TUI: name = value pairs to stdout
tfui output -ci -json              # No TUI: JSON to stdout, sensitive values included
tfui output url                    # the value of "url", as terraform writes it
tfui output -raw url               # a string, number or boolean alone, without quotes or a newline at its end
tfui output -json url              # the value as JSON
```

With a name, **a sensitive value is printed**.

### `tfui init`

Run terraform init. In a terminal, `tfui init` opens a form with the options and waits for `Enter`. With a flag of
`terraform init`, or in a [headless run](cli-io-contract.md#mode-resolution) without `-macro`, init starts at once.

```bash
tfui init                           # Open the form; Enter starts init
tfui init -upgrade -backend=false   # Start at once with these flags
tfui init -ci                       # Headless: start at once, no TUI
```

Init locks the state as [`tfui.hcl` says](../guides/configuration.md#which-commands-get-each-setting).

### `tfui version`

Show the version of tfui and of the terraform it runs, with the platform and the provider versions of the directory.
In tfui, type `:version`.

```bash
tfui version                       # TUI
tfui version -ci                   # No TUI: text to stdout
tfui version -ci -json             # No TUI: JSON of terraform version -json, without the version of tfui
```

### `tfui workspace`

Manage workspaces, without a TUI.

```bash
tfui workspace show                    # print current workspace name
tfui workspace list                    # list all workspaces
tfui workspace select <name>           # switch to workspace
tfui workspace new <name>              # create and switch to workspace
tfui workspace delete <name>           # delete workspace, without asking
tfui workspace delete <name> -force    # delete non-empty workspace
```

`new` and `delete` use the [lock settings](../guides/configuration.md#which-commands-get-each-setting) of the selected
workspace, unless you pass `-lock` or `-lock-timeout`.

### `tfui force-unlock`

Remove a terraform state lock, without a TUI. Without `-force`, terraform asks first and reads the
answer from stdin; with nothing to read, it keeps the lock and exits 1.

```bash
tfui force-unlock <lock-id>          # terraform asks
tfui force-unlock -force <lock-id>   # does not ask (CI/scripts)
```

### `tfui scaffold`

Write a `tfui.hcl` that lists the [Terraform directories it finds](../guides/configuration.md#generate-the-file-with-scaffold),
and print it.

| Flag | Default | Description |
|------|---------|-------------|
| `-yes` | `false` | Write the file without asking, as a run without a terminal does |
| `-force` | `false` | Replace an existing `tfui.hcl`; without it, scaffold exits 1 |

## Global Flags

Every command accepts these flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-project` | `.` | Project root directory (where tfui.hcl lives) |
| `-terraform-bin` | `terraform` | Path to the terraform or tofu binary. [What wins](../guides/configuration.md#the-terraform-binary) when it is also set elsewhere |
| `-chdir` | | [The directory terraform runs in](../guides/configuration.md#name-the-directory); it must exist |
| `-config` | | Override a setting (repeatable, `key=value`): `terraform.bin`, or `basedir`, the directory terraform runs in when `-chdir` is not given |
| `-ci` | `false` | Run [headless](cli-io-contract.md#mode-resolution): no TUI, output as soon as the command is done |
| `-json` | `false` | JSON on stdout, for `plan`, `state`, `validate`, `output`, `version` and `risk` |
| `-plan` | | [Load a plan](#pre-seeded-data--plan--state) from a [file or stdin](#file-arguments) |
| `-state` | | [Load a state](#pre-seeded-data--plan--state) from a [file or stdin](#file-arguments) |
| `-macro` | | [Play a tape](#macros--macro--record) from a [file or stdin](#file-arguments) |
| `-record` | | [Save the frames](#macros--macro--record) of the session in a directory |

### Flag syntax

Every flag works with one dash or two: `-json` and `--json`. A value follows `=` or a space: `-target=X` or
`-target X`. An on/off flag takes its value only after `=`: `-lock=false`.

A command that runs a terraform command takes its flags, except [a few](#what-tfui-does-not-have), and passes them on in the
order you type them. `tfui <command> -help` lists them. Any other flag is an error, except behind the verb of
[`tfui state VERB`](#tfui-state).

Everything after `--` goes to terraform as typed, so you can also use a flag of a newer terraform that tfui does not know.
`tfui apply` gives it to its `terraform plan`, or with `-auto-approve` or a plan file to `terraform apply`.

### Pre-seeded data (`-plan`, `-state`)

`-plan` takes plan JSON, the output of `terraform show -json <planfile>`, not the plan file itself. `-state` takes the
output of `terraform show -json` or `terraform state pull`.

**tfui only reads the file. What you do in the view, such as deleting a resource, changes the project's live state.**

```bash
tfui state -state ./state.json                 # browse a loaded state
terraform state pull | tfui state -state - -ci # addresses from a piped state
tfui -plan ./plan.json -macro ./review.tape    # macro over a loaded plan
```

tfui shows the loaded data instead of asking terraform. The data belongs to the directory the session starts in. Once you
pick a directory in the Chdir screen or switch the workspace, terraform runs.

- **A loaded plan [cannot be applied](../plugins/plan.md#a-plan-loaded-with--plan)**, and the flags that shape a plan, such
  as `-target` and `-var`, do not change it.
- **`Ctrl+r` reads the file again**, in Plan or in State. So does tfui after a change to the state. Stdin is read once.
- **With `taint`, `untaint`, `import`, `workspace new` and [`state VERB`](#tfui-state)**, `-state=FILE` is terraform's own
  flag: the command works on that state file.

### File arguments

`-macro`, `-plan` and `-state` each take one of these:

| Value | What tfui reads |
|-------|-----------------|
| `deploy.tape`, `../plans/plan.json` | The file, relative to the directory you call tfui from, also with `-chdir` or `-project` |
| `/tmp/plan.json`, `file:///tmp/plan.json` | The file at that absolute path |
| `-` | stdin, for one of the three flags at a time |

### Macros (`-macro`, `-record`)

`-macro` plays a [tape](macro-language.md) of keys without a TUI, on `tfui` or on a command. It runs no terraform: it prints
the commands that terraform would run.

`-record` saves the frames of a session, with or without `-macro`, and a debug log. The frames and the tape hold
[what you type](macro-language.md#recording--record).

[`workspace`](#tfui-workspace), [`force-unlock`](#tfui-force-unlock), [`output` with a name](#tfui-output) and
[`state` with a verb of terraform](#tfui-state) have no screen: with `-macro` they record their command without playing the
tape, and say so on stderr.

## Environment Variables

| Variable | What it does in tfui |
|----------|----------------------|
| `TF_VAR_<name>`, `TF_DATA_DIR`, `TF_CLI_CONFIG_FILE`, those of a provider such as `AWS_PROFILE`, and every other one that is not in this table | Works as in terraform: tfui passes it on |
| `TF_CLI_ARGS_<command>`, such as `TF_CLI_ARGS_plan` | Terraform adds these flags to its command of that name. The flags that you give tfui or set in `tfui.hcl` win |
| `TF_CLI_ARGS` | Terraform adds these flags to every command, also to the `terraform workspace show` that most tfui commands start with. A flag that `workspace show` does not have, such as `-lock=false`, stops them with terraform's error |
| `TF_LOG`, `TF_LOG_CORE`, `TF_LOG_PROVIDER`, `TF_LOG_PATH` | Write [terraform's log](#terraforms-log) |
| `TF_INPUT` | Nothing for `init`, `plan`, `apply` and `import`: tfui passes `-input=false`, so terraform reports a variable without a value as an error |
| `TF_IN_AUTOMATION` | tfui sets it to `1`, except for `console`, `state VERB` and a `force-unlock` that asks |
| `CI` | `1` runs `tfui <command>` [headless](cli-io-contract.md#mode-resolution). Any value that is not empty, `1` or not, turns off the colors |
| `CLAUDECODE`, `AI_AGENT` | Any value that is not empty runs `tfui <command>` [headless](cli-io-contract.md#mode-resolution) |
| `NO_COLOR` | Any value that is not empty turns off the colors |
| `CLICOLOR`, `CLICOLOR_FORCE` | `CLICOLOR=0` turns off the colors. `CLICOLOR_FORCE=1` turns them on where `CI`, `CLICOLOR` or the terminal turns them off, but not over `NO_COLOR` |
| `TERM`, `COLORTERM` | Tell tfui which colors the terminal has |
| `VISUAL`, `EDITOR` | The editor that `e` opens: `VISUAL`, else `EDITOR`, else `vi` |

### Terraform's log

Set `TF_LOG_PATH` to a file and `TF_LOG`, `TF_LOG_CORE` or `TF_LOG_PROVIDER` to a level to get
[terraform's log](https://developer.hashicorp.com/terraform/internals/debugging). Without `TF_LOG_PATH`, tfui warns and there
is no log file. A relative path is relative to the directory terraform runs in. The log can hold values from your
configuration.

```bash
TF_LOG=DEBUG TF_LOG_PATH="$PWD/terraform.log" tfui plan -ci
```

## What tfui does not have

For everything in this section, run terraform in the same directory. It uses the same state and the same selected
workspace as tfui.

**Commands:** `destroy`, `fmt`, `get`, `graph`, `login`, `logout`, `metadata`, `modules`, `providers`, `query`,
`refresh`, `show`, `stacks` and `test`. `console` has another form in tfui:
[Console](../plugins/console.md), a view of `tfui` with no command.

**Flags:**

| Command | Flags of terraform that tfui does not have |
|---------|--------------------------------------------|
| Every command but `state VERB` | `-no-color` and `-input`. Leave them out: headless output has no colors, and terraform does not ask for values. `-json`, `-config` and, in commands that [load data](#pre-seeded-data--plan--state), `-state` are [tfui's own flags](#global-flags) |
| `plan` | `-detailed-exitcode`, whose [exit codes](cli-io-contract.md#exit-codes) `tfui plan` always has |
