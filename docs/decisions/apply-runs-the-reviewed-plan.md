---
layout: default
title: Apply runs the plan the user reviewed
seo:
  description: Why tfui applies the plan file the user reviewed, passes targets to plan only, and deletes only its own plan files
description: "Records why Apply runs the reviewed plan file, where targets go, and who deletes the file."
audience: "Contributors, people or agents, changing how tfui plans or applies. Know terraform; need no knowledge of the code"
---

# Apply runs the plan the user reviewed

Plan and Apply are views of tfui. Plan runs `terraform plan`, saves the plan file and shows the changes. Apply asks for
confirmation and runs `terraform apply` with that file.

## What we decided

1. **After a review, Apply runs the reviewed plan file.** Apply makes no plan and passes no `-target`.
2. **Before a review, targets go to Plan.** They come from `-target` flags and Plan's pins (resources the user marked).
   An apply clears these pins, so they do not limit the next plan. Pins in State, the list of existing resources, are for
   actions such as delete, never targets.
3. **Plan does not hand Apply an outdated plan**, such as one made before the state or Plan's pins changed. Asking to apply
   shows a new plan, and the user asks again.
4. **Plan deletes the files it made** when it plans again, on a switch of directory or workspace, and when tfui ends. A
   file the user gives goes to terraform unchanged and is never deleted.

| The user | Terraform runs |
|---|---|
| Runs `tfui apply -target=X` and reviews | `plan -target=X`, `apply` with that plan file |
| Skips the review: `tfui apply -auto-approve -target=X` | `apply -auto-approve -target=X` |
| Runs `tfui apply my.tfplan` | `apply my.tfplan` |

Not in the code yet: a given file ([#271](https://github.com/lmarqs/terraform-ui/issues/271)) and separate pins in Plan
and State ([#273](https://github.com/lmarqs/terraform-ui/issues/273)).

## Why

- **What runs is what the user read** (rules 1 and 3). Apply once planned again with
  [targets kept from another directory](context-replaced-whole.md), and terraform changed the wrong resources.
- **Terraform ignores `-target` with a plan file** (rule 2) and silently applies the whole plan.
- **A plan file holds variable values as readable text** (rule 4).

## What it costs

- To apply part of a reviewed plan, the user pins it and reviews again.

## What we rejected

- **Deleting every file after its apply.** That includes the user's.
- **Default targets in tfui's configuration file.** Teammates would take partial plans as complete.
