---
layout: default
title: Contributing
seo:
  description: How to set up terraform-ui, change it, check the change and open a pull request
description: "Guides a new contributor from a clone to a pull request, and says how issues are labelled."
audience: "People and agents about to change tfui for the first time. Know Go and terraform"
---

# Contributing

Fork tfui, set it up with mise, make a change with its test, and open a pull request to `main`. This page takes you through
those steps, then covers issues, the roadmap and how agents share work.

Read [tfui is a thin interface over terraform](../decisions/thin-interface-over-terraform.md) before you write code. tfui
passes what the user asks on to terraform and shows the answer, so a change that refuses, checks or guards something
terraform already handles is not merged.

## Set up

You need Git and [mise](https://mise.jdx.dev/getting-started.html). mise installs Go, terraform and the other tools at the
versions the project uses.

1. [Fork the repository](https://github.com/lmarqs/terraform-ui/fork), then clone your fork:

   ```bash
   git clone https://github.com/<you>/terraform-ui.git
   cd terraform-ui
   ```

2. Install the tools, then the dependencies:

   ```bash
   mise trust
   mise install
   mise run setup
   ```

## Run tfui

Start your copy on the plan and the state that the tests use:

```bash
mise run dev --plan tests/fixtures/plan.json --state tests/fixtures/state.json
```

Home lists the screens. Press `p` for the plan, `s` for the state, and `q` to go back and to quit. To run tfui on a
project of your own, use `mise run dev --project <directory>`.

## Make a change

1. Create a branch: `git switch -c <branch>`.
2. Find the code. Each feature is a plugin in `plugins/<id>/`; [Architecture](architecture.md) says what is in the other
   directories and how the parts fit. [`CONTEXT.md`](https://github.com/lmarqs/terraform-ui/blob/main/CONTEXT.md) defines
   the words the code uses.
3. Write a test that fails, then the code that makes it pass. [Testing](testing.md) says which kind of test fits.
4. While you work, test the package you change:

   ```bash
   mise run test:unit ./plugins/<id>/...
   ```

5. When a page describes what you changed, update it.
   [The docs map](https://github.com/lmarqs/terraform-ui/blob/main/docs/README.md) says which page holds what, and how to
   preview the site.

## Check it and open a pull request

1. Run the Done check in
   [`AGENTS.md`](https://github.com/lmarqs/terraform-ui/blob/main/AGENTS.md#quick-reference). A change is done when it
   passes.
2. Commit with a [conventional commit](https://www.conventionalcommits.org/) message, such as
   `fix(state): keep the cursor after a refresh`. On `main`, `feat:` and `fix:` commits
   [release a new version](releasing.md), and their messages become its release notes.
3. Push the branch with `git push -u origin <branch>`, and open the link that Git prints.
4. In the pull request, say what changes for the user and how you checked it. Write `Fixes #<number>` to close the issue
   when the pull request is merged.

CI repeats the checks and runs the slower tests. It also fails when a line of code has no test.

## Issues and labels

Bugs that users report, planned features and refactors are [GitHub issues](https://github.com/lmarqs/terraform-ui/issues).
To file one, choose [a form](https://github.com/lmarqs/terraform-ui/issues/new/choose): it says what to write and
sets the first label. To pick one, filter by label. An issue can have several:

| Label | The issue is |
|---|---|
| `bug` | Something that does not work as it should |
| `enhancement` | Something new for the user |
| `roadmap` | A planned feature |
| `ux` | About keys, screens, hints or output |
| `refactor` | A change to the code that users do not see |
| `tech-debt` | A known weakness in the code |
| `documentation` | Only about the docs |

## Roadmap

The roadmap is the open issues with the
[`roadmap` label](https://github.com/lmarqs/terraform-ui/issues?q=is%3Aissue+is%3Aopen+label%3Aroadmap).

## Coordinating agents

The coordinator, the agent that gives tasks to others, answers for what they deliver. It writes acceptance criteria for each
task. A worker delivers commits on its own branch and a report with the result of every check, also of those that did not
run. It does not push, merge or change issues.

Before accepting a delivery, the coordinator:

1. Compares the diff and the report with the acceptance criteria.
2. Confirms that the checks passed on the delivered commit and that nothing is uncommitted.
3. Has every finding fixed.

It then pushes or merges as the user asked, and updates the issue. It asks the user when a decision about scope or behavior is
open.
