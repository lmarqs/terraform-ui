---
layout: default
parent: Features
title: "Terraform Validate with Grouped Diagnostics"
id: validate
key: v
category: operations
default_enabled: true
seo:
  description: "Run terraform validate and browse its errors and warnings, errors first, each with its file and line and terraform's detail."
description: "Describes how Validate runs terraform validate and shows its diagnostics."
audience: "Users checking configuration before a plan"
---

# Validate

Run `terraform validate` and get errors first, then warnings, each with its file and line. Expand one to read terraform's detail.

![Validate]({{ site.baseurl }}/assets/demo/validate.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Validate configuration | Press `v` | `tfui validate -ci` |
| Get diagnostics as JSON | — | `tfui validate -json` |
| Re-validate after fix | `v` → `Ctrl+r` | `tfui validate -ci` |

## In tfui

Press `v` on Home. Validation starts at once.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List |
| `PgUp` / `PgDn` | Move by a page | List |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List |
| `Enter` / `i` | Expand diagnostic detail | List |
| `←` / `→` | Scroll the list horizontally when wrapping is off | List |
| `Ctrl+w` | Toggle wrapping | List |
| `Ctrl+r` | Re-run validation | Validation finished or failed |
| `q` | Back to Home; quits a standalone `tfui validate` | Always |

Inside a selected diagnostic taller than the view, moving by one or by a page scrolls the diagnostic first.

## On the command line

```bash
tfui validate -project ./infra
tfui validate -project ./infra -ci
tfui validate -project ./infra -json
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Init](init.md) — run `terraform init` before validating
- [Plan](plan.md) — plan runs implicit validation
