---
layout: default
title: Agentic development
parent: Development
nav_order: 2
description: "Coordinate agent tasks and review their deliveries."
audience: "Contributors and coordinating agents who know Git and mise and need the repository's agent workflow"
---

# Agentic development

The coordinator reviews and delivers every task, including tasks it delegates. It prepares acceptance criteria, reviews
every diff, verifies checks, and resolves failures before delivery.

## Roles and task tracking

The **coordinator** is the agent working with the user: it owns task selection, review, follow-up fixes, and delivery.
A **worker** is an agent assigned a task with acceptance criteria. Worker completion and coordinator acceptance are
separate: a closed Bead still needs review.

Beads stores the execution tasks, grouped into an **epic**. GitHub issues remain the project backlog; the epic breaks
that work into tasks a worker can complete and test. The
[Beads skill](https://github.com/lmarqs/terraform-ui/blob/main/.agents/skills/beads/SKILL.md) owns tool setup and
tracker discovery.

The coordinator proceeds with routine fixes and reviews. It asks for input when a scope or product decision remains
open, or when an action needs access or authorization the user has not already granted. Publishing and merging
follow the user's delivery instructions.

## Review each delivery

For each delivery, the coordinator:

1. Compares the diff and final worker response with the task's acceptance criteria.
2. Confirms the required checks passed for the delivered changes, including any task-specific regression tests.
3. Checks the Bead status, commits, and worktree status together.
4. Resolves review findings before publishing. Workers do not push, merge, or update Beads; the coordinator does.
