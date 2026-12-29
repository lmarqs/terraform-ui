---
layout: default
title: Terraform's lock decides when two commands run at once
seo:
  description: Why tfui runs a second terraform command while one is running, and neither refuses it nor makes it wait
description: "Records why tfui leaves it to terraform's state lock whether two commands can run at once."
audience: "Contributors, people or agents, adding a command or a view that runs terraform. Know terraform; need no knowledge of the code"
---

# Terraform's lock decides when two commands run at once

A user of tfui can start a terraform command while another one runs. Commands such as `plan` and `apply`
lock the state, and another command that needs the lock fails.

## What we decided

1. **tfui runs the second command at once and shows terraform's answer.** It neither refuses nor queues.
2. **Waiting is the user's choice**, with terraform's `-lock-timeout`, typed or set in tfui's configuration file.
3. **Leaving a view does not stop its command.** [What stops terraform](interrupts-reach-terraform-once.md) is
   another decision.
4. **tfui completes a switch of directory or workspace before it starts the next command**, which would otherwise run
   in the old place.

| Started during an apply | Terraform's answer |
|---|---|
| `state list`, `show`, `output`, `validate`, `workspace list` | Works |
| `plan`, `state rm` | `Error acquiring the state lock` |
| `plan -lock-timeout=30s` | Waits up to 30 seconds for the lock |

Not in the code yet: today tfui refuses or queues. [#272](https://github.com/lmarqs/terraform-ui/issues/272) first tests
whether an `init` that downloads providers needs an exception.

## Why

- **Terraform knows what can run together** (rule 1). A refusal by tfui would also block what works, such as listing
  resources during a plan.
- **Leaving a view is not a request to stop** (rule 3). The user may want to see another.

## What it costs

- The user meets lock errors and must retry.
- What is read during an apply is soon out of date.

## What we rejected

- **A lock of tfui's own for each directory.** Reads would wait for no reason, and it misses a terraform started outside
  tfui.
- **Stopping a command when the user leaves its view.** An apply would stop halfway.
