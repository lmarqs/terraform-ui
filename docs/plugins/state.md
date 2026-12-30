---
layout: default
title: Terraform State Browser — Interactive Explorer
key: s
seo:
  description: Browse, search, and inspect terraform state resources interactively. Taint, untaint, move, and delete with safety prompts instead of raw CLI.
description: "Describes how State browses state and taints, untaints, moves and removes resources."
audience: "Users inspecting state, or about to remove, move or taint a resource in it"
category: navigation
default_enabled: true
---

# State Browser

Browse the state as a filterable tree, read any resource's attributes, and remove, move, taint or untaint resources. The view asks before each change; [the commands do not](#state-mutations).

![State browser]({{ site.baseurl }}/assets/demo/state-browse.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| List resources | Press `s` | `tfui state list` |
| Inspect resource | `s` → navigate → `Enter` | `tfui state show ADDR` |
| Remove from state | `s` → navigate → `d` → `y` | `tfui state rm ADDR` |
| Remove several at once | `s` → pin them with `Space` → `!` → `d` → `y` | `tfui state rm ADDR1 ADDR2 ADDR3` |
| Rename in state | `s` → navigate → `m` → type the new address → `Enter` → `y` | `tfui state mv ADDR NEW_ADDR` |
| Taint resource | `s` → navigate → `t` → `y` | `tfui state taint ADDR` |
| Untaint resource | `s` → navigate → `T` → `y` | `tfui state untaint ADDR` |
| Import resource | `s` → navigate → `n` → `Enter` → type ID → `Enter` → `y` | `tfui import ADDR ID` |

## In tfui

Press `s` on Home. tfui loads the current state.

### Keys

State has the [keys that several views share](../reference/keys.md#keys-several-views-share), such as `Space` to pin and `/` to filter. These are its own:

| Key | Action | When |
|-----|--------|------|
| `d` | Delete from state | List & detail |
| `m` | Move (rename address) | List & detail |
| `t` / `T` | Open [Taint or Untaint](taint.md) | List & detail |
| `n` | Open [Import](import.md) | List & detail |
| `e` | Edit in [your editor](../reference/cli-reference.md#environment-variables) | List & detail |
| `!` | [Batch actions](#batch-actions) | List (when pins > 0) |
| `u` | [Force-unlock](forceunlock.md) | Locked error |

A removal or move goes on when you [leave the view](../reference/keys.md#leave-a-view-while-it-works). When it succeeds, Plan plans again the next time you open it.

### Find a resource by value

Press `/` and type or paste part of a value, such as an ID, an ARN or a tag. From 3 characters on, the filter also searches the text values in each resource's attributes, nested ones included. The characters have to appear next to each other, and upper and lower case are the same. Numbers and booleans are not searched, and neither is a value that terraform marks sensitive.

The filter takes only [some characters](../reference/keys.md#filter-a-list), so no spaces, `=`, `,` or non-ASCII letters.

Such a row names the first attribute that matches:

```text
[ ] aws_instance.web[0]  aws_instance (matches tags.env)
```

### Deposed objects

When terraform replaces a resource with `create_before_destroy` and cannot destroy the old object, both stay in the state at one address. The row of the old one shows its key, such as `aws_db_instance.main (deposed 0000000a)`.

Actions work on the address: `d` and `m` take both objects, `t` and `T` only the current one, and a pin marks both rows.

### Sensitive values

In the details, an attribute that terraform marks sensitive, whole or in part, shows as `(sensitive)`. `x` reveals the first one, whole. Each further press hides that one and reveals the next; after the last, `x` hides it. Closing the details hides it too, and so does the start of a removal or move.

A value that terraform does not mark still shows, such as the `output` of a `terraform_data` whose `input` is sensitive.

`-state` also opens a raw state file, the output of `terraform state pull`. Such a file can lack the marks of attributes that the provider makes sensitive. tfui then shows them, and the filter searches them. Prefer the output of `terraform show -json`.

### Delete a resource with its instances

`d` on `aws_instance.web` also removes every instance of it, such as `aws_instance.web[0]`, as `terraform state rm` does. The question lists them all. `d` on a row with a key removes only that instance.

### Batch actions

Pin resources with `Space`, then press `!` to act on all of them: delete, taint, untaint or edit. Move and import work on one resource, so they are off when the pins select several. The pins go when the action succeeds; edit keeps them.

## On the command line

Type `tfui state` where you would type `terraform state`: the verb, its arguments and flags, the output and the exit code
are terraform's, and no screen opens. **`show` and `pull` print sensitive values**, which the view hides.

`tfui state` without a verb opens the view, or with `-ci` prints the addresses. The
[CLI reference](../reference/cli-reference.md#tfui-state) has the flags, and
[how to browse a state file](../reference/cli-reference.md#pre-seeded-data--plan--state). **Changes you make there still go
to the live state.**

### State Mutations

**These commands run at once, without asking.** For a question first, use the view, or [`tfui taint` and `tfui untaint`](taint.md#on-the-command-line).

```bash
tfui state rm aws_instance.old aws_instance.older    # does NOT destroy infrastructure
tfui state mv aws_instance.web aws_instance.main
tfui state taint aws_instance.web                    # the next apply replaces it
tfui state untaint aws_instance.web
tfui state push -force backup.tfstate                # overwrites the state
```

`tfui state replace-provider` is the exception: terraform asks first.

## Related

- [Configuration](../guides/configuration.md#which-commands-get-each-setting) — the lock settings that removals, moves and taints use
- [Context](context.md) — switch directory or workspace before browsing state
