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

1. **A project writes its policy in Rego**, the language of Open Policy Agent (OPA). OPA is part of tfui; nothing
   else is needed.
2. **`tfui.hcl`, the configuration file, only names the policy's file or directory.** It holds no rules.
3. **One policy applies, whole.** A project's policy replaces the built-in one. A directory or workspace can have its
   own, which then replaces the project's.
4. **A policy only informs.** Neither a level nor a broken policy changes or blocks a terraform command, with one exception
   in rule 5. Only `tfui risk`, which reports the levels, can fail: on a broken policy, or at a level the caller chose.
5. **We trust policy authors** like terraform authors. A policy gets no network, files or sensitive values, but tfui does not
   stop one that runs forever. On screen, the level keeps loading and an apply still works. Without screens (`-ci`),
   `tfui plan` and `tfui risk` hang.

## Why

- **The action and the resource type say too little** (rule 1). A new `filename` on an AWS Lambda function can overwrite code
  that another pipeline deployed. tfui once rated it like a memory change. Which attributes matter differs by project, and
  none should wait for a tfui release.
- **Rego already has documentation and a test tool** (rules 1 and 2).
- **Reading one policy shows every rule** (rule 3).

## What it costs

- Authors learn Rego, and own a full policy even to change one rule.
- OPA adds 15.0–16.2 MiB to tfui.

## What we rejected

- **Rules in HCL or YAML.** These become our own language.
- **CEL**, a language for single conditions. We would still design the file format.
- **OPA outside tfui.** Every machine would need it. With OPA only in CI, reviewers in tfui see no levels.
