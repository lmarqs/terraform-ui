---
layout: default
title: Each mutation is classified alone
seo:
  description: Why a tfui risk policy sees one planned change at a time and has to give every one a level
description: "Records why a risk policy sees one mutation at a time, and why a missing level is an error."
audience: "Contributors, people or agents, changing what a risk policy sees or returns. Know terraform; need no knowledge of the code"
---

# Each mutation is classified alone

A mutation is the create, update, delete or replacement of one resource in a plan. A risk policy, a set of rules that is
built into tfui or [written by the project](risk-policies-in-rego.md), gives it a risk level from `none` to `critical`.

## What we decided

1. **The policy sees one mutation**: the resource, the action, and the values before and after. It sees no other resource.
2. **The policy gives every mutation a level.** A missing level is an error. It does not mean `none`, and tfui does not ask
   the built-in policy instead. A project that wants a default writes one.
3. **Other changes get no level**, such as reads, outputs, and moves that change nothing else. tfui lists them as not
   assessed, which does not mean safe.
4. **The policy can tell a null value from one that is absent, sensitive or known only after apply.**
5. **The plan's level is the highest one.** If one mutation has no level, neither has the plan, and `tfui risk`, which
   reports the levels, fails.

Example: a plan updates a function and deletes a database, and the project's policy has rules for functions only. The
database shows an error, and the plan has no level.

## Why

- **One change explains its level** (rule 1). Reviewers check it, and authors test it, without the rest of the plan.
- **A gap must show** (rules 2 and 5). Otherwise a CI job could pass while nobody rated the deleted database.
- **Null and unknown differ** (rule 4). A code hash known only after apply can mean new code.

## What it costs

- A policy cannot rate a combination, such as deleting both replicas of a service.
- Policies are longer, because they name the kind of each value they read.

## What we rejected

- **Filling gaps from the built-in policy.** The project's policy would no longer show where a level comes from.
- **Skipping updates that change only list order or nulls**, which tfui marks as phantom. The order can matter.
