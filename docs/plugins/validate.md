---
layout: default
title: "Terraform Validate with Grouped Diagnostics"
key: v
category: operations
default_enabled: true
seo:
  description: "Run terraform validate and browse its errors and warnings, errors first, each with its file and line and terraform's detail."
description: "Describes how Validate runs terraform validate and shows its errors and warnings."
audience: "Users checking their configuration before a plan"
---

# Validate

Press `v` on Home to run `terraform validate`. tfui lists the errors first, then the warnings, each with its file and
line.

![Validate]({{ site.baseurl }}/assets/demo/validate.gif)

## In tfui

| Key | What it does |
|-----|--------------|
| `Enter` | Shows or hides terraform's explanation of the selected error or warning |
| `Ctrl+r` | Validates again, for example after you corrected a file |

The [keys that work in every view](../reference/keys.md) work here too.

Terraform needs the directory's providers and modules for this. When they are missing, run [Init](init.md) first.

## On the command line

```console
$ tfui validate -ci
✗ Reference to undeclared local value (main.tf:15)
  A local value with the name "nonexistent" has not been declared.
```

`tfui validate -ci -json` prints what `terraform validate -json` prints, also when the configuration has an error.

Both commands exit 1 when the configuration has an error, and 0 when it has only warnings or nothing to report.
