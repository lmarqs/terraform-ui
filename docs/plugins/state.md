---
layout: default
parent: Features
title: Terraform State Browser — Interactive Explorer
id: state
key: s
seo:
  description: Browse, search, and inspect terraform state resources interactively. Taint, untaint, move, and delete with safety prompts instead of raw CLI.
description: "Describes how State browses state and taints, untaints, moves and removes resources."
audience: "Users inspecting state, or about to remove, move or taint a resource in it"
category: navigation
default_enabled: true
---

# State Browser

Browse the state as a filterable tree, read any resource's attributes, and remove, move, taint or untaint resources after a confirmation.

![State browser]({{ site.baseurl }}/assets/demo/state-browse.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| List resources | Press `s` | `tfui state -ci` |
| Inspect resource | `s` → navigate → `Enter` | `terraform state show ADDR` |
| Remove from state | `s` → navigate → `d` → `y` | `tfui state rm ADDR` |
| Rename in state | `s` → navigate → `m` → type B → `Enter` → `y` | `tfui state mv A B` |
| Taint resource | `s` → navigate → `t` → `y` | `tfui state taint ADDR` |
| Untaint resource | `s` → navigate → `T` → `y` | `tfui state untaint ADDR` |
| Import resource | `s` → navigate → `n` → `Enter` → type ID → `Enter` → `y` | `tfui import ADDR ID` |
| Batch delete | `s` → pin multiple → `!` → `d` → `y` | `tfui state rm X Y` |

## In tfui

Press `s` on Home. tfui loads the current state.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List & detail |
| `PgUp` / `PgDn` | Move by a page | List & detail |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List & detail |
| `Enter` / `i` | Inspect resource detail | List |
| `/` | Enter filter mode | List |
| `Space` | Pin/unpin resource | List & detail |
| `Ctrl+t` | Toggle tree/flat mode | List |
| `Ctrl+p` | Toggle pinned-only view, which ends with the last pin | List (when pins > 0) |
| `Ctrl+u` | Clear all pins | List |
| `[` / `]` | Collapse/expand all (tree) | Tree mode |
| `←` / `→` | Horizontal pan | List & detail |
| `Ctrl+w` | Toggle line wrap | List & detail |
| `d` | Delete from state | List (cursor item) & detail |
| `m` | Move (rename address) | List (cursor item) & detail |
| `t` | Taint → opens Taint | List (cursor item) & detail |
| `T` | Untaint → opens Untaint | List (cursor item) & detail |
| `n` | Import → opens Import | List (cursor item) & detail |
| `e` | Edit in $EDITOR | List (cursor item) & detail |
| `!` | Batch action palette | List (when pins > 0) |
| `ctrl+r` | Reload state | List, except while loading |
| `u` | Force-unlock | Error (locked) |
| `Esc` / `q` | Back / exit detail | Any |

When terraform cannot show a resource, the list stays, and one line in it gives the first line of the error until the next key in the list. A terminal too short for both shows the resources without that line.

While a removal or move runs, the keys that start another terraform command do nothing: `Enter` on a resource, `ctrl+r`,
`d`, `m`, `t`, `T`, `n` and `!`. Pins cannot change either: the app refuses `Space` and `Ctrl+u`. `Esc` still closes a filter or details but does not leave the list. The first line says
what is running and for how long.

### Delete a resource with its instances

`terraform state rm aws_instance.web` also removes every instance of that resource, such as `aws_instance.web[0]`. When the list holds both, `d` on the row without a key asks about all of them:

```
  aws_instance.web
  aws_instance.web[0]
  aws_instance.web[1]

Remove 3 resources from state? (y/n)
```

The addresses take the place of the list or the detail view, whole, and the movement keys scroll them. `d` on a row with a key removes only that instance.

### A terminal too small for the question

A delete, move, taint, untaint or import question that [does not fit the terminal](../reference/tui-ux.md#rules), such as one about an address too long for it, closes and changes nothing. Make the terminal larger and press the key again.

### Batch actions

The `!` palette acts on the listed resources the pins select. A pin without its instance key (`aws_instance.web`), as `tfui -target` can set, selects every listed instance; those rows show as pinned, and `Space` on any of them drops that pin. The palette closes when the pins change, as when a finished plan prunes one, so it never acts on an address that is no longer pinned. A delete, taint or untaint question about several resources counts them and lists each address whole in place of the view: first the listed ones, in the order of the pins that select them, then the pins that match no listed resource, which terraform answers for. They are the affected addresses, in the order the action goes through them; a delete makes no call of its own for an instance that an earlier address covers, as described below. The movement keys scroll them. A filter or a collapsed module hides none of them. A question about the pins (a delete, taint or untaint from the `!` palette, or the confirmation of a move or an import from it) also closes, changes nothing and says so when the pins change, as when a finished plan prunes one. The destination prompt of a palette move and the address and ID prompts of a palette import stay open; if the resource is no longer pinned when you submit the last one, the confirmation does not open. A question about the row under the cursor stays open.

In the palette, `m` needs a pin that selects one listed resource. When the pin matches none, it moves nothing and says so, because `state mv` moves every instance of an address without its instance key.

Delete passes no instance to terraform after the address of its resource without a key, because that call already removes every instance and terraform would fail to find one again. The confirmation and the result count it when it is listed. A pin on an unlisted instance of that resource is left out of both.

Delete stops at the first error; if it had already removed some, the result says how many above the error, as in "1 of 2 removed".

Whenever a delete, from the palette or with `d`, removes something, or a move succeeds, the plan is marked stale: Plan re-plans the next time you open it.

Delete first leaves out the unlisted pins that do not name a single instance (`aws_instance.web[0]`), because `state rm` removes every instance of an address without its instance key. Delete still asks about the other resources, and the question starts with the pins it does not remove, naming two and counting the rest.

## Moving between screens

```
Home ──s──→ State (list)
               │
               ├── Enter → Detail (inspect) ──Esc──→ back to list
               ├── / → Filter (type to search) ──Esc──→ back to list
               ├── d → Confirm delete ──y──→ deleted, refresh
               ├── m → Enter new address ──Enter──→ Confirm move ──y──→ moved, refresh
               ├── t → Confirm taint ──y──→ tainted, refresh
               ├── Space → toggle pin
               ├── ! → Batch palette (d/m/t/T/n/e) → act on all pinned
               └── q → Home
```

## On the command line

### State Mutations

```bash
# Remove resource from state (does NOT destroy infrastructure)
tfui state rm aws_instance.old -project ./infra

# Move/rename resource address in state
tfui state mv aws_instance.web aws_instance.main -project ./infra

# Mark resource for recreation on next apply
tfui state taint aws_instance.web -project ./infra

# Remove taint mark
tfui state untaint aws_instance.web -project ./infra
```

To import a resource, use [`tfui import`](import.md). To browse a state file instead of the live state, pass
`-state`; the [CLI reference](../reference/cli-reference.md) describes it.

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [Configuration](../guides/configuration.md#which-commands-get-each-setting) — the lock settings that removals, moves and taints use
- [Workspaces](workspace.md) — switch workspace before browsing state
- [Context](context.md) — switch project chdir
- [Plan](plan.md) — see what would change after state mutations
