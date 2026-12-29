---
layout: default
title: Apply runs the plan the user reviewed
seo:
  description: Why tfui applies the plan file the user reviewed, passes targets to plan only, and deletes only its own plan files
description: "Records why Apply runs the reviewed plan file, where targets go, and who deletes the file."
audience: "Contributors, people or agents, changing how tfui plans or applies. Know terraform; need no knowledge of the code"
---

# Apply runs the plan the user reviewed

Plan and Apply are two views of tfui. Plan runs `terraform plan`, saves the plan file and shows the changes. Apply asks for
confirmation and runs `terraform apply` with that file.

## What we decided

1. **After a review, Apply runs the plan file that the user reviewed.** Apply makes no plan and passes no `-target`.
2. **Before a review, targets go to Plan.** They come from `-target` on the command line and from pins, resources the user
   marks in Plan. Pins in State, the list of existing resources, mark what to delete or taint and never become targets.
3. **Plan does not hand Apply an outdated plan**, such as one made before the state or the pins in Plan changed. Asking to
   apply shows a new plan, and the user asks again.
4. **Plan deletes the files it made.** A file the user gives goes to terraform as it is, and tfui never deletes it.

| The user | Terraform runs |
|---|---|
| Runs `tfui apply -target=X` and reviews | `plan -target=X`, `apply` with that plan file |
| Skips the review: `tfui apply -auto-approve -target=X` | `apply -auto-approve -target=X` |
| Runs `tfui apply my.tfplan` | `apply my.tfplan` |

Not in the code yet: a given file ([#271](https://github.com/lmarqs/terraform-ui/issues/271)) and separate pins in Plan
and State ([#273](https://github.com/lmarqs/terraform-ui/issues/273)).

## Why

- **What runs is what the user read** (rules 1 and 3). Apply once planned again with targets the screen did not show, and
  terraform changed the wrong resources.
- **Terraform ignores `-target` with a plan file** (rule 2) and applies the whole plan without a warning.
- **A plan file holds variable values as readable text** (rule 4), so Plan deletes its own once useless.

## What it costs

- To apply part of a reviewed plan, the user pins it and reviews a new plan.

## What we rejected

- **Deleting every file after its apply.** That includes the user's.
- **Default targets in `tfui.hcl`.** A teammate would take the partial plan as complete.
