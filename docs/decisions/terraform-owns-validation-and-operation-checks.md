---
layout: default
title: Terraform owns validation and operation checks
seo:
  description: Why tfui passes flags, values and a second command on to terraform and shows its answer, and what tfui itself refuses
description: "Records why tfui leaves it to terraform whether a command is allowed, also when two run at once."
audience: "Contributors, people or agents, adding a command, a flag or a view that runs terraform. Know terraform; need no knowledge of the code"
---

# Terraform owns validation and operation checks

The user asks tfui for something, and terraform may refuse it: a wrong value, a plan it cannot apply, a state that another
command has locked.

## What we decided

1. **tfui runs the command and shows terraform's answer,** also when tfui could have known that answer.
2. **tfui refuses only what never reaches terraform:** a flag that terraform's command does not have, and a file of tfui's
   own that it cannot read.
3. **A second command runs at once.** tfui neither refuses nor queues it: terraform's state lock decides. Waiting is the
   user's choice, with terraform's `-lock-timeout`, typed or set in tfui's configuration file.
4. **Leaving a view does not stop its command.** [What stops terraform](interrupts-reach-terraform-once.md) is
   another decision.
5. **tfui completes a switch of directory or workspace before it starts the next command**, which would otherwise run
   in the old place.

| The user asks for | What tfui does |
|---|---|
| A flag that terraform's command does not have | Reports the error itself. This is the only check on a flag |
| The value of a flag, or a combination of flags | Passes it to terraform |
| A plan that terraform cannot apply, such as one in JSON | Passes it to terraform and shows the error |
| Anything, with a configuration file `tfui.hcl` that tfui cannot read | Reports the error itself: there is no command to run yet |
| A change that needs a confirmation | Asks, and after a yes runs the command |
| A second command while an apply runs | Runs it. Terraform's answer depends on the command, as below |

| Started during an apply | Terraform's answer |
|---|---|
| `state list`, `show`, `output`, `validate`, `workspace list` | Works |
| `plan`, `state rm` | `Error acquiring the state lock` |
| `plan -lock-timeout=30s` | Waits up to 30 seconds for the lock |

## Why

- **Terraform already checks its input** (rule 1). A second copy of its rules in tfui can be wrong or out of date, and
  then it refuses something that works.
- **Terraform knows what can run together** (rule 3). A refusal by tfui would also block what works, such as listing
  resources during a plan.
- **Leaving a view is not a request to stop** (rule 4).

## What it costs

- Some errors come later than tfui could have given them.
- The user meets lock errors and must retry.
- What is read during an apply is soon out of date.

## What we rejected

- **Checking a command before running it**, to give an earlier error. tfui would hold a copy of terraform's rules.
- **A lock of tfui's own for each directory.** Reads would wait for no reason, and it misses a terraform started outside
  tfui.
- **Stopping a command when the user leaves its view.** An apply would stop halfway.
