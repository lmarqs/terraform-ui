---
layout: default
title: tfui is a thin interface over terraform
seo:
  description: Why tfui builds, runs and shows terraform commands, and leaves every refusal to terraform
description: "Records why tfui passes everything on to terraform and shows its answer, and which rules follow from that."
audience: "Anyone, person or agent, about to change or review tfui's code. Knows terraform; needs no knowledge of the code"
---

# tfui is a thin interface over terraform

tfui is a terminal interface and command line for terraform. It builds the terraform command, runs it and shows the
result. Terraform says whether the command is allowed and what it does.

These rules hold for every change to tfui. When the code and a rule disagree, suspect the code first. The code does not
follow them everywhere yet; [#260](https://github.com/lmarqs/terraform-ui/issues/260) tracks the work.

## What we decided

1. **If `terraform plan` does X, `tfui plan` does X.** A command that terraform has means the same in tfui. A feature of
   tfui's own gets a name that terraform does not use, such as `scaffold` or `risk`.
2. **Pass through, warn when it helps, never block.** Flags, environment variables and odd combinations go to terraform.
   One check is tfui's own: a flag that terraform's command does not have is an error, like a typing mistake.
3. **A macro simulates the user's keys.** A macro is a file of keys that tfui plays without running terraform. It prints
   the commands those keys lead to, for the user to read, or to run by piping them to a shell. Whether they give the
   expected result is up to terraform and the author of the macro.
4. **What terraform returns is what tfui shows.** tfui never hides or reinterprets it. Its own analyses, such as how risky
   a change is, add to terraform's answer and change no command.
5. **Code exists for something a user does today.** There is no guard, state, option or test for a case nobody has met.
6. **Flags combine freely.** No flag is valid only when another is absent.

### Who says no

Terraform does, also when tfui could have known the answer.

| Case | What tfui does |
|---|---|
| A flag that terraform's command does not have | Reports the error itself. This is the only check on a flag |
| The value of a flag, or a combination of flags | Passes it to terraform ([#270](https://github.com/lmarqs/terraform-ui/issues/270)) |
| A plan that terraform cannot apply, such as one in JSON | Passes it to terraform and shows the error ([#271](https://github.com/lmarqs/terraform-ui/issues/271)) |
| A second operation while one runs | Runs it. Terraform's own lock decides, and tfui shows the answer ([#272](https://github.com/lmarqs/terraform-ui/issues/272)) |
| A file of tfui's own that it cannot read, such as its configuration `tfui.hcl` | Reports the error itself: there is no command to run yet |
| A confirmation | Asks, and after a yes runs the command |

### Help, do not babysit

Help makes terraform easier to use: before an apply, tfui shows the changes that a filter hides.
Babysitting stops users from doing what they asked, such as refusing to show a value because the session is being
recorded ([#265](https://github.com/lmarqs/terraform-ui/issues/265)).

tfui may have contracts of its own, such as an exit code. It differs from terraform only for a clear win.

### The test for a piece of code

Ask who needs it, to do what, and what terraform does without it. If the answers are "nobody we know" or
"the same, or a clear error", delete the code.

## Why

- **Knowledge carries over.** People who know terraform can use tfui at once, and people who learn tfui learn terraform.
  An early version of tfui had an `init` command that created `tfui.hcl` instead of running `terraform init`; it is now
  `scaffold`.
- **Terraform already checks its input.** A second copy of its rules in tfui can be wrong or out of date, and then it
  refuses something that works.
- **A macro has no result to judge.** Terraform does not run, so tfui could only guess what the commands would do.
- **People approve what they read.** If tfui changed terraform's answer, they would approve something else.
- **Every guard has a price.** Someone tests it, documents it and works around it, even if it never helped.
- **A flag that depends on another is a trap.** We once proposed `-interactive`, which would open a form (a screen to fill
  in the options) before a command runs. With `-ci`, which turns the screens off, it made no sense.

## What it costs

- Some errors come later than tfui could have given them.
- What is surprising in terraform is surprising in tfui too.
- A combination of flags or a macro can be useless, and tfui does not stop it.
- The best name for a feature may be taken by terraform.

## What we rejected

- **An abstraction over terraform**, with concepts that match no terraform command. It would hide which command runs.
- **Checking a command before running it**, to give an earlier error. tfui would hold a copy of terraform's rules.
- **Refusing or queuing a second operation.** During an apply, terraform still answers `state list`, `show` and `output`,
  and rejects a `plan` with a clear error about the state lock. A refusal takes away what works; a queue hides the answer.
- **The `-interactive` flag.** A command opened from a menu shows its form; one started with flags runs with them.
