---
layout: default
title: Interrupts reach terraform once, and tfui waits for it
seo:
  description: Why tfui interrupts terraform only once, waits for it without a time limit, and lets only the user cut the wait short
description: "Records why terraform gets one interrupt and is waited for, and what Ctrl+C in a terminal changes."
audience: "Contributors, people or agents, changing how tfui stops terraform or ends. Know terraform; need no knowledge of the code"
---

# Interrupts reach terraform once, and tfui waits for it

An interrupt is the signal that asks a program to stop. After the first, terraform finishes what it is creating or
changing, saves the state and unlocks it. After a second, terraform exits at once.

## What we decided

1. **Terraform gets one interrupt**, whether the user presses `Ctrl+C` or quits tfui, or a CI job is cancelled. This
   holds for every terraform command, also one that only reads.
2. **tfui waits until terraform has ended**, with no time limit, before it exits.
3. **Only a new request cuts the wait short.** On another `Ctrl+C` or cancel while it waits to exit, tfui exits at once,
   and terraform's work can be lost.
4. **tfui does not repeat an interrupt that the terminal sent** (see the table).
5. **A run that was cut short is not a success.** If tfui is ended during a run, it exits with a code of its own, such as
   130 after `Ctrl+C` ([all codes](../reference/cli-io-contract.md#interrupts)).

| `Ctrl+C` is pressed | Who gets it | Who interrupts terraform |
|---|---|---|
| While tfui's screens are open | tfui, as a key | tfui |
| Without screens, on Linux | tfui alone: it starts terraform apart from the terminal | tfui |
| Without screens, on macOS | tfui and terraform | The terminal; tfui only waits |

Not in the code everywhere yet ([#269](https://github.com/lmarqs/terraform-ui/issues/269)): Console, which evaluates
expressions with `terraform console`, is killed after 10 seconds.

## Why

- **A second interrupt loses work** (rules 1 and 4). We interrupted an apply while it created an object. After one
  interrupt, the state had the object. After two, it did not, so the next apply would create a second one.
- **A kill also leaves the state locked** (rule 2). With a remote state, every plan fails until someone removes
  the lock.
- **A cancelled plan once looked like a good one** (rules 2 and 5). Terraform was killed, and tfui printed
  `Plan: 0 to add, 0 to change, 0 to destroy.` and exited 0.

## What it costs

- The wait lasts as long as terraform's current operation, possibly minutes. An endless evaluation in Console holds
  tfui until rule 3 applies.
- On macOS, tfui cannot tell whether a cancel also reached terraform, so it sends nothing. If a CI job signals only tfui,
  terraform runs to its end.

## What we rejected

- **A time limit on the wait.** It kills a terraform that stops slowly but well.
- **Killing commands that only read.** Console holds the state lock, and a kill leaves it behind.
- **Exiting with terraform's code.** That is 1, the same as for a failure.
