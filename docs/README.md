# docs/

The documentation of tfui that its code, its issues and its history do not hold. Each directory holds one kind of
page, listed below; put a fact on the kind of page whose reader relies on it. Read this map before adding or moving a
page.

**Write only what a reader cannot find elsewhere.** When a code comment, a test, `mise tasks` or another page says it, link
that or leave it out. A bug fix adds a test; it changes a page only when what the page says is no longer true.

**A page is not a journal.** It says what is true now; a page for users describes what the program does today. Keep the
reason for a rule and a real example that shows it; leave out when something changed, who decided it, which pull request
shipped it and what the page said before. Git and the issues hold those.

Planned features, refactors and reported bugs are tracked in GitHub issues and on the project board
([backlog](development/backlog.md)); the
[risk implementation plan](https://github.com/lmarqs/terraform-ui/blob/research/risk-plugin/tasks/prd-risk.md) is archived on the research branch. Definitions and architecture stay under `docs/`. The general glossary
is [`CONTEXT.md`](../CONTEXT.md) at the repository root.

Every page except this map is published to [the site](https://lmarqs.github.io/terraform-ui) by
`.github/workflows/pages.yaml`. A page's directory is part of its URL, so a page that moves or goes leaves a
redirect: a file in `redirects/` with the old address as `permalink` and the new one as `redirect_to`. The sidebar is
`_data/nav.yml`; how the site is built is in [Development](development/index.md).

## Kinds of page

### Decisions: `decisions/`

A record of one choice that shaped tfui and is costly to reverse: what forced it, the options weighed and what it
costs. A fact belongs here when someone would otherwise argue the choice again. A record says, in this order, what we
decided, why, what it costs, and what we rejected and why. A good one can be read alone by someone who has not seen the
code.

A record has a name that says what was decided, and no number. When the decision changes, edit the record. It states the
decision also where the code does not follow yet, and says so in one sentence that links the issue; the glossary and the
standards do the same. How the code works belongs to the page that owns it. [The list](decisions/index.md); the records
still in [`adr/`](adr/index.md) move here one group at a time.

### Features: `plugins/` and `features/`

What tfui does for its user, and why it does it so. Readers look for features, so the site calls every screen one and
keeps "plugin" for the `tfui.hcl` block and the contributor pages. `plugins/` holds one page per feature that is a
plugin: what it is for, its keys, rules, flags and settings, with `id`, `key` and `category` in front matter.
`features/` holds [the list](features/index.md), built from `_data/nav.yml`, and the pages that no one plugin owns. A
fact belongs here when a user relies on it and the code is the only other place it shows. A good page opens with what
the user gets and a demo, then the tasks, then the keys, and keeps rules, thresholds and limits below them, with a
worked example where a rule is arithmetic.

### Interfaces: `reference/`

The [risk policy contract](reference/risk-policy-contract.md) owns risk terminology and accepted semantic boundaries;
it distinguishes planned interfaces from implemented ones. Other references describe what a caller of tfui depends
on: every command and flag, the keys that work the same in every view, what goes to stdout and stderr in each mode with the exit codes, and the tape language macros are written in. A fact belongs here when a script, an agent or a tape breaks if
it changes. A good page is complete for its interface and says, for each item, what it accepts and what it returns.

### Standards: `reference/cli-ux.md`, `reference/tui-ux.md`, `development/view-contract.md`, `development/testing.md`

The rules every new command, view or test follows, where no check enforces them. A fact belongs here when it
constrains something a contributor writes, wherever it is written: how a key is bound, where a confirmation lives,
how a view shows a load, which level a test runs at. A good standard gives each rule its reason, so a case its words leave open can be decided
by its intent. The `tfui-cli-ux`, `tfui-tui-ux` and `tfui-conventions` skills summarize these pages for agents and
link them; the page owns the rule. What a user can count on in every view is in `reference/keys.md`; the standards say
what a contributor does to keep it so.

### Architecture: `development/architecture.md` and feature designs

How the parts fit together: the SDK, the app internals, the plugins, the event bus and the runtimes, with the
directory each lives in. A fact belongs here when it is about the whole and no single file shows it. A good page
lets a reader go from a box on the diagram to the code, and links the decision behind each shape.

A feature design says which parts one feature has, how they work together and what must hold when they change. The
options weighed belong to its decision record, and progress to issues. The
[risk policy architecture](development/risk-policy-design.md) is one;
[runtime evidence](https://github.com/lmarqs/terraform-ui/blob/research/risk-plugin/docs/development/risk-policy-runtime-research.md) records the versioned research behind it.

### Guides: `guides/`

Step by step from nothing to a working setup: installing, configuring `tfui.hcl`, scaffolding a project. A fact
belongs here when a new user needs it in that order to get started. What a plugin's setting does is stated on the
plugin page and the guide links it; the settings no plugin owns (`terraform`, `member`, `defaults`, `workspace`,
`var_file`, `var`, `lock_timeout`) are listed in [the configuration guide](guides/configuration.md). A good guide ends
with tfui running on the reader's project.

### Contributing: `development/backlog.md`, `development/agentic.md`, `development/releasing.md`, `development/index.md`

How a contributor works here: filing and moving issues, the board's statuses and labels, coordinating agent tasks,
reviewing deliveries, recovering a failed release, and maintaining the docs site. A fact belongs here when a
contributor follows it as a procedure and it is not a rule of the code. A good page lets a contributor do the task
without asking.

## Where a fact goes: targets with a saved plan

Terraform ignores `-target` when it applies a saved plan file: it applies the whole plan and exits 0. tfui's
pipeline passes a plan file to apply, so targets have to be baked into the plan. That one subject lands on four
pages:

- Why the pipeline puts targets on plan and never on apply, and the target-leak bug that settled it:
  [ADR-0019](adr/0019-unidirectional-data-flow.md), a decision.
- What happens when you press `a` with resources pinned (Plan replans with `-target` and shows that plan; `a` there hands
  its file to Apply, which confirms and applies it): [Plan](plugins/plan.md), a feature.
- That `tfui apply -target=X` opens a targeted plan for review before applying it, and only `-auto-approve` plans and
  applies in one shot: [the CLI reference](reference/cli-reference.md), an interface.
- That a view asks its question once, from the plugin that runs the action:
  [View contract](development/view-contract.md), a standard.

## Front matter

`description` says what the page is, in one sentence opening with a verb that names its kind, such as "Records why"
or "Lists every flag", so a reader of a listing knows whether to open it. `audience` says who opens it and when.
`seo.description`, when present, is what search engines and link previews show in place of `description`
(`_plugins/seo_description.rb`). Keep `layout`, `title`, `permalink`, and on plugin pages `id`, `key`, `category` and
`default_enabled`. The sidebar comes from `_data/nav.yml` alone: nothing reads `parent`, `nav_order` or `has_children`.

## Misfilings we meet

- A feature's rule restated on another page. Giveaway: the same threshold or key on both; keep it on the feature's own
  page and link it.
- A CLI or TUI convention written into one plugin's page. Giveaway: it names a key layer, a bar or an output channel
  that every plugin shares; it belongs to a standard, or to `reference/keys.md` when a user relies on it.
- A decision's reasoning written into a plugin page. Giveaway: "we chose" or a rejected alternative; it belongs to a
  record, linked from the page.
- An interface's tables restated on a feature page. Giveaway: an exit-code or stdout/stderr table; it belongs to
  `reference/cli-io-contract.md`, linked from the feature page.
- A plan or status kept in a page. Giveaway: a list updated by hand as work lands; it belongs to an issue.
