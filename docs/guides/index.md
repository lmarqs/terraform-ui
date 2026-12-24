---
layout: default
title: Guides — Getting Started with Terraform UI
nav_order: 2
has_children: true
seo:
  description: Install terraform-ui, configure it for your project, and start reviewing terraform plans interactively.
description: "Lists the guides that take a new user from install to a configured project."
audience: "New users who know Terraform"
---

# Guides

Install tfui and review a first plan, then configure it for a project with several root modules.

- [Getting started](getting-started.md) — install tfui, run it on a project and review a plan
- [Review a large plan](review-large-plan.md) — find the risky changes first, then apply only what you reviewed
- [Configuration](configuration.md) — set up `tfui.hcl` for members, workspaces and var-files; every setting no
  plugin owns
- [Scaffold](scaffold.md) — generate `tfui.hcl` from the Terraform directories tfui finds
