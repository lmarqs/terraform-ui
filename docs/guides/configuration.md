---
layout: default
title: "Configure tfui with tfui.hcl"
parent: Guides — Getting Started with Terraform UI
nav_order: 2
seo:
  description: "Configure tfui for a Terraform project with an optional tfui.hcl file in the project root. Configuration only adds to the defaults: tfui works with none."
description: "Guides a user through configuring tfui.hcl for a project and its members, and lists every setting no plugin owns."
audience: "Users who know Terraform and want tfui to manage several root modules, workspaces or var-files"
---

# Configuration

tfui runs with no configuration. To work on a project with several root modules, or to give terraform var-files,
variables and lock settings per workspace, add a `tfui.hcl` to the project root:

1. Create `tfui.hcl` in the project root, with one `member` block per root module.
2. Optionally add a `tfui.hcl` inside a member directory for that member's var-files, variables and workspaces.
3. Run `tfui` in the project root and pick a member.

`tfui scaffold` writes the root file for you ([Scaffold](scaffold.md)).

## With and without tfui.hcl

tfui reads `tfui.hcl` from the project directory: `-project`, default the current directory.

| | Zero-config: no `tfui.hcl` | With `tfui.hcl` |
|---|---|---|
| Where terraform runs | The project directory, or [the one you name](#name-the-directory) | The member you pick, or [the directory you name](#name-the-directory) |
| Settings | None: terraform's own defaults | The root file, the member's `tfui.hcl` and the matching workspace block |

## The root file

```hcl
# tfui.hcl (project root)

terraform {
  bin = "terraform"    # or "tofu", "terragrunt", or a full path
}

member "modules/vpc" {}
member "modules/ecs" {}
member "environments/prod" {}

defaults {
  parallelism = 10
  lock        = true

  var_file "common.tfvars" {}

  plugin "risk" {
    enabled = false
  }
}
```

Every block is optional, and an empty `tfui.hcl` is valid. When the file has no `member` blocks, the project root
itself is the only member.

A root file with no `terraform`, `member` or `defaults` block can instead hold the `var_file`, `var` and `workspace`
blocks of [a member's file](#a-members-tfuihcl), which then apply to the project root. The two kinds cannot be mixed in
one file: beside a root block, put `var_file` in `defaults`, and for `var` or `workspace` move the root module to a
member directory of its own, with its own `tfui.hcl`.

| Block or attribute | What it does |
|---|---|
| `terraform { bin }` | The binary tfui runs; see [Binary resolution](#binary-resolution) |
| `member "<dir>" {}` | A directory, relative to the project root, that tfui can run terraform in |
| `defaults { parallelism }` | Passed to terraform as `-parallelism`; `0` is terraform's default of 10, and a negative number is an error |
| `defaults { lock }` | Passed to terraform as `-lock` |
| `defaults { lock_timeout }` | Passed to terraform as `-lock-timeout`, a quoted duration such as `"30s"` |
| `defaults { var_file "<path>" {} }` | Passed to terraform as `-var-file`, before the member's var-files |
| `defaults { plugin "<id>" { … } }` | Enables or disables a plugin, and sets its options |
| `defaults { risk_policy }` | Selects the [risk policy](../reference/risk-policy-contract.md#source-selection) |

A `var_file` path is relative to the member directory terraform runs in, at every level.

Plugin settings are read only from `plugin` blocks inside the root file's `defaults` block. `enabled = false` keeps
the plugin out of tfui: its key does nothing, and its commands report that it is disabled and exit 1. Each
[feature page](../features/index.md) lists the options that plugin reads.

A `targets` option on `plugin "plan"` stops tfui with an error: remove it, and use `-target` or pins.

## A member's tfui.hcl

A `tfui.hcl` inside a member directory adds var-files, variables and per-workspace settings for that member:

```hcl
# modules/vpc/tfui.hcl

var_file "base.tfvars" {}
var "region" { value = "us-east-1" }

workspace "production" {
  lock_timeout = "30s"
  var_file "prod.tfvars" {}
  var "environment" { value = "prod" }
}

workspace "dev-*" {
  var_file "dev.tfvars" {}
  var "environment" { value = "dev" }
}
```

| Block or attribute | Where | What it does |
|---|---|---|
| `var_file "<path>" {}` | Top level or `workspace` | Passed to terraform as `-var-file` |
| `var "<name>" { value = "…" }` | Top level or `workspace` | Passed to terraform as `-var <name>=<value>`; `value` is a string, so quote numbers and booleans too |
| `workspace "<name>" { … }` | Top level | Settings used only when that workspace is selected |
| `lock_timeout` | `workspace` only | Passed to terraform as `-lock-timeout` |
| `risk_policy` | Top level or `workspace` | Selects the [risk policy](../reference/risk-policy-contract.md#source-selection); not read when the member is the project root |

The `terraform`, `member`, `defaults` and `plugin` blocks belong to the root file only.

### Workspace matching

A `workspace` block matches the selected workspace by name, or by a glob pattern such as `dev-*`:

- An exact name beats a glob.
- Among globs, the first one declared wins.
- With no match, only the member's top-level settings apply.

tfui asks terraform for the selected workspace before it runs a command there, except for
`tfui workspace show`, `list` and `select` and `tfui force-unlock`, which use no setting. When terraform cannot name it,
or prints no name, tfui exits 1. With `-plan` or `-state` it still shows what that file holds, with the settings of `default`, but whatever would
run terraform fails with the same error: `tfui plan -plan plan.json` works, and `tfui apply -state state.json` exits 1.

tfui works in the workspace that terraform has selected, and exits 1 before it starts terraform when
`TF_WORKSPACE` is set to a non-empty value, with `-plan` or `-state` too: unset it and use `terraform workspace select`.

## What stops tfui

tfui never skips a setting in a file it checks. When the file does not parse, cannot be read, or holds a block,
argument, plugin ID or plugin option that tfui does not read there, or a value of the wrong type, tfui exits 1 before it
runs terraform. The error names the file, and the line when there is one, and says what to do when tfui knows:

```
Error: /work/infra/tfui.hcl:5: plugin "risk" has no option "threshhold"

hint: plugin "risk" reads enabled, threshold
```

Four commands do not need the settings, and run beside a file with such an error:

- `help`, `completion` and [`scaffold`](scaffold.md) do not report it.
- `version` takes `bin` and the `enabled` of the plugins from the file as far as tfui can read them, and does not report
  the file's other errors. It stops when it cannot read them, as in a file that does not parse.

For every other command:

- **The root file** is always checked, the options of disabled plugins included. Every member or workspace switch in
  the TUI checks it again.
- **A member's file** is checked by every command that runs terraform in that member's directory: the `-chdir` one,
  else the `-config basedir=<dir>` one, else the project root. Plain `tfui` also checks the only member,
  which it opens without asking unless you pass `-plan` or `-state`. The TUI checks any member you
  [switch to](../plugins/context.md#when-a-members-tfuihcl-does-not-load).
- **An empty or malformed `workspace` label**, such as `workspace "dev-["`, is an error. A label that fits no workspace
  has no effect.
- **An empty or `null` value** is an error for `bin`, `lock`, `lock_timeout`, `parallelism` and `enabled`: remove the
  argument to get its default.
- **Repeated blocks** are errors: two `plugin` blocks with one ID, two `workspace` blocks with one name, or two `var`
  blocks with one name at the same level. A `var` at the top level and in a `workspace` block is fine.

A member's file is read only in a project with a root `tfui.hcl`. Without one, a `-chdir` or `-config basedir`
directory that has a `tfui.hcl` stops tfui too: create the root file, for which an empty one is enough.

An invalid `risk_policy` value does not stop tfui: it makes only
[risk unavailable](../reference/risk-policy-contract.md#source-selection).

A member or workspace switch reads the files again and applies their `var_file`, `var`, `parallelism`, `lock`,
`lock_timeout`, `risk_policy` and `workspace` settings, while a change to a `terraform`, `member` or `plugin` block
needs a restart.

## How the levels combine

```
root defaults → member top level → matching workspace block → CLI flags
```

- **Var-files** stack in that order, all of them passed to terraform. Those of the `-var-file` flag come last.
- **Variables** merge by name; a later level wins, the `-var` flag over all. Terraform gets them after the var-files, so
  a `var` setting also overrides `-var-file`, about which
  [`tfui plan` and `tfui apply` warn](../reference/cli-reference.md#tfui-plan).
- **`parallelism`** comes from the root `defaults`; the `-parallelism` flag overrides it.
- **`lock`** comes from the root `defaults`, and `lock_timeout` from the matching workspace block or else the root
  `defaults`. The `-lock` and `-lock-timeout` flags override them:
  - those of [`tfui plan`](../reference/cli-reference.md#tfui-plan) and
    [`tfui apply`](../reference/cli-reference.md#tfui-apply) for every command of that session that has a lock flag, a taint
    included;
  - those of [`tfui workspace new` and `delete`](../reference/cli-reference.md#tfui-workspace) for that command. Without
    a flag, these two use the settings of the selected workspace, not of the one they create or delete.

`-var`, `-var-file` and `-parallelism` belong to `tfui plan` and `tfui apply`. Like the lock flags of those two, they end
at a member or workspace switch.

### Which commands get each setting

A setting reaches every terraform command in its row, whether you start it from the TUI or as a `tfui` command:

| Setting | Terraform commands |
|---|---|
| `var_file`, `var` | `plan`, `apply`, `import`, `console` |
| `parallelism` | `plan`, `apply` |
| `lock`, `lock_timeout` | `plan`, `apply`, `import`, `init`, `taint`, `untaint`, `state rm`, `state mv`, `workspace new`, `workspace delete` |

`plan` stands for every plan tfui runs, such as the one [Risk](../plugins/risk.md) asks for. The other commands get none
of these settings. tfui passes `var` and `var_file` to the commands that have these flags in terraform, and OpenTofu
gets the same flags. With OpenTofu, `init` and the other commands that evaluate a `backend` block or a module `source`
do not get `var` or `var_file` from `tfui.hcl`, so a variable used there has to come from `TF_VAR_<name>` in the
environment or from a tfvars file that OpenTofu loads by itself, such as `terraform.tfvars`.

Applying a reviewed plan gets no `var` or `var_file` on terraform before 1.10 and OpenTofu before 1.11, which refuse
them there. The plan already holds the values.

## Binary resolution

The first row that applies decides:

| Configured | Binary tfui runs |
|---|---|
| `-config terraform.bin=<path>` | That binary, whatever else is set |
| `-terraform-bin <path>` | That binary, whatever `tfui.hcl` says |
| `terraform { bin = "<path>" }` in `tfui.hcl` | That binary |
| None of these | `terraform` from your `PATH` |

tfui never looks for `tofu` on its own. `tfui scaffold` writes the first of `terraform`, `tofu` and `terragrunt` it
finds on your `PATH` into `bin`.

## Run tfui on the project

```bash
cd my-project
tfui                       # opens the member picker; pick one with Enter
tfui -chdir modules/vpc    # starts in modules/vpc, without the picker
```

### Name the directory

`-chdir <dir>` names the directory terraform runs in, and so does `-config basedir=<dir>`; `-chdir` wins when both are
given. An absolute path goes to terraform as given; a relative one is joined to the project directory. tfui starts in a
directory you name even when the project has one member or several, and opens no picker. Without one, a command runs in
the project directory, and plain `tfui` opens the only member or the member picker.

Press `C` in tfui to switch member or workspace. Every command and flag is in the
[CLI reference](../reference/cli-reference.md).
