---
layout: default
title: "Terraform Taint and Untaint: Force or Cancel Recreation"
id: taint
key: "—"
category: action
default_enabled: true
seo:
  description: "Mark Terraform resources so that the next apply replaces them, or take the mark off again, one at a time or several at once."
description: "Describes how to taint resources so that the next apply replaces them, and how to untaint them."
audience: "Users who want the next apply to replace a resource, or who tainted one and changed their mind"
---

# Taint and untaint

Taint a resource to have the next apply replace it, as with `terraform taint`. Untaint it to take the mark off again.
Both change only the state.

![Taint]({{ site.baseurl }}/assets/demo/taint.gif)

## In tfui

Start from State or Plan:

| Key | What it does |
|-----|--------------|
| `t` | Taints the selected resource |
| `T` | Untaints the selected resource |
| `!`, then `t` or `T` | Taints or untaints every [pinned](../reference/keys.md#pins) resource |

tfui asks first. After `y`, it runs terraform for one resource after the other and stops at the first error. `Ctrl+r`
then continues with the resource that failed.

When it is done, `p` opens Plan, which plans again and shows what the next apply does. `Esc` goes back to where you
started. State marks a tainted resource with `[tainted]`.

## On the command line

```bash
tfui taint aws_instance.web
tfui taint 'aws_instance.web[0]' aws_instance.db
tfui untaint aws_instance.web
```

In a terminal, these commands ask first. A [headless run](../reference/cli-io-contract.md#mode-resolution), such as one
with `-ci`, does not.
