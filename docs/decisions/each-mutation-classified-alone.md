---
layout: default
title: Each mutation is classified alone
seo:
  description: Why a tfui risk policy sees one planned change at a time and has to give every one a level
description: "Records why a risk policy sees one mutation at a time, and why a missing level is an error."
audience: "Contributors, people or agents, changing what a risk policy sees or returns. Know terraform; need no knowledge of the code"
---

# Each mutation is classified alone

A mutation is the create, update, delete or replacement of one resource in a plan. A risk policy, a set of rules
built into tfui or [written by the project](risk-policies-in-rego.md), gives it a risk level from `none` to `critical`.

## What we decided

1. **The policy sees one mutation**: the resource, the action, and the values before and after. It sees no other resource.
2. **The policy gives every mutation a level.** A missing level is an error, not `none`, and tfui does not ask the
   built-in policy. A project can write a default level into its policy.
3. **Other changes get no level**, such as reads, outputs, and moves that change nothing else. tfui lists them as not
   assessed, not as safe.
4. **The policy can tell a null value from one that is absent, sensitive or known only after apply.** It never gets the
   sensitive value.
5. **The plan's level is the highest one.** If one mutation has no level, neither has the plan, and `tfui risk`, which
   reports the levels, fails.

Example: a plan updates a function and deletes a database, and the policy rates only functions. The database
shows an error, and the plan has no level.

## Why

- **One change explains its level** (rule 1). Nobody needs the rest of the plan to check it.
- **A gap must show** (rules 2 and 5). Otherwise a CI job that runs `tfui risk` could pass with the deleted
  database unrated.
- **Null and unknown differ** (rule 4). A code hash known only after apply can mean new code.

## What it costs

- A policy cannot rate a combination, such as deleting both replicas of a service.
- An author must check whether a value is known, null, sensitive and so on before using it.

## What we rejected

- **Filling gaps from the built-in policy.** The project's policy would no longer show where a level comes from.
- **Skipping updates that differ only in null against an absent field**, called phantom in tfui. The policy decides
  whether that matters.
