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

1. **tfui interrupts terraform once**, when the user presses `Ctrl+C` or quits tfui, or a CI job is cancelled. Rule 4 is
   the exception. This holds for every terraform command, also one that only reads.
2. **Before tfui exits, it waits until terraform has ended**, with no time limit.
3. **Another `Ctrl+C` or CI cancel during that wait makes tfui exit at once.** Terraform's work can then be lost.
4. **If the terminal interrupts terraform, tfui does not.** On macOS, tfui assumes this for a cancelled CI job too.
5. **A run that was cut short is not a success.** If tfui exits during a run, its code is its own, such as 130 after
   `Ctrl+C` ([all codes](../reference/cli-io-contract.md#interrupts)).

| Where `Ctrl+C` is pressed | What tfui does | Who interrupts terraform |
|---|---|---|
| The log of a running plan, apply or init | Stays open; a second press asks whether to quit | tfui |
| Any other screen | Waits, then exits | tfui |
| No screens (`-ci`, a CI job), on Linux | Waits, then exits | tfui: the terminal does not reach terraform |
| No screens, on macOS | Waits, then exits | The terminal |

Not in the code everywhere yet ([#269](https://github.com/lmarqs/terraform-ui/issues/269)): tfui kills some commands, such as
`terraform console` after 10 seconds.

## Why

- **A second interrupt loses work** (rules 1 and 4). We interrupted an apply that was creating an object. After one
  interrupt, the state had the object. After two, it did not, and the next apply would create a second one.
- **A kill also leaves the state locked** (rule 2). With a remote state, every plan fails until someone removes
  the lock.
- **A cancelled plan once looked like a good one** (rules 2 and 5). Terraform was killed, and tfui printed
  `Plan: 0 to add, 0 to change, 0 to destroy.` and exited 0.

## What it costs

- The wait can take minutes. An endless `terraform console` evaluation holds tfui until rule 3 applies.
- On macOS, terraform runs to its end if a cancelled CI job signals only tfui (rule 4).

## What we rejected

- **A time limit on the wait.** It kills a terraform that stops slowly.
- **Killing commands that only read.** `terraform console` holds the state lock, and a kill leaves it behind.
- **Exiting with terraform's code.** That is 1, the same as for a failure.
