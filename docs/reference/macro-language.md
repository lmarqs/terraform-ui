---
layout: default
title: Macro Language
seo:
  description: "Script and test the tfui terminal UI with tape files: commands to press keys, wait, assert content and capture screenshots, replayed headlessly."
description: "Specifies the tape language macros are written in, and how to record and replay them."
audience: "Contributors writing macro tapes or tests"
---

# Macro Language

A tape is a text file with one command per line, such as `key p`. `tfui -macro ./file.tape` plays it without a terminal and prints the terraform commands that the session would run. It never runs terraform. Tapes test a view, or make a screenshot or a demo.

## Invocation

```bash
# Play a tape over a plan, a state, or both
tfui -plan ./plan.json -state ./state.json -macro ./check.tape

# The plan from stdin
terraform show -json tfplan.out | tfui -plan - -macro ./check.tape

# The tape from stdin: one line without a newline at its end, with semicolons between commands
printf 'wait ready; key p; assert view aws_instance' | tfui -plan ./plan.json -macro -
```

What a view reads comes from `-plan` and `-state`. Without them the views are empty and, in a project with several members, the app starts at the chdir picker. Console evaluates nothing.

## Recording (`-record`)

`-record <dir>` saves what the screen shows, of an interactive session or of a tape:

```bash
# Record a session, which runs terraform as usual
tfui -record ./my-session/

# Replay its keys without running terraform, over a plan and a state from files
tfui -plan ./plan.json -state ./state.json -macro ./my-session/recording.tape

# Save the frames of a tape, such as for a GIF
tfui -plan ./plan.json -macro ./demo.tape -record ./recording/
```

The directory then holds:

| File | Content |
|---|---|
| `recording.tape` | The keys you pressed, in an interactive session only |
| `frame_0001.txt`, … | The screen at the start and after each command of a tape, or at each update of an interactive session |
| `manifest.json` | When each frame came, and the size of the terminal |
| `session.log` | The debug log, as JSON lines |

[`demo/`](https://github.com/lmarqs/terraform-ui/blob/main/demo/README.md) makes GIFs from the frames.

The recorder leaves `Ctrl+u`, `Ctrl+p`, `Ctrl+h` and `Delete` out of the tape. Of a paste, the tape holds the text that a prompt or filter took.

**Do not share a recording of a session where you typed or revealed a secret.** The frames show it, and `recording.tape` lists the keys. `session.log` leaves out the keys of any text input. Only you can read the frames, `manifest.json` and `recording.tape` (0600).

**A replay can differ from the session when you pressed keys while terraform ran, up to running a command again.** A replay ends each command before the next key, so a key in the tape acts on the result instead of on the running view, and a command that you cancelled counts as completed. Before you reuse such a tape, replay it without a pipe to `sh` and check the commands that it prints.

## Command Output (stdout)

After the tape ends, stdout gets every terraform command that it recorded, plan runs included, each with [`-chdir=<dir>`](cli-reference.md#tfui-no-command). Pipe them to a shell to run them:

```bash
tfui -plan ./plan.json -state ./state.json -macro ./taint.tape
# terraform -chdir=/work/project taint aws_instance.web

tfui -plan ./plan.json -state ./state.json -macro ./taint.tape | sh
```

Before you do, for `-macro` and for `-dry-run`:

- **A recorded apply is of the plan that the recorded `terraform plan` makes**, not of the one loaded with `-plan`.
- **The commands hold the values of `-var` and of the `var` blocks in `tfui.hcl` in plain text.** Set a secret in the environment as `TF_VAR_<name>` [instead](cli-reference.md#tfui-plan).
- **The workspace reads as `default`.** The commands carry the settings that `tfui.hcl` gives `default`, but terraform runs them in the workspace that is selected.
- **Terraform before 1.10 and OpenTofu before 1.11 refuse variables with a saved plan.** There, remove `-var` and `-var-file` from the recorded `apply` of a plan file.

## Tape Format

One command per line. Empty lines and lines starting with `#` are ignored. A comment takes a whole line: text after a command is read as its arguments.

```tape
# Plan shows the instance
key p
wait ready
assert view aws_instance
```

## Commands

| Command | What it does |
|---|---|
| `key <key>` | Presses a key |
| `wait ready` | Waits until the view is not empty and shows no `Loading` |
| `wait view <text>` | Waits until the view contains the text |
| `assert view <text>` | Fails the macro if the view does not contain the text now |
| `screenshot <path>` | Writes the view to a file that only you can read (0600), with ANSI escape codes on a color terminal and as plain text otherwise |
| `resize <width> <height>` | Changes the size of the terminal, which is 80x24 at the start |
| `sleep <duration>` | Pauses, such as `500ms`, `2s` or `1m30s`. Meant for demos: a test waits for a view |
| `emit <event>` | Sends an app event: `stale` (plan invalidated), `refreshed` (state refreshed), `lock <who>` (state lock found) or `lock-clear` (lock gone) |

- A `key` is any single printable character, or `enter`, `esc`, `tab`, `backspace`, `up`, `down`, `left`, `right`, `pgup`, `pgdown`, `home`, `end`, `space`, `ctrl+c`, `ctrl+p`, `ctrl+r`, `ctrl+s`, `ctrl+t`, `ctrl+u` or `ctrl+w`.
- Each `wait` gives up after 5 seconds.
- The text of `wait` and `assert` is the rest of the line, with runs of spaces as one: `wait view 1 to add` matches "Plan: 1 to add".

There are no loops, conditions or variables. For those, write a Go test with the `Driver` of `internal/macro`.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | All assertions passed |
| 1 | Assertion failure, or a screenshot that cannot be written |
| 2 | Syntax error in tape |
| 3 | Timeout waiting for condition |

## Example: apply one resource

```tape
wait ready
key p
wait view aws_instance.web
key space
key a
wait view press a or A again
key a
wait view Are you sure
key y
```

This prints the plan of the start, the plan with the pinned resource, and the apply of that second plan:

```text
terraform -chdir=/work/project plan -out=<tmp>/1.tfplan
terraform -chdir=/work/project plan -out=<tmp>/2.tfplan -target=aws_instance.web
terraform -chdir=/work/project apply <tmp>/2.tfplan
```
