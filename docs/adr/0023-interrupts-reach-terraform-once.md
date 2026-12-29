---
layout: default
title: "ADR-0023: Interrupts reach terraform once, and tfui waits for it"
grand_parent: Development
parent: Architecture
nav_order: 0023
seo:
  description: Decision that tfui owns SIGINT/SIGTERM/SIGHUP, interrupts terraform once, waits for it to exit and exits 130/143/129
description: "Records why tfui forwards one interrupt to terraform, waits for terraform with no timeout, and exits 130, 143 or 129."
audience: "Contributors changing signal handling, the exec service or exit codes"
---

# Interrupts reach terraform once, and tfui waits for it

tfui owns SIGINT, SIGTERM and SIGHUP in the TUI and in headless and standalone plugin verb runs; `force-unlock` and the
`workspace` commands, which run terraform without a plugin, end by the signal itself. The first signal interrupts each
running terraform process exactly once and ends the program; tfui then waits, with no timeout, until terraform has
exited, runs plugin cleanup, writes no stdout and exits 130 for SIGINT, 143 for SIGTERM or 129 for SIGHUP. A second
signal, or any signal while tfui waits, ends tfui at once with a stderr note that says whether terraform was stopped,
after plugin cleanup; a SIGHUP is the exception and never forces the exit. Quitting the TUI while terraform runs interrupts it the
same way, prints
`Waiting for terraform to stop… (Ctrl+C again to force)` while tfui waits, and exits 130 as for SIGINT.

Before this decision, bubbletea's own signal handler turned a SIGINT into an ordinary quit. A headless `tfui plan`
interrupted mid-plan exited 0 and printed `Plan: 0 to add, 0 to change, 0 to destroy.`, and terraform disappeared
within a second, though its graceful stop takes as long as its in-flight provider call (16 seconds in the
measurement). On Linux, terraform-exec starts terraform in its own process group with `Pdeathsig: SIGKILL`, so a
terminal's Ctrl+C never reaches terraform and tfui exiting kills it: no graceful stop, no state lock release, no
state write. A plan interrupted gracefully still writes its `-out` file at the end of its stop, after any cleanup
that runs earlier.

The full analysis, with the measurements, requirements and every option weighed, is the decision document on
[issue #100](https://github.com/lmarqs/terraform-ui/issues/100#issuecomment-6880812818).

## Consequences

- A run tracker in the exec service owns every terraform process the session starts. Each exec service call that
  starts terraform registers with it; interrupting cancels the calls' contexts, so terraform-exec sends each process
  one SIGINT. Every `WithDir` copy of the service shares the one tracker. A new exec service method that runs
  terraform must register too.
- A cancel can arrive while terraform-exec starts terraform. terraform-exec (0.25.2 to 0.26.0) then returns without
  waiting for terraform, with an error that panics when formatted. The exec service therefore reaches terraform-exec
  only through one wrapper (`terraformCLI.run`), which holds a cancel back until terraform has started, so that
  terraform is interrupted and waited for like any other. A new exec service method gets this without extra code. Init,
  workspace new and workspace delete, whose flags terraform-exec cannot all pass, start terraform through
  `terraformCLI.runArgs`, which interrupts it once and waits for it too.
- terraform-exec's 60-second kill after an interrupt is turned off (`SetWaitDelay(0)`). If terraform never stops,
  tfui waits until the user forces the exit or a CI job timeout ends it.
- Console is the exception: `terraform console` with piped stdin ignores the interrupt and stops only when its
  evaluation ends, which may be never (`file()` on a FIFO). The exec service interrupts it, kills it after 10 seconds
  and reaps it, so leaving Console or quitting never waits longer for it. Console writes no state, so the kill loses
  only the release of the state lock, which can stay behind in a remote backend until `force-unlock` removes it.
  Where terraform shares tfui's process group, the first signal still cancels Console, to start those 10 seconds.
  Console may then receive a second interrupt, which it ignores like the first; no other command does.
  A forced exit kills Console at once, on every platform: tfui's exit would drop the kill timer, and outside Linux
  nothing else would end Console, which holds the state lock.
- The commands that fetch terraform's raw JSON (`show`, `validate`, `output` and `version` with `-json`) do not go
  through terraform-exec. Cancelling one kills terraform at once. They only read and take no state lock, so there is
  nothing to stop gracefully.
- Except to Console, tfui forwards a first SIGINT or SIGTERM only when terraform runs in its own process group, which
  terraform-exec arranges on Linux only. Elsewhere terraform shares tfui's process group and already receives the terminal's Ctrl+C; forwarding
  it as well would be terraform's second interrupt, which exits it immediately. A CI cancel on macOS that signals
  tfui alone therefore leaves terraform uninterrupted until a second signal, and that forced exit leaves terraform
  running, since only Linux has `Pdeathsig`: terraform can still write its `-out` plan file after cleanup removed it.
  The stderr note then reads `tfui stopped without waiting for terraform, which may still be running`; in every other
  case it reads `terraform was stopped without finishing`.
- A forced exit on Linux lets the kernel SIGKILL terraform, as every exit did before this decision. terraform-exec
  offers no way to send a second interrupt, so terraform's own "exiting immediately" path is not reached.
- A SIGHUP means that the terminal closed or that a supervisor ended the session. By its default action it would end
  tfui alone: on Linux the kernel then kills terraform, and elsewhere terraform runs on and holds the state lock. As
  the first signal it makes tfui interrupt terraform also where terraform shares tfui's process group. A SIGHUP sent
  to tfui alone has not reached terraform, and the interrupt is then terraform's first. A closed terminal sends the
  SIGHUP to the whole group, and terraform has no handler for it: terraform 1.14.9 ended at once, before and after a
  SIGINT alike, and left its state lock file behind. There the interrupt from tfui comes too late to help and does no
  harm; only a process group of its own, as on Linux, lets terraform stop gracefully when the terminal closes. Three
  things set it apart from SIGTERM. Closing one terminal sends more than one, from the shell and from the kernel, and
  the dead terminal can end the TUI before the first is read, so a SIGHUP that arrives while terraform stops, or after
  another signal or a cut-off quit chose the exit code, changes nothing; SIGINT and SIGTERM still force the exit. tfui
  obeys it while an editor holds the terminal, since that terminal is gone. And tfui leaves it ignored when it was
  started so, as `nohup` does.
- 130, 143 and 129 are the POSIX shell's codes for a process ended by SIGINT, SIGTERM and SIGHUP. They join the
  exit codes in the CLI I/O contract and stay distinct from terraform's failure code 1, so a script can tell a cancelled
  run from a failed one.
- Plugin cleanup ([why](../decisions/apply-runs-the-reviewed-plan.md)) runs after terraform has exited, so the plan file an interrupted plan writes is removed.
- Signal handling lives in `cmd/tfui` and the tracker in `internal/terraform/exec`; no plugin changes ([why](../decisions/plugins-as-use-cases.md)).

## Considered Options

### Do nothing

Rejected. An interrupted run is reported as success, and terraform loses its graceful stop.

### Only turn off bubbletea's signal handler

Rejected. Go then dies by the signal, so the exit code is honest, but terraform is still killed and no cleanup runs.

### Each plugin waits for its own terraform call in `Shutdown`

Rejected. The waiting logic spreads over Plan, Apply, State and every other plugin that runs terraform, and a plugin
left out runs untracked.

### Start plan and apply outside terraform-exec

Rejected for its size. Starting terraform directly would let tfui forward a real second SIGINT and reach terraform's
own immediate exit on every platform, at the cost of replacing terraform-exec for the main operations.

### Always forward the first signal

Rejected. On macOS one Ctrl+C would reach terraform twice and force its immediate exit.

### A timeout on the wait

Rejected, except for Console (see Consequences). Any fixed bound, such as terraform-exec's 60 seconds, SIGKILLs a slow
but healthy stop; the second signal is the way out.

### Pass terraform's exit code through after a signal

Rejected. An interrupted terraform exits 1, so a cancel would look like a failure.
