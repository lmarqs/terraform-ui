---
layout: default
title: "Terraform Init with a Form for Its Options"
key: i
seo:
  description: "Run terraform init from a terminal UI form with options such as upgrade, reconfigure and backend-config, and follow its output."
description: "Describes how Init runs terraform init with its options in a form."
audience: "Users who initialize a directory, or later upgrade its providers or change its backend"
category: operations
default_enabled: true
---

# Init

Press `i` on Home, choose the options and press `Enter`. tfui runs `terraform init` and shows its output.

![Init]({{ site.baseurl }}/assets/demo/init.gif)

## In tfui

`Space` changes the selected option. The form starts from these values:

| Option | Default | Flag of `tfui init` |
|-------|---------|------|
| upgrade | off | `-upgrade` |
| reconfigure | off | `-reconfigure` |
| backend | on | `-backend` |
| get | on | `-get` |
| force-copy | off | `-force-copy` |
| from-module | empty | `-from-module` |
| plugin-dir | empty | `-plugin-dir` |
| backend-config | empty | `-backend-config` |

Put a space between several values of plugin-dir or backend-config.

While terraform runs, [`Ctrl+C` stops it](../reference/keys.md#stop-terraform-with-ctrlc). After an error, `Esc` returns
to the form, which still has your options.

## On the command line

```bash
tfui init                                      # opens the form
tfui init -upgrade                             # starts at once
tfui init -backend-config=prod.tfbackend -ci   # starts at once, without the TUI
```

In a terminal, `tfui init` opens the form unless you give a flag of `terraform init`. A
[headless run](../reference/cli-io-contract.md#mode-resolution) always starts at once.
