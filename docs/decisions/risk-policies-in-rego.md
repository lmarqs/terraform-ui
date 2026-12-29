---
layout: default
title: Risk policies are written in Rego
seo:
  description: Why a project writes its terraform risk rules in Rego, and why tfui contains the program that runs them
description: "Records why a project's risk rules are written in Rego, why tfui runs them itself, and which policy applies."
audience: "Contributors, people or agents, changing how tfui rates changes. Know terraform; need no knowledge of Rego or the code"
---

# Risk policies are written in Rego

tfui gives planned changes a risk level, from `none` to `critical`, with a reason. The rules that choose the level are a
risk policy. tfui has a built-in policy, and a project can write its own.

## What we decided

1. **A project writes its policy in Rego**, the language of Open Policy Agent (OPA). OPA is part of tfui, so using a policy
   needs no other program.
2. **`tfui.hcl`, the configuration file, only names the policy's file or directory.** It holds no rules.
3. **One policy applies, whole.** A project's policy replaces the built-in one. A policy set for one directory or workspace
   replaces the project's there. tfui never combines two.
4. **A policy only informs.** Neither a level nor a broken policy changes or blocks a terraform command. Only `tfui risk`,
   which reports the levels, can fail: on a broken policy, or at a level the caller chose.
5. **We trust policy authors** like authors of terraform code. A policy gets no network, no files and no values marked
   sensitive, but tfui does not stop one that runs forever.

## Why

- **The action and the resource type say too little** (rule 1). A new `filename` on an AWS Lambda function can overwrite code
  that another pipeline deployed. tfui once rated it like a memory change, with the same reason. Which attributes matter
  differs by project, and none should wait for a tfui release.
- **Rego already has documentation and a test tool** (rules 1 and 2).
- **Reading one policy shows every rule that applies** (rule 3).

## What it costs

- Authors learn Rego, and own a full policy even to change one rule.
- OPA adds 15.0–16.2 MiB to tfui.

## What we rejected

- **Rules in HCL or YAML.** They would grow into a language of our own.
- **CEL**, a language for single conditions. We would still design the file and its tests.
- **OPA outside tfui.** Every machine would need the right version. With OPA only in CI, reviewers in tfui see no levels.
