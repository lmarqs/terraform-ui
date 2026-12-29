---
layout: default
title: How to Review a Large Terraform Plan
parent: Guides — Getting Started with Terraform UI
nav_order: 4
seo:
  description: "Review a Terraform plan with many changes: start with the riskiest resources, read the phantom changes, check each module's impact, then apply a subset."
description: "Guides a user through reviewing a plan with many changes, from the riskiest change to a partial apply."
audience: "Users facing a plan too long to read line by line"
---

# Review a large Terraform plan

A plan with a hundred changes hides the one delete that matters. Read it by risk instead of from top to bottom: find
the dangerous changes, look through the phantom ones, check which modules are hit, then apply only what you have
reviewed. You need tfui [installed](getting-started.md) and a project where `terraform init` has run.

![Plan review with a risk badge on each change]({{ site.baseurl }}/assets/demo/plan-review.gif)

## 1. Open the plan

Run `tfui` in the project and press `p`. tfui runs `terraform plan` and lists the changes. Press `Ctrl+t` to group them
by module, as a tree. Press `/` and type `-` to keep only deletes, or `-/+` to keep only replacements. All keys are in
[Plan](../plugins/plan.md).

To review a plan that CI or a teammate produced, convert it to JSON and open that:

```bash
terraform show -json tfplan > plan.json
tfui -plan ./plan.json
```

The JSON is for review only: tfui [does not apply it](../plugins/plan.md#a-plan-loaded-with--plan).

## 2. Read the riskiest changes first

Press `Esc` if the filter is open, then `R`. Changes are grouped from critical to none, each with the reason for its level.
Read every critical and high change in full before anything else. [Risk](../plugins/risk.md) covers the view, and
[How a level is decided](../plugins/risk.md#how-a-level-is-decided) the rules. `Esc` returns to the plan, `q`
goes to Home; both keep the pins.

## 3. Look through the phantom changes

Press `P`, in the plan or in Risk. This lists the updates whose values are equal once tfui ignores the order of
lists and treats null and absent alike. Order can matter, as in a command's arguments, so read the diff before you leave
one out ([issue #264](https://github.com/lmarqs/terraform-ui/issues/264)). [Phantom changes](../plugins/phantom.md) gives
the rules.

## 4. Check which modules are hit

Press `B`, from any of these views. Modules are sorted by impact, so one you did not expect to touch stands out.
[Blast radius](../plugins/blastradius.md) gives the scoring.

## 5. Apply only what you reviewed

This step needs a plan tfui made. If you opened a JSON plan, run `tfui` without `-plan` and press `p`; otherwise press
`Esc` to return to the plan. Press `Space` on each change you are ready to apply, then `a`. tfui plans again
with only those resources as targets and shows that plan. Review it, then press `a` again to confirm the apply. [Apply](../plugins/apply.md#targeting) covers targeting.

A targeted apply leaves the rest of the plan pending. Finish with a full plan, so nothing is forgotten.
