# docs/

The map of tfui's documentation: which page a fact goes on, and how to preview and check the site.

## What goes into the docs

The docs hold **features** and the **foundation** they stand on: decisions, architecture and the rules for views, commands
and tests. The code follows them.

**The docs never describe the implementation.** The test: could someone rewrite the code, with the same behavior and the
same design, and make the sentence untrue? Then it belongs in the code.

| In the docs | In the code |
|---|---|
| What a user, a script or a plugin author can rely on | How a function does it, and which one |
| Which parts there are, what each answers for, and which may depend on which | Which file, library or call does the work |
| A rule that every view, command or test follows | The test that checks the rule |
| Why we chose it | Why a line looks odd: a comment beside it |

**The docs change before the code.** A pull request that implements a page leaves the docs alone. If the page is wrong or
misses something, change the page first, in its own pull request.

## Before you write

- **Write only what a reader cannot find elsewhere.** Each fact has one home, and other pages link it. That home
  can be a code comment, a test or `mise tasks`.
- **Say what is true now.** History is in Git; plans and progress are in issues.

## Which page a fact goes on

| Fact | Goes in |
|---|---|
| A choice that someone would otherwise argue again | `decisions/`, one record per choice |
| What a feature does for its user: its keys, rules, flags and settings | `plugins/`, one page per feature |
| What a user gets that no single plugin owns | `features/` |
| What a script, an agent, a tape or a risk policy depends on, and the keys that work the same in every view | `reference/` |
| A rule for every view | `development/views.md` |
| A rule for every command | `reference/cli-ux.md` |
| A rule for tests | `development/testing.md` |
| Which parts tfui has, what each answers for, and which may depend on which | `development/architecture.md` |
| A step on the way to a working setup, and the `tfui.hcl` settings that no plugin owns | `guides/` |
| How to contribute, and how to repair a release | `development/index.md`, `development/releasing.md` |
| What a word means | [`CONTEXT.md`](../CONTEXT.md) |

A record says, in this order, what we decided, why, what it costs, and what we rejected and why. It can be read alone.

A record has a name that says what was decided, and no number. When the decision changes, edit the record. It tells no
story: neither what tfui did before, nor how far the code has come. Where the code differs, an issue says so, not the
record; the same goes for the glossary. [The list](decisions/index.md).

## Front matter

| Field | Holds |
|---|---|
| `title` | The title in the browser tab and in search results |
| `description` | What the page is, in one sentence that opens with a verb, such as "Lists every flag" |
| `audience` | Who opens the page, and what they know |
| `seo.description` | What search engines show in place of `description` |
| `key`, `category`, `default_enabled` | On a plugin's page: its key on Home, kind, and whether it is on by default |

## Sidebar, links and redirects

- **Sidebar:** `_data/nav.yml` lists the pages and their titles there. A page needs an entry to appear.
- **Links:** use relative `.md` paths, such as `[Apply](../plugins/apply.md)`. This map is not on the site, so a page links
  it on GitHub.
- **Redirects:** a page's path is its address. When a page moves or goes, add a file to `redirects/` with the old address
  as `permalink` and the new one as `redirect_to`.

## Preview and check the site

Jekyll builds the site from this directory; its theme is `_layouts/`, `_includes/` and `assets/`. A push to `main`
publishes it to [GitHub Pages](https://lmarqs.github.io/terraform-ui).

```bash
mise run docs:serve    # preview at http://localhost:4000/terraform-ui/, without search
mise run docs:build    # the site as it is published, with search, in docs/_site
mise run docs:check    # broken links, images and anchors in docs/_site
```

`mise run setup` installs what these need. `docs:check` reads the last build, so build first.
