---
layout: default
title: "Configure tfui with tfui.hcl"
seo:
  description: "Configure tfui for a Terraform project with an optional tfui.hcl: root modules, var-files, variables, locks, workspaces and the features you turn off."
description: "Guides a user through writing tfui.hcl for a project and its members, and lists every setting no plugin owns."
audience: "Users who know Terraform and want tfui to manage several root modules, workspaces or var-files"
---

# Configuration

tfui needs no configuration: it runs terraform in the current directory, with terraform's own defaults. Add a `tfui.hcl`
to list several root modules, to give terraform var-files, variables and lock settings, or to turn features off. The file
goes in the project root: the current directory, or the one you name with `-project`.

## Generate the file with scaffold

```bash
cd my-project
tfui scaffold
```

`tfui scaffold` lets you choose the terraform binary and the directories to include, shows you the file, and writes it
after `y`. It looks for `.tf` files in the project root and in `modules/*`, `envs/*`, `infra/*` and
`services/*/terraform`; add other directories by hand. Its flags are in the
[CLI reference](../reference/cli-reference.md#tfui-scaffold).

Then run `tfui` in the same directory and pick a member.

## The root file

```hcl
# tfui.hcl (project root)

terraform {
  bin = "tofu"
}

member "modules/vpc" {}
member "envs/prod" {}

defaults {
  parallelism  = 10
  lock_timeout = "30s"

  var_file "common.tfvars" {}
}
```

Every block is optional. Without `member` blocks, the project root is the only member.

| Setting | What it does |
|---|---|
| `terraform { bin }` | The [binary](#the-terraform-binary) tfui runs |
| `member "<dir>" {}` | A directory terraform can run in, relative to the project root |
| `parallelism`, `lock`, `lock_timeout` in `defaults` | Passed to terraform as the flag of that name |
| `var_file "<path>" {}` in `defaults` | Passed to terraform as `-var-file` |
| `plugin "<id>" { … }` in `defaults` | [Turns a feature off](#turn-a-feature-off), or sets its options |
| `risk_policy` in `defaults` | Selects the [risk policy](../reference/risk-policy-contract.md#source-selection) |

Terraform looks for a relative `var_file` in the directory it runs in, not in the project root.

## Turn a feature off

Every feature is on by default. `enabled = false` in the root file removes a feature's view, its key and its command:

```hcl
defaults {
  plugin "phantom" { enabled = false }
  plugin "untaint" { enabled = false }
}
```

The IDs are `apply`, `blastradius`, `chdir` (the list of members), `console`, `context`, `forceunlock`, `import`,
`init`, `output`, `phantom`, `plan`, `risk`, `state`, `taint`, `untaint`, `validate`, `version` and `workspace`. Only
`risk` has [an option of its own](../plugins/risk.md#configuration).

## A member's tfui.hcl

A `tfui.hcl` in a member's directory adds settings for that member:

```hcl
# envs/prod/tfui.hcl

var_file "base.tfvars" {}
var "region" { value = "us-east-1" }

workspace "production" {
  lock_timeout = "60s"
  var_file "prod.tfvars" {}
}

workspace "dev-*" {
  var_file "dev.tfvars" {}
}
```

| Setting | Where | What it does |
|---|---|---|
| `var_file "<path>" {}` | Top level, `workspace` | Passed to terraform as `-var-file` |
| `var "<name>" { value = "…" }` | Top level, `workspace` | Passed to terraform as `-var`; quote a number that starts with 0 |
| `lock_timeout` | `workspace` | Passed to terraform as `-lock-timeout` |
| `risk_policy` | Top level, `workspace` | Selects the [risk policy](../reference/risk-policy-contract.md#source-selection) |

A project with one root module can have these settings in its root file, if that file has no `terraform`, `member` or
`defaults` block.

### Workspace matching

tfui uses the `workspace` block that matches the workspace terraform has selected. An exact name wins over a pattern such
as `dev-*`, and the first matching pattern wins over later ones.

Select the workspace in tfui or with `terraform workspace select`, not with
[`TF_WORKSPACE`](../reference/cli-reference.md#environment-variables).

## How the levels combine

```
root defaults → member top level → matching workspace block → command-line flags
```

- **Var-files** all go to terraform, in this order.
- **Every other setting** takes the value of the last level that sets it. Variables merge by name.
- A `var` setting wins over every var-file, those of the `-var-file` flag included.

### Which commands get each setting

| Setting | Terraform commands |
|---|---|
| `var_file`, `var` | `plan`, `apply`, `import`, `console` |
| `parallelism` | `plan`, `apply` |
| `lock`, `lock_timeout` | `plan`, `apply`, `import`, `init`, `taint`, `untaint`, `state rm`, `state mv`, `state push`, `state replace-provider`, `workspace new`, `workspace delete` |

## The terraform binary

tfui runs the first of these that is set, and `terraform` from your `PATH` otherwise:

1. `-config terraform.bin=<path>`
2. `-terraform-bin <path>`
3. `terraform { bin = "<path>" }` in `tfui.hcl`

## Name the directory

`-chdir` names the directory terraform runs in, relative to the project root:

```bash
tfui                         # pick a member from a list
tfui -chdir envs/prod        # start in envs/prod
tfui plan -chdir envs/prod   # plan envs/prod
```

Without `-chdir`, a command such as `tfui plan` runs in the project root. In tfui, press `C` to
[switch to another member or workspace](../plugins/context.md).

## What stops tfui

A setting in `tfui.hcl` that tfui cannot use stops it before it runs terraform. The message names the file and the line:

```
Error: /work/infra/tfui.hcl:5: plugin "risk" has no option "threshhold"

hint: see https://lmarqs.github.io/terraform-ui/guides/configuration.html
```

These stop tfui:

- a setting, block or feature that does not exist, or that belongs somewhere else
- a setting or block given twice where only one can count
- a setting without a value, or with one of the wrong kind, such as text for `parallelism`

Terraform judges the other values, such as a `lock_timeout` that is no duration. An error in `risk_policy` stops only the
[risk levels](../reference/risk-policy-contract.md#error-codes). `tfui version` stops only when the error can concern the
binary.

When you switch to a member whose file has an error, tfui shows the error and stays where it was. Correct the file and
switch again.
