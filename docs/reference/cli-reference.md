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

Each command opens its plugin standalone, with the TUI on stderr, or runs headless. The
[CLI I/O contract](cli-io-contract.md) says which mode a run takes, what each command writes to stdout and stderr,
and the exit codes.

## Commands

Phantom and blast radius are TUI plugins (`P`, `B`) with no command of their own.

### `tfui` (no command)

Launches the full interactive TUI with all plugins, home screen, and inter-plugin navigation.

```bash
tfui                           # Full TUI in current directory
tfui -project ./infra         # Full TUI rooted at ./infra
tfui -plan ./plan.json        # Full TUI with a pre-seeded plan (see Pre-seeded data)
tfui -state ./terraform.tfstate  # Full TUI with pre-loaded state
tfui -dry-run                  # Full TUI that records terraform commands instead of running them
tfui -target aws_instance.web  # Full TUI with aws_instance.web already pinned
```

| Flag | Default | Description |
|------|---------|-------------|
| `-dry-run` | `false` | Record terraform commands instead of running them; print them to stdout on exit |
| `-target` | | Start with this resource address pinned (repeatable, taken verbatim) |

`-dry-run` runs the same interactive TUI against the recording service that `-macro` uses, so no terraform command
runs and no state changes. Console records its command and says that the expression was not evaluated, in its prompt
too. Editing a resource's source (`e`) still opens your configured editor. The TUI renders on stderr, so stderr must
be a terminal (tfui exits 1 otherwise), and on exit stdout gets the recorded commands, one per line, or a JSON array
with `-json`. A signal ends the run with no stdout, as it does for every command.

Reads come only from `-plan` and `-state`: without them the plan, the state, the outputs and the diagnostics are
empty, which does not mean there is nothing to change.

Each printed command runs as written in a POSIX shell: arguments that need it are single-quoted
(`terraform state rm 'aws_instance.web["a"]'`). Every printed command, here and under
[Macros](#macros--macro--record), carries `-chdir=<dir>` right after the binary
(`terraform -chdir=/work/modules/vpc plan`), where `<dir>` is the directory terraform runs in: the `-chdir`
member, else the one that [`-config basedir=<dir>`](#global-flags) names, else the `-project` directory. Review them before piping them to a shell.

```bash
tfui -dry-run -plan ./plan.json -state ./state.json   # review the commands on exit
tfui -dry-run -json                                   # the commands as a JSON array
tfui -dry-run -record ./session/                      # frames, tape and commands
```

`-dry-run` belongs to `tfui` with no command; a subcommand rejects it as an unknown flag, except
[`tfui state VERB`](#tfui-state), where it is the flag of terraform.

`-target` on `tfui` with no command pins each address, so the session starts with that selection and you add or
remove pins as usual. A pin is not a target until you plan: opening Plan runs `terraform plan -target=<address>`
for each pin, and apply runs the plan file that plan produced. With `-dry-run`, the recorded `terraform plan`
carries the pins as `-target` flags.

With `-plan`, the pins mark their rows but do not narrow Plan while [the loaded plan](#pre-seeded-data--plan--state)
answers it: Plan shows every change in the file, with the `[targeted]` label only when the file's JSON has
`"complete": false` and no `"errored": true`. A
[loaded plan that failed](../plugins/plan.md#a-loaded-plan-that-failed) says so instead.

Repeat the flag per address; each value is taken verbatim, as on `tfui plan`. Each value is a resource address, as
you would pin in the TUI: a resource instance (`aws_instance.web[0]`) or a resource (`aws_instance.web`, all its
instances). A module path (`module.networking`) is not a pin, so tfui exits 1 and points you at `tfui plan -target`,
which takes module scopes. tfui does not check the addresses against the state or the plan: after a plan, a pin that
selects no change in it is dropped, as with pins set by hand. A resource pinned without its instance key selects every
listed instance of it: they all show as pinned, and `Space` on any one of them drops that pin.

The pins go to the member picked at startup: the directory you name, the one you pick in the Chdir screen, or a lone
member.
Leaving that screen any other way keeps them on the startup directory, and a member picked later starts without them.
When startup picks no member (`-plan` or `-state` and no directory named), they stay on the startup directory. Later
they end like every pin: on a chdir or workspace switch, or when an apply finishes. Going Home keeps them.

The command on the line decides the meaning of `-target`: with no command it pins (`tfui -target X`); with `plan` or
`apply` it is that command's terraform target (`tfui plan -target X`), wherever it sits on the line. Any other
command rejects it as an unknown flag.

### `tfui plan`

Run terraform plan. Opens the plan plugin TUI for interactive review.

```bash
tfui plan                           # TUI: review plan interactively, tree view on exit
tfui plan -json                     # TUI: review plan, JSON output on exit
tfui plan -ci                      # No TUI: tree view to stdout immediately
tfui plan -ci -json                # No TUI: JSON to stdout immediately
tfui plan -target=aws_instance.web  # Targeted plan
tfui plan -target=a -target=b        # Repeat the flag per address
tfui plan -refresh=false            # Plan without refreshing the state first
tfui plan -replace=aws_instance.web # Plan to replace this resource; repeat the flag per address
tfui plan -lock=false               # Skip state locking for this run
tfui plan -lock-timeout=30s         # Retry a held lock for 30s
tfui plan -var 'region=eu-west-1'   # Set a variable; repeat the flag per variable
tfui plan -var-file=prod.tfvars     # Read variables from a file; repeat the flag per file
tfui plan -parallelism=5            # At most 5 concurrent operations
```

`-target` is repeatable and each value reaches terraform verbatim, so quoted
index keys work as typed: `-target='module.a["x y"]'`. There is no
comma-separated form — a comma is part of an address, not a separator.

`-refresh` and `-replace` work as in terraform. `-replace` is repeatable and taken verbatim, like `-target`.

Every plan of the session, replans included, keeps these two flags and `-target`, and adds the pins to the targets. So
after you apply a plan made with `-replace`, the next plan replaces the resource again. `-lock` and
`-lock-timeout` override `lock` and `lock_timeout` from `tfui.hcl` for every command of the session that
[takes a lock setting](../guides/configuration.md#which-commands-get-each-setting): the plans, and an apply, taint or
untaint you start from them.

`-var`, `-var-file` and `-parallelism` go over the settings of `tfui.hcl` in every plan and apply of the session:

- `-var name=value` overrides the `var` of that name. The value is everything after the first `=`, taken verbatim, so
  `-var 'x=a=b'` and `-var 'x=["a"]'` work as typed.
- `-var-file` adds a file after the `var_file` ones. The path reaches terraform as typed, and terraform reads a relative
  one from [the directory it runs in](../guides/configuration.md#name-the-directory), not from yours.
- `-parallelism` overrides `parallelism`. `0` counts as not given, so the setting of `tfui.hcl` stays.

Do not put a secret in `-var`: a macro prints the value in its commands, terraform writes its command line to
[its own log](#terraforms-log), and other users of the machine can see it in the process list. Set `TF_VAR_<name>` in the
environment instead, and declare the variable `sensitive`. Otherwise terraform's plan shows the value wherever a resource
or an output uses it, and so do tfui's screen and the frames that `-record` saves, however you pass it.

Unlike in terraform, the order on the command line does not matter between the two variable flags: `-var` and the `var`
settings override every var-file. When the member and workspace that the run starts in have `var` settings, `-var-file`
warns on stderr, before the TUI opens: `warning: var settings in tfui.hcl override -var-file; use -var to override them`.

A Context switch (another member or workspace) ends all these flags. A plan
[loaded with `-plan`](#pre-seeded-data--plan--state) ignores the variable flags, `-parallelism`, `-refresh` and
`-replace`, as it does `-target`.

With `-macro`, `tfui plan` refuses a loaded plan together with `-refresh` or `-replace`. It prints no command and exits 1
with, for example, `cannot record -replace with -plan: tfui cannot tell whether the loaded plan was made with it`. The
recorded commands make a new plan and apply it, and neither with the flag nor without it is that sure to be the plan on
the screen. `-target`, the variable flags and `-parallelism` are recorded.

### `tfui risk`

Give each planned change a [risk level](../plugins/risk.md), and print a [report](cli-io-contract.md#risk-report).

```bash
tfui risk -ci -plan ./plan.json
tfui risk -ci -plan ./plan.json -json -risk-threshold high
```

`-risk-threshold` (`off`, `none`, `low`, `medium`, `high`, `critical`; default `off`) overrides the Risk `threshold` setting for
this run; only `tfui risk` accepts it.

Without `-plan`, tfui runs `terraform plan`. When the highest level reaches the threshold, the command
[exits 3](cli-io-contract.md#exit-codes).

### `tfui apply`

Run terraform apply. Opens the plan view, where `a` applies the reviewed plan.

```bash
tfui apply                          # TUI: plan view, then confirmation, then progress
tfui apply -auto-approve           # TUI: skips plan review + confirmation, shows progress
tfui apply -ci -auto-approve       # No TUI: apply immediately
tfui apply -target=aws_instance.web # Plan view scoped to this address, then apply that plan
tfui apply -target=a -target=b      # Repeat the flag per address
tfui apply -lock=false              # Skip state locking for this run
tfui apply -lock-timeout=30s        # Retry a held lock for 30s
tfui apply -var 'region=eu-west-1'  # Set a variable; repeat the flag per variable
tfui apply -var-file=prod.tfvars    # Read variables from a file; repeat the flag per file
tfui apply -parallelism=5           # At most 5 concurrent operations
```

`-lock` and `-lock-timeout` override `lock` and `lock_timeout` from `tfui.hcl` for the
[commands that take them](../guides/configuration.md#which-commands-get-each-setting), the plans and the apply alike.
Omitting them keeps what `tfui.hcl` says. `-var`, `-var-file` and `-parallelism` work as in [`tfui plan`](#tfui-plan),
with or without `-auto-approve`. All these flags and `-target` last as long as those of `tfui plan` do.
`tfui apply` has no `-refresh` or `-replace`: run `tfui plan` with them and press `a`.

Standalone `tfui apply` is the TUI's plan → apply flow without the header: it
runs a plan and opens the plan view with the full diff. `a` applies that saved
plan after a confirmation; the session ends when the user leaves apply, after
it finishes or by declining the confirmation. `-auto-approve` skips the review and the prompt, and
terraform plans and applies in one run.

A live run refuses a plan [loaded with `-plan`](../plugins/plan.md#a-plan-loaded-with--plan) before terraform runs, with
or without `-auto-approve`: it exits 1 with `Nothing applied: a JSON plan cannot be applied`. Review that plan with
`tfui plan -plan`.

A [headless](cli-io-contract.md#mode-resolution) apply requires `-auto-approve`,
as `terraform apply` does. With no TTY to
approve from, tfui reproduces terraform's own error, "apply not allowed for
non-interactive use" (exit 1), rather than applying unconfirmed. Under
`-macro` the guard does not apply, because nothing runs.

### `tfui state`

Browse the state. With a verb, run the `terraform state` command of that name instead.

```bash
tfui state                          # TUI: browse resources interactively
tfui state -ci                     # No TUI: addresses to stdout
tfui state -json                    # TUI: JSON output on exit
tfui state list -id=i-123           # terraform state list -id=i-123
tfui state rm -dry-run a.b c.d      # terraform state rm -dry-run a.b c.d
tfui state pull > backup.tfstate    # terraform state pull
tfui state taint <address>...       # terraform taint, per address
tfui state untaint <address>...     # terraform untaint, per address
```

`tfui state VERB` opens no TUI, in a terminal too. Terraform gets the verb and everything behind it in the order you
typed it, reads your terminal or pipe, and prints its own answer; the exit code is terraform's. So `replace-provider`
asks its question, a verb that terraform does not know gets terraform's answer, and **`show` and `pull` print
sensitive values**.

- **Flags:** the [global flags](#global-flags) of tfui work before and behind the verb, except `-state`. Behind the verb it
  is terraform's flag: `tfui state rm -state=old.tfstate a.b` changes that file, not the project's state. Before the verb
  it is tfui's flag, which no verb uses. `-json` is always tfui's flag, and `identities`, which requires it, gets it too.
- **After `--`,** every argument goes to terraform, also one that looks like a flag of tfui.
- **Locking:** `rm`, `mv`, `push` and `replace-provider` lock as
  [`tfui.hcl` says](../guides/configuration.md#which-commands-get-each-setting), unless you pass `-lock` or
  `-lock-timeout`. tfui first asks terraform for the selected workspace, whose settings it uses.

`taint` and `untaint` are verbs of tfui only. They run at once, without asking, and in a terminal leave a view open until
you press `q`.

### `tfui taint`, `tfui untaint`

Mark resources for replacement, or clear the mark. Opens the taint or untaint
plugin TUI, which asks for confirmation.

```bash
tfui taint <address>...            # TUI: confirm, then terraform taint
tfui taint aws_instance.web -ci    # No TUI: taints at once
tfui untaint <address>...          # TUI: confirm, then terraform untaint
```

Headless, they skip the confirmation ([what headless changes](cli-io-contract.md#what-headless-changes)).

### `tfui import`

Import existing infrastructure into state. Opens the import plugin TUI, which
asks for confirmation.

```bash
tfui import <address> <id>         # TUI: confirm, then terraform import
tfui import <address> <id> -ci     # No TUI: imports at once
```

Headless, it skips the confirmation ([what headless changes](cli-io-contract.md#what-headless-changes)).

### `tfui validate`

Run terraform validate. Opens the validate plugin TUI.

```bash
tfui validate                       # TUI: review diagnostics interactively
tfui validate -ci                  # No TUI: diagnostics to stdout
tfui validate -ci -json            # No TUI: JSON diagnostics to stdout
```

### `tfui output`

Show terraform outputs. Without a name, it opens the output plugin TUI. With a name, it prints that value and opens no
TUI, in a terminal too.

```bash
tfui output                         # TUI: browse outputs interactively
tfui output -ci                    # No TUI: name = value pairs to stdout
tfui output -ci -json              # No TUI: JSON to stdout
tfui output url                    # the value of "url", as terraform writes it
tfui output -raw url               # the value alone, without quotes or a newline at its end
tfui output -json url              # the value as JSON
```

| Flag | Default | Description |
|------|---------|-------------|
| `-raw` | `false` | Print the string, number or boolean of one output as plain text |

With a name or `-raw`, stdout and the exit code are those of `terraform output` with the same name and flags, and
terraform's error is on stderr. **A sensitive value is printed**, as terraform does.

### `tfui init`

Run terraform init. Standalone, `tfui init` opens a form with the init options and waits for `Enter`. Turning on `-upgrade` or `-reconfigure`, setting `-backend` or `-backend-config`, or a [headless run](cli-io-contract.md#mode-resolution) without `-macro` starts init at once; `-upgrade=false` alone does not.

```bash
tfui init                           # Open the form; Enter starts init
tfui init -upgrade                  # Start at once with -upgrade
tfui init -upgrade -backend=false   # Start at once with -upgrade -backend=false
tfui init -backend-config=path.hcl  # Start at once with -backend-config=path.hcl
tfui init -ci                       # Headless: start at once, no TUI
```

**Flags:**

| Flag | Default | Description |
|------|---------|-------------|
| `-upgrade` | `false` | Upgrade modules and plugins |
| `-reconfigure` | `false` | Reconfigure backend |
| `-backend` | `true` | Configure backend (`-backend=false` to skip) |
| `-backend-config` | — | Backend configuration values (repeatable) |

Init locks the state as [`tfui.hcl` says](../guides/configuration.md#which-commands-get-each-setting).

### `tfui version`

Show the version of tfui and of the terraform it runs, with the platform and the provider versions of the directory.
In tfui, type `:version`.

```bash
tfui version                        # TUI: shows version info
tfui version -ci                   # No TUI: version text to stdout
tfui version -ci -json             # No TUI: version JSON to stdout, as terraform version -json gives it
```

The JSON does not hold the version of tfui.

### `tfui workspace`

Workspace management operations (imperative, no TUI).

```bash
tfui workspace show                    # print current workspace name
tfui workspace list                    # list all workspaces
tfui workspace select <name>           # switch to workspace
tfui workspace new <name>              # create and switch to workspace
tfui workspace new <name> -lock=false  # create without locking state
tfui workspace delete <name>           # delete workspace
tfui workspace delete <name> -force    # delete non-empty workspace
```

| Flag | Applies to | Description |
|------|-----------|-------------|
| `-lock` | `new`, `delete` | Whether to lock the state; overrides `lock` from `tfui.hcl` |
| `-lock-timeout` | `new`, `delete` | How long to retry a held lock, such as `30s`; overrides `lock_timeout` from `tfui.hcl` |
| `-force` | `delete` | Force deletion of a non-empty workspace |

`new` and `delete` first ask terraform for the selected workspace, whose
[lock settings](../guides/configuration.md#which-commands-get-each-setting) they use. When terraform does not name it,
they change nothing and exit 1 with `terraform does not say which workspace is selected in <dir>`.

`plan` and `apply` accept `-lock` and `-lock-timeout` too — see their sections above.

### `tfui force-unlock`

Remove a terraform state lock (imperative, no TUI). Without `-force`, terraform asks first and reads the
answer from stdin; with nothing to read, it keeps the lock and exits 1.

```bash
tfui force-unlock <lock-id>          # terraform asks
tfui force-unlock -force <lock-id>  # does not ask (CI/scripts)
tfui force-unlock -chdir modules/vpc <lock-id>  # unlock a member's state
```

### `tfui scaffold`

Write a `tfui.hcl` that lists the [Terraform directories it finds](../guides/configuration.md#generate-the-file-with-scaffold),
and print it.

```bash
tfui scaffold              # asks what to include
tfui scaffold -yes        # includes everything it finds
tfui scaffold -force      # replaces an existing tfui.hcl
```

| Flag | Default | Description |
|------|---------|-------------|
| `-yes` | `false` | Write the file without asking, as a run without a terminal does |
| `-force` | `false` | Replace an existing `tfui.hcl`; without it, scaffold exits 1 |

## Global Flags

Every command accepts these flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-project` | `.` | Project root directory (where tfui.hcl lives) |
| `-terraform-bin` | `terraform` | Path to the terraform or tofu binary; `-config terraform.bin=X` takes precedence, and `tfui.hcl` `terraform { bin }` applies when neither is set |
| `-chdir` | | [The directory terraform runs in](../guides/configuration.md#name-the-directory); it must exist and hold `.tf` or `.tofu` files |
| `-config` | | Override a setting (repeatable, `key=value`): `terraform.bin`, or `basedir`, the directory terraform runs in when `-chdir` is not given |
| `-ci` | `false` | Run [headless](cli-io-contract.md#mode-resolution): no TUI, output as soon as the plugin is done |
| `-json` | `false` | JSON on stdout, for `plan`, `state`, `validate`, `output`, `version` and `risk` |
| `-plan` | | Pre-seed plan data from a [file or stdin](#file-arguments) |
| `-state` | | Pre-seed state data from a [file or stdin](#file-arguments) |
| `-macro` | | Run a tape (headless TUI recording) from a [file or stdin](#file-arguments) |
| `-record` | | Capture session frames to a directory |

`-ci` is one of the headless triggers; the others are in [Mode resolution](cli-io-contract.md#mode-resolution).

### Flag syntax

Every flag works with one dash or two: `-json` and `--json`. A value follows `=` or a space: `-target=X` or
`-target X`. An on/off flag takes its value only after `=`: `-lock=false`.

`tfui <command> -help` lists the flags of a command. Any other flag is an error, also one that
[only terraform has](#what-tfui-does-not-have), except behind the verb of [`tfui state VERB`](#tfui-state).

[`tfui state VERB`](#tfui-state) gives terraform everything after `--`. For the other commands, `-macro` and `-dry-run`
append it to the recorded `terraform plan` and `terraform apply` commands, and a live run does not forward it and says
so on stderr.

### Pre-seeded data (`-plan`, `-state`)

`-plan` takes plan JSON, the output of `terraform show -json <planfile>`; a
binary plan file is rejected with a hint to convert it. `-state` takes the
output of `terraform show -json` or `terraform state pull`.

Pre-seeded state answers the state reads (resource list and inspect), and a
pre-seeded plan answers Plan and Risk acquisition, instead of terraform. The
loaded data belongs to the directory the session starts in, `-chdir` included,
until you pick a directory in the Chdir screen or switch the workspace, after
which terraform runs.
tfui [does not apply such a plan](../plugins/plan.md#a-plan-loaded-with--plan). `tfui plan -json` returns the original Terraform show JSON bytes; `tfui risk -json` returns
the [risk report](cli-io-contract.md#risk-report).

```bash
tfui state -state ./state.json                 # standalone state TUI, browses pre-loaded state
terraform state pull | tfui state -state - -ci # addresses from piped state
tfui -plan ./plan.json -macro ./review.tape    # macro over a pre-seeded plan
```

A file is re-read when a mutation invalidates the data. `^r` also re-reads it: the `-plan` file in Plan, the `-state` file in State. When the file cannot be read or parsed, the view shows that error, and the next `^r` tries the same file again. Stdin is read once, so with `-plan -` Plan shows no `^r`.

### File arguments

`-macro`, `-plan` and `-state` each take one of these:

| Value | What tfui reads |
|-------|-----------------|
| `deploy.tape`, `../plans/plan.json` | The file, relative to the directory you call tfui from, also with `-chdir` or `-project` |
| `/tmp/plan.json` | The file at that absolute path |
| `file:///tmp/plan.json` | The file at the path after `file://` |
| `-` | stdin, for one of the three flags at a time |

### Macros (`-macro`, `-record`)

Macros are command generators, never executors. They record what terraform would run and output commands to stdout.

Every recorded command carries `-chdir=<dir>`, as [`tfui` with `-dry-run`](#tfui-no-command) describes.

Console records `terraform console </dev/null`, with its var-file and variable flags but without the expression, which
can hold a secret. Piped to `sh`, that command evaluates nothing, and the `</dev/null` keeps it from reading the commands after it as expressions.

`-macro` works on both the root command and subcommands. On root, it drives the full TUI headlessly for multi-plugin recording. On subcommands, it drives the standalone plugin headlessly with the macro service (recording commands without execution). [`workspace`](#tfui-workspace), [`force-unlock`](#tfui-force-unlock), [`output` with a name](#tfui-output) and [`state` with a verb of terraform](#tfui-state) have no screen: they record their command without playing the tape, and say so on stderr.

```bash
tfui -macro ./deploy.tape -plan ./plan.json            # inspect commands
tfui -macro ./deploy.tape -plan ./plan.json | sh       # user opts in to execute
```

`-record` is orthogonal to `-macro`. It captures ANSI frames + timing metadata to a directory, and enables debug logging (written as `session.log` in the same directory). Combined with `-macro`, it enables deterministic GIF generation from tapes. Without `-macro`, it records interactive sessions and generates a replayable tape. The frames and the tape hold [what you type](macro-language.md#recording--record).

See [Macro Language](macro-language.md) for the DSL reference and the macro [exit codes](macro-language.md#exit-codes).

## Environment Variables

| Variable | What it does in tfui |
|----------|----------------------|
| `TF_VAR_<name>`, `TF_DATA_DIR`, `TF_CLI_CONFIG_FILE`, those of a provider such as `AWS_PROFILE`, and every other one that is not in this table | Works as in terraform: tfui passes it on |
| `TF_CLI_ARGS_<command>`, such as `TF_CLI_ARGS_plan` | Terraform adds these flags to its command of that name. The flags that tfui always passes win: `-out`, `-lock`, `-lock-timeout`, `-parallelism` and `-refresh` for `plan`; `-lock`, `-parallelism` and `-refresh` for `apply`; `-backend`, `-get` and `-upgrade` for `init` |
| `TF_CLI_ARGS` | Terraform adds these flags to every command, also to the `terraform workspace show` that most tfui commands start with. A flag that `workspace show` does not have, such as `-lock=false`, stops them with terraform's error |
| `TF_WORKSPACE` | Stops every command that could run terraform with an error. Use `terraform workspace select` instead |
| `TF_LOG`, `TF_LOG_CORE`, `TF_LOG_PROVIDER`, `TF_LOG_PATH` | Write [terraform's log](#terraforms-log) to the file in `TF_LOG_PATH`. With a level and no `TF_LOG_PATH`, tfui warns, and there is no log file |
| `TF_INPUT` | Nothing for `init`, `plan`, `apply` and `import`: tfui passes `-input=false`, so terraform reports a variable without a value as an error |
| `TF_IN_AUTOMATION` | tfui sets it to `1`, except for `console`, `state VERB` and a `force-unlock` that asks |
| `TF_APPEND_USER_AGENT` | For `plan` and `apply`, tfui adds `HashiCorp-terraform-exec/<version>` to your value |
| `CI` | `1` runs `tfui <command>` [headless](cli-io-contract.md#mode-resolution). Any value that is not empty, `1` or not, turns off the colors |
| `CLAUDECODE`, `AI_AGENT` | Any value that is not empty runs `tfui <command>` [headless](cli-io-contract.md#mode-resolution) |
| `NO_COLOR` | Any value that is not empty turns off the colors |
| `CLICOLOR`, `CLICOLOR_FORCE` | `CLICOLOR=0` turns off the colors. `CLICOLOR_FORCE=1` turns them on where `CI`, `CLICOLOR` or the terminal turns them off, but not over `NO_COLOR` |
| `TERM`, `COLORTERM` | Tell tfui which colors the terminal has |
| `VISUAL`, `EDITOR` | The editor that `e` opens: `VISUAL`, else `EDITOR`, else `vi` |

### Terraform's log

Set `TF_LOG_PATH` to a file and `TF_LOG`, `TF_LOG_CORE` or `TF_LOG_PROVIDER` to a level to get
[terraform's log](https://developer.hashicorp.com/terraform/internals/debugging). The terraform commands that tfui runs
append to that file. A relative path is relative to the directory terraform runs in. The log can hold values from your
configuration.

```bash
TF_LOG=DEBUG TF_LOG_PATH="$PWD/terraform.log" tfui plan -ci
```

Without a level, the file stays empty. Without `TF_LOG_PATH`, three commands still get the level: `force-unlock` without
`-force` and `state VERB` print terraform's log on stderr, and `console` shows it in the error of an expression that fails.

## What tfui does not have

For everything in this section, run terraform in the same directory. It uses the same state and the same selected
workspace as tfui.

**Commands:** `destroy`, `fmt`, `get`, `graph`, `login`, `logout`, `metadata`, `modules`, `providers`, `query`,
`refresh`, `show`, `stacks` and `test`. `console` has another form in tfui:
[Console](../plugins/console.md), a view of `tfui` with no command.

**Flags:**

| Command | Flags of terraform that tfui does not have |
|---------|--------------------------------------------|
| Every command but `state VERB` | `-no-color` and `-input`. Leave them out: headless output has no colors, and terraform does not ask for values |
| `plan` | `-destroy`, `-refresh-only`, `-out`, `-generate-config-out` and `-detailed-exitcode`, whose [exit codes](cli-io-contract.md#exit-codes) `tfui plan` always has |
| `apply` | `-destroy`, `-refresh`, `-replace`, and a plan file as argument |
| `init` | `-migrate-state`, `-force-copy`, `-get`, `-lockfile`, and `-lock` and `-lock-timeout`, which `tfui.hcl` [can set](../guides/configuration.md#which-commands-get-each-setting) |
| `import` | `-var`, `-var-file`, `-lock` and `-lock-timeout`, which `tfui.hcl` [can set](../guides/configuration.md#which-commands-get-each-setting) |
| `workspace` | `select -or-create`, and `new -state`, which copies a state into the new workspace. `tfui workspace new` takes `-state` as [tfui's own flag](#global-flags) and copies nothing |

## Exit Codes

The exit codes are in the [CLI I/O contract](cli-io-contract.md#exit-codes); a macro run's are in the
[macro language](macro-language.md#exit-codes).
