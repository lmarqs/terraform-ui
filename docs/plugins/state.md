---
layout: default
parent: Plugin Catalog — All Terraform UI Features
title: Terraform State Browser — Interactive Explorer
id: state
key: s
seo:
  description: Browse, search, and inspect terraform state resources interactively. Taint, untaint, move, and delete with safety prompts instead of raw CLI.
description: "Describes how the State plugin browses state and taints, untaints, moves and removes resources."
audience: "Users inspecting state, or about to remove, move or taint a resource in it"
category: navigation
default_enabled: true
---

# State Browser

## Overview

The State Browser lists every resource in the current state as a filterable tree, shows any resource's attributes, and removes, moves, taints or untaints resources after a confirmation, one at a time or in a batch.

Terraform's state commands are one-at-a-time, confirmationless, and require exact address typing:

```bash
terraform state list                     # flat list, no hierarchy
terraform state show aws_instance.web    # one resource at a time
terraform state rm aws_instance.web      # no confirmation! irreversible!
```

Exploring state requires chaining `state list | grep | state show` repeatedly. Mutating state is dangerous with zero safety rails — one typo in `state rm` and the resource is gone. The State Browser adds:

- **Browse without committing** — see all resources, inspect any, without running N commands
- **Filter/search** — fzf fuzzy matching on resource addresses
- **Tree mode** — module hierarchy view (terraform has no grouped view)
- **Safe mutations** — confirmation before rm/mv (terraform provides none!)
- **Batch operations** — pin multiple, then act on all at once

## Screenshot

![State Browser]({{ site.baseurl }}/assets/demo/state-browse.gif)

## Interactive (TUI)

Press `s` from the home menu. The plugin loads the current terraform state.

### Keybindings

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List & detail |
| `PgUp` / `PgDn` | Move by a page | List & detail |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List & detail |
| `Enter` / `i` | Inspect resource detail | List |
| `/` | Enter filter mode | List |
| `Space` | Pin/unpin resource | List |
| `Ctrl+t` | Toggle tree/flat mode | List |
| `Ctrl+p` | Toggle pinned-only view, which ends with the last pin | List (when pins > 0) |
| `Ctrl+u` | Clear all pins | List |
| `[` / `]` | Collapse/expand all (tree) | Tree mode |
| `←` / `→` | Horizontal pan | List & detail |
| `Ctrl+w` | Toggle line wrap | Detail |
| `d` | Delete from state | List (cursor item) |
| `m` | Move (rename address) | List (cursor item) |
| `t` | Taint → navigates to taint plugin | List (cursor item) |
| `T` | Untaint → navigates to untaint plugin | List (cursor item) |
| `n` | Import → navigates to import plugin | List (cursor item) |
| `e` | Edit in $EDITOR | List (cursor item) |
| `!` | Batch action palette | List (when pins > 0) |
| `ctrl+r` | Reload state | List, except while loading |
| `u` | Force-unlock | Error (locked) |
| `Esc` / `q` | Back / exit detail | Any |

While a removal or move runs, the keys that start another terraform command do nothing: `Enter` on a resource, `ctrl+r`,
`d`, `m`, `t`, `T`, `n` and `!`. Pins cannot change either: the app refuses `Space` and `Ctrl+u`. `Esc` still closes a filter or details but does not leave the list. The first line says
what is running and for how long.

### Flow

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

### Delete a resource with its instances

`terraform state rm aws_instance.web` also removes every instance of that resource, such as `aws_instance.web[0]`. When the list holds both, `d` on the row without a key asks about all of them:

```
Remove 3 resources from state?
  aws_instance.web
  aws_instance.web[0]
  aws_instance.web[1] (y/n)
```

In the list, when they do not all fit, the question names the row and as many instances as fit, and counts the others, as in "and 12 more, instances of the same resource". If you resize the terminal, the question adapts, or closes and changes nothing. In a terminal too small for the question, or under 9 rows when it has to count some, `d` removes nothing and says so. The detail view covers the list, so there `d` asks only when every name fits, and otherwise removes nothing and says to delete from the list. `d` on a row with a key removes only that instance.

### Batch actions

The `!` palette acts on the listed resources the pins select. A pin without its instance key (`aws_instance.web`), as `tfui -target` can set, selects every listed instance; those rows show as pinned, and `Space` on any of them drops that pin. The palette closes when the pins change, as when a finished plan prunes one, so it never acts on an address that is no longer pinned. The delete confirmation counts every listed resource it removes and every unlisted pin it passes to terraform, and names them all when the whole question fits the terminal. A larger batch names as many as fit, pins that match no listed resource first, and counts the rest, as in "and 12 more, marked as pinned in the list"; scroll the list to see those. A single address too long for the question is cut in the middle. In a terminal too small for the question, `d`, `t` and `T` change nothing and say so. A question that counts or cuts an address also needs a terminal of at least 9 rows, which shows the list; in a shorter one they change nothing and say so. If you resize the terminal while the question is open, the question adapts; when it no longer fits, or a filter hides a resource it cannot name, it closes and changes nothing. A question about the pins (a delete, taint or untaint from the `!` palette, or the confirmation of a move from it) also closes, changes nothing and says so when the pins change, as when a finished plan prunes one. The palette move's destination prompt stays open; if the resource is no longer pinned when you submit it, the confirmation does not open. A question about the row under the cursor stays open.

When the confirmation cannot name every resource and a filter or a collapsed module hides one, the first `d`, `t` or `T` drops the filter, expands the tree and asks nothing. Open the palette again and repeat the key to get the confirmation.

Delete passes no instance to terraform after the address of its resource without a key, because that call already removes every instance and terraform would fail to find one again. The confirmation and the result count it when it is listed. A pin on an unlisted instance of that resource is left out of both.

Delete stops at the first error; if it had already removed some, the result says how many above the error, as in "1 of 2 removed".

Whenever a delete, from the palette or with `d`, removes something, or a move succeeds, the plan is marked stale: Plan re-plans the next time you open it.

The confirmation names every pin it passes on that matches no listed resource, and terraform reports the ones it receives and does not know. When those pins do not all fit in the confirmation in full, `d`, `t` and `T` change nothing and say so, with the first names; in a terminal under 9 rows they say only that it is too small.

Delete first leaves out the unlisted pins that do not name a single instance (`aws_instance.web[0]`), because `state rm` removes every instance of an address without its instance key. Delete still asks about the other resources, and the confirmation starts with the pins it does not remove, naming two and counting the rest; those lines leave less room for the names.

## Command Line (CLI)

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

## Equivalence

| Goal | CLI | TUI |
|------|-----|-----|
| List resources | `tfui state -ci` | Press `s` |
| Inspect resource | `terraform state show ADDR` | `s` → navigate → `Enter` |
| Remove from state | `tfui state rm ADDR` | `s` → navigate → `d` → `y` |
| Rename in state | `tfui state mv A B` | `s` → navigate → `m` → type B → `Enter` → `y` |
| Taint resource | `tfui state taint ADDR` | `s` → navigate → `t` → `y` |
| Untaint resource | `tfui state untaint ADDR` | `s` → navigate → `T` → `y` |
| Import resource | `tfui import ADDR ID` | `s` → navigate → `n` → `Enter` → type ID → `Enter` → `y` |
| Batch delete | `tfui state rm X Y` | `s` → pin multiple → `!` → `d` → `y` |

## Related

- [Workspace](workspace.md) -- switch workspace before browsing state
- [Context](context.md) -- switch project chdir
- [Plan](plan.md) -- see what would change after state mutations
