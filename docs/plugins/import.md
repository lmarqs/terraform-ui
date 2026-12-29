---
layout: default
title: "Terraform Import from a Terminal UI"
key: "—"
category: action
default_enabled: true
seo:
  description: "Import existing infrastructure into Terraform state from tfui, starting from the state browser or from the command line."
description: "Describes how to import existing infrastructure into the state."
audience: "Users who want terraform to manage a resource that was created outside it"
---

# Import

Bring a resource that already exists into the state, as with `terraform import`. Write its `resource` block first:
terraform needs one for the address.

![Import]({{ site.baseurl }}/assets/demo/import.gif)

## In tfui

1. In State, move to any resource and press `n`. tfui asks for an address and fills in the one of that resource.
2. Change it to the address of your `resource` block and press `Enter`.
3. Type the ID of the existing resource, such as `i-0123456789abcdef0`, and press `Enter`.
4. Press `y` to import.

Then `p` opens Plan, which plans again and shows how the resource differs from your configuration. `Esc` goes back to
State. After an error, `Ctrl+r` tries again.

## On the command line

```bash
tfui import aws_instance.web i-0123456789abcdef0
```

Use this for the first resource of an empty state, where State has no row to start from. In a terminal, the command asks
first. A [headless run](../reference/cli-io-contract.md#mode-resolution), such as one with `-ci`, does not.
