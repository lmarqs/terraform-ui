---
layout: default
parent: Features
title: "Terraform Init with a Form for Its Options"
id: init
key: i
seo:
  description: "Run terraform init from a terminal UI form with options such as upgrade, reconfigure and backend-config, and watch its progress in real time."
description: "Describes how Init runs terraform init with its options in a form."
audience: "Users initializing a project, or upgrading or reconfiguring one after a change"
category: operations
default_enabled: true
---

# Init

Run `terraform init` from a form of its options and follow terraform's output as it works.

![Init]({{ site.baseurl }}/assets/demo/init.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Initialize terraform | Press `i` → `Enter` | `tfui init` |
| Init with upgrade | `i` → `Space` on upgrade → `Enter` | `tfui init -upgrade` |
| Reconfigure backend | `i` → `Space` on reconfigure → `Enter` | `tfui init -reconfigure` |

## In tfui

Press `i` on Home.

The form starts from its defaults each time you open it.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move between fields | Form |
| `Space` | Toggle the focused checkbox, or edit the focused text field | Form |
| `Enter` | Run init, or return to its log while it runs | Form |
| `j` / `k` / `↑` / `↓` | Move by one | Log |
| `PgUp` / `PgDn` | Move by a page | Log |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | Log |
| `Ctrl+C` | Cancel terraform; press it again to be asked whether to quit | Running log |
| `Esc` | Return home | Form, while no init runs |
| `Esc` | Return to the form | Error |
| `Esc` | Return home | Success |

In a short terminal, the form scrolls to keep the focused field on screen.

While init runs, `Esc` [does nothing](../reference/keys.md#leave-a-view-while-it-works), over the log and on the form. `q` closes the log, and again goes Home; the init goes on. A standalone `tfui init` [refuses to quit](../reference/keys.md#a-view-started-as-a-command) with that second `q`.

While a log follows new lines, any upward movement stops it, and `G` or `End` resumes it.

### Form Options

| Field | Flag | Default |
|-------|------|---------|
| upgrade | `-upgrade` | off |
| reconfigure | `-reconfigure` | off |
| backend | `-backend` | on |
| get | `-get` | on |
| force-copy | `-force-copy` | off |
| from-module | `-from-module=...` | (empty) |
| plugin-dir | `-plugin-dir=...` | (empty) |
| backend-config | `-backend-config=...` | (empty) |

Init also locks the state as [`tfui.hcl` says](../guides/configuration.md#which-commands-get-each-setting); the form has no field for it.

## On the command line

```bash
tfui init -project ./infra
tfui init -project ./infra -upgrade
```

`tfui init` with no init flag opens the form. Any of `-upgrade`, `-reconfigure`, `-backend` or `-backend-config`, or a [headless run](../reference/cli-io-contract.md#mode-resolution) without `-macro`, starts init at once.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Configuration](../guides/configuration.md#generate-the-file-with-scaffold) — generate a `tfui.hcl` with `tfui scaffold`
- [Validate](validate.md) — validate configuration after init
