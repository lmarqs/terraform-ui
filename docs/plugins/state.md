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
| Rename in state | `s` → navigate → `m` → type the new address → `Enter` → `y` | `tfui state mv ADDR NEW_ADDR` |
| Taint resource | `s` → navigate → `t` → `y` | `tfui state taint ADDR` |
| Untaint resource | `s` → navigate → `T` → `y` | `tfui state untaint ADDR` |
| Import resource | `s` → navigate → `n` → `Enter` → type ID → `Enter` → `y` | `tfui import ADDR ID` |
| Batch delete | `s` → pin multiple → `!` → `d` → `y` | `tfui state rm ADDR1 ADDR2` |

## In tfui

Press `s` on Home. tfui loads the current state.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List & detail |
| `PgUp` / `PgDn` | Move by a page | List & detail |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List & detail |
| `Enter` / `i` | Inspect resource detail | List |
| `/` | Filter by address (fuzzy) or by an [attribute value](#find-a-resource-by-value) | List |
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
| `e` | Edit in [your editor](../reference/cli-reference.md#environment-variables) | List (cursor item) & detail |
| `x` | Reveal the next [sensitive value](#sensitive-values), or hide the last one | Detail of a resource with sensitive attributes |
| `!` | Batch action palette | List (when pins > 0) |
| `Ctrl+r` | Reload state | List, except while loading |
| `u` | Force-unlock | Error (locked) |
| `Esc` | Close the filter or details; from the list, go Home, or quit a standalone `tfui state`, but not [while a removal or move runs](../reference/keys.md#leave-a-view-while-it-works) | Any |
| `q` | Close details; from the list, go Home, or quit a standalone `tfui state`, which tfui [refuses](../reference/keys.md#a-view-started-as-a-command) while a removal or move runs | Any, except an open filter |

When terraform cannot show a resource, the list stays, and one line in it gives the first line of the error until the next key in the list. A terminal too short for both shows the resources without that line.

While a removal or move runs, the first line says what is running and for how long, and:

- The keys that start another terraform command do nothing: `Enter` on a resource, `Ctrl+r`, `d`, `m`, `t`, `T`, `n`, `x` and `!`.
- Pins cannot change: tfui refuses `Space` and `Ctrl+u`.
- `Esc` still closes a filter or details but [does not leave the list](../reference/keys.md#leave-a-view-while-it-works).

### Find a resource by value

Press `/` and type or paste part of a value, such as an ID, an ARN or a tag. From 3 characters on, the filter also searches the text values in each resource's attributes, nested ones included. The characters have to appear next to each other, and upper and lower case are the same. Numbers and booleans are not searched.

The filter takes only [some characters](../reference/keys.md#filter-a-list), so no spaces, `=`, `,` or non-ASCII letters. To find a value that holds one of them, type a part without it.

Such a row names the first attribute that matches:

```text
[ ] aws_vpc.main  aws_vpc (matches id)
[ ] aws_instance.web[0]  aws_instance (matches tags.env)
```

The flat list puts these rows after the ones whose address matches; the tree keeps its order.

A value that terraform marks sensitive is never searched. A filter that is part of one looks the same as a filter without a match.

### Deposed objects

When terraform replaces a resource with `create_before_destroy` and cannot destroy the old object, both stay in the state at one address. The row and the details of the old one show its key:

```text
[ ] aws_db_instance.main  aws_db_instance
[ ] aws_db_instance.main (deposed 0000000a)  aws_db_instance
```

`Enter`, `x` and the filter tell the two apart. The other keys act on the address, as terraform does: `d` and `m` take both objects, `t` and `T` only the current one, and a pin marks both rows.

### Sensitive values

In the detail view, an attribute that terraform marks sensitive, whole or in part, shows as `(sensitive)`. A value that terraform does not mark still shows, such as the `output` of a `terraform_data` whose `input` is sensitive.

`x` reveals the first of these attributes, whole, and scrolls to it. Each further press hides that one and reveals the next; after the last, `x` hides it. While terraform reads the value, the title says `Revealing password... 4s`, and `Esc` closes the details without waiting. When terraform cannot read it, the line below the title says why.

The details are JSON, so a `"` or `\` in a value shows with a backslash before it, and a line break shows as `\n`.

A revealed value is hidden again when you close the details or another view opens, also one on top such as Risk, and when a removal or move starts.

`-state` also opens a raw state file, the output of `terraform state pull`. When the terraform version that wrote it did not record there the attributes that the provider marks sensitive, tfui cannot hide them, and the filter searches them. Prefer the output of `terraform show -json`: from a raw file, the filter also leaves out the rest of an attribute when tfui cannot tell for sure which part of it is sensitive, as in an object whose only keys are `type` and `value`.

### Delete a resource with its instances

`terraform state rm aws_instance.web` also removes every instance of that resource, such as `aws_instance.web[0]`. When the list holds both, `d` on the row without a key asks about all of them:

```text
  aws_instance.web
  aws_instance.web[0]
  aws_instance.web[1]

Remove 3 resources from state? (y/n)
```

The addresses take the place of the list or the detail view, whole, and the movement keys scroll them. `d` on a row with a key removes only that instance.

### Batch actions

Pin resources with `Space`, then press `!` to act on all of them. The palette offers delete, taint, untaint and edit; move and import work on one resource, so they are off when the pins select several. Plan [shares these pins](../reference/keys.md#pins).

**What the pins select.** A pin without its instance key (`aws_instance.web`), as `tfui -target` can set, selects every listed instance. Those rows show as pinned, and `Space` on any of them drops that pin.

**What the question lists.** A delete, taint or untaint question about several resources gives their number and lists each address whole, in place of the view. The movement keys scroll it, and no filter or collapsed module hides an address. They come in the order the action goes through them:

1. the listed resources, in the order of the pins that select them
2. the pins that match no listed resource, which terraform answers for

**When the pins change**, as when a finished plan unpins a resource it does not change, the palette and any question about the pins close and change nothing. A prompt for a new address or an ID stays open; if the resource is no longer pinned when you submit the last one, the confirmation does not open. A question about the row under the cursor also stays open.

**Moving a pin that matches no listed resource** does nothing and says so, because `state mv` moves every instance of an address without its instance key.

### How a batch delete runs

- **One call covers a resource and its instances.** After the address of a resource without a key, delete makes no call for its instances: terraform already removed them and would fail to find one again. The question and the result count such an instance when it is listed, and leave out a pin on an unlisted one.
- **Some pins are left out.** `state rm` removes every instance of an address without its instance key, so delete skips an unlisted pin without one, such as `aws_instance.web`. It keeps one that names a single instance, such as `aws_instance.web[0]`. The question starts with the pins it skips, naming two and counting the rest, and still asks about the other resources.
- **The first error stops it.** If it had already removed some, the result says how many above the error, as in "1 of 2 removed".

Whenever a delete, from the palette or with `d`, removes something, or a move succeeds, the plan is marked stale: Plan re-plans the next time you open it.

### A terminal too small for the question

A question that [does not fit the terminal](../reference/keys.md#a-terminal-too-small-for-the-question), such as one about an address too long for it, closes and changes nothing. Make the terminal larger and press the key again.

## Moving between screens

```text
Home ──s──→ State (list)
               │
               ├── Enter → Detail (inspect) ──Esc──→ back to list
               ├── / → Filter (type to search) ──Esc──→ back to list
               ├── d → Confirm delete ──y──→ deleted, refresh
               ├── m → Enter new address ──Enter──→ Confirm move ──y──→ moved, refresh
               ├── t → Confirm taint ──y──→ tainted, refresh
               ├── Space → toggle pin
               ├── ! → Batch palette → act on the pinned resources
               └── q → Home
```

## On the command line

Type `tfui state` where you would type `terraform state`: the verb, its arguments and flags, the output and the exit code
are terraform's, and no screen opens. **`show` and `pull` print sensitive values**, which the view hides.

```bash
tfui state show aws_instance.web                  # the attributes of one resource
tfui state pull > backup.tfstate                  # the whole state
tfui state push -force backup.tfstate             # overwrites the state
tfui state replace-provider hashicorp/aws acme/aws  # terraform asks first
```

The [CLI reference](../reference/cli-reference.md#tfui-state) says which flags tfui keeps for itself. `tfui state`
without a verb opens the view, and `tfui state -ci -json` prints the address and type of each resource as JSON.

### State Mutations

**The commands below run at once, without asking.** For a question first, use the view, or [`tfui taint` and `tfui untaint`](taint.md#on-the-command-line).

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
