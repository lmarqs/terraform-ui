---
layout: default
title: Macro Language
seo:
  description: "Script and test the tfui terminal UI with tape files: commands to press keys, wait, assert content and capture screenshots, replayed headlessly."
description: "Specifies the tape language macros are written in, and how to record and replay them."
audience: "Contributors writing macro tapes or tests"
---

# Macro Language

A tape is a text file of one command per line (`key`, `wait`, `assert`, `screenshot`, `resize`, `sleep`, `emit`). `tfui -macro ./file.tape` replays it headlessly against pre-loaded or empty data and prints the terraform commands the session would run. Tapes verify a view after a change, assert rendered content in CI, and capture screenshots for demos.

## Invocation

No TTY is required: macro mode drives the BubbleTea model directly.

```bash
# Run tape against a plan file
tfui -plan ./plan.json -macro ./scripts/verify-plan.tape

# Run tape against state
tfui -state ./state.json -macro ./scripts/check-state.tape

# Both plan and state
tfui -plan ./plan.json -state ./state.json -macro ./scripts/full-check.tape

# Without pre-loaded data (for project-level flows like chdir selection)
tfui -project ./my-infra -macro ./scripts/test-chdir.tape

# Tape from stdin (one line, no trailing newline, semicolons between commands)
printf 'wait ready; key p; assert view aws_instance' | tfui -plan ./plan.json -macro -

# CI pipeline
terraform show -json tfplan.out | tfui -plan - -macro ./tests/verify-plan.tape
```

When `-plan`/`-state` are provided, the app renders pre-loaded data. Without them, reads return empty data and, in a project with several members, the app starts at the chdir picker (for testing project-level flows like chdir selection). In both cases, terraform never runs.

## Recording (`-record`)

The `-record <dir>` flag captures rendered frames during macro playback (or interactive use). It is orthogonal to `-macro`:

```bash
# Record macro playback as frames (for GIF generation)
tfui -plan ./plan.json -macro ./demo.tape -record ./recording/

# Record an interactive session (generates tape + frames)
tfui -plan ./plan.json -record ./my-session/
```

Output directory structure:
```
recording/
├── manifest.json       # Frame timing + terminal dimensions
├── recording.tape      # Reconstructed tape (interactive mode only)
├── session.log         # Debug log (JSON lines)
├── frame_0001.txt      # Rendered frames: at the start and after each macro command,
│                       # or at each update of an interactive session
├── frame_0002.txt
└── ...
```

Replay the generated `recording.tape` with `tfui -macro ./recording/recording.tape`.

The tape holds text that you paste into a prompt or a filter as one `key` for each character. It leaves out a paste
anywhere else, which does nothing in the session either.

The tape also leaves out these keys, pressed while terraform runs:

- A key that tfui refuses at once, such as, on Home, `q` or the key of another view. The `Enter` of a refused `:` command
  is written as `key esc`, which closes the command line.
- `Esc` on a view that runs terraform, where it [does nothing](keys.md#leave-a-view-while-it-works).
- A key that only closed, opened, scrolled or cancelled from the log of the running command.

It never holds `Ctrl+u`, `Ctrl+p`, `Ctrl+h` or `Delete`, which the tape language has no name for.

tfui refuses some requests only after it has taken the key, and that key is in the tape. This holds for `Space`,
which pins, in State while a removal or a move runs. In the replay nothing refuses it: a resource that the session did
not pin is then pinned, which changes the targets of the commands that follow.

**A replay can differ from the session when you pressed keys while terraform ran, up to running a command again.** A
replay ends each command before the next key, so a key in the tape acts on the result instead of on the running view.
For example, run Init, go Home, open Init again while it runs, and press `Enter` on its result: the replay opens a new
form, and `Enter` adds a second `terraform init` to the printed commands. A command that you cancelled counts as
completed in the replay.

Before you reuse the tape of such a session, replay it without a pipe to `sh` and check the commands that it prints
([Command Output](#command-output-stdout)).

A recording holds what the screen showed, including a sensitive value that you revealed with `x`. It also holds what you
type: the frames show it, and `recording.tape` lists the keys. Do not share a recording of a session where you typed a
secret. `session.log` leaves out the keys of any text input: Console, prompts, filters and the `:` command line.
tfui makes the frames, `manifest.json` and `recording.tape` readable only by you (0600), also when it overwrites them.
It creates missing directories with mode 0700; an existing directory keeps its mode.

Frames can be stitched into GIFs using `demo/stitch.sh` (converts to asciicast, renders via `agg` or `vhs`).

## Command Output (stdout)

Every terraform operation triggered during macro playback, plan runs included, is recorded and printed to stdout after the macro completes. This enables piping macros into a shell:

```bash
# Generate and execute terraform commands via macro
tfui -plan ./plan.json -state ./state.json -macro ./apply.tape | sh

# Use tofu instead of terraform
tfui -plan ./plan.json -state ./state.json -macro ./apply.tape -terraform-bin tofu | sh

# Preview what would run
tfui -plan ./plan.json -state ./state.json -macro ./taint.tape
# stdout:
# terraform -chdir=/work/project taint aws_instance.web
```

Every recorded command carries `-chdir=<dir>` right after the binary, where `<dir>` is the directory terraform
runs in: the `-chdir` member, else the [`basedir`](cli-reference.md#global-flags), else the `-project` directory.

## Safety

Macro mode never runs the terraform binary. Plan, apply, state rm, taint, import and the other operations are recorded and printed to stdout; the user chooses whether to execute them by piping to `sh`.

A recorded apply is of the plan that the recorded `terraform plan` makes, not of the one loaded with `-plan`. With a loaded plan, `tfui plan` therefore [refuses to record `-refresh` and `-replace`](cli-reference.md#tfui-plan).

What a view reads (the plan, the list of resources, their details) comes from the `-plan`/`-state` data; without it the view is empty, and the workspace reads as `default`. A command without a view, such as [`tfui state list`](cli-reference.md#tfui-state), reads nothing: its terraform command is printed. So the commands that `-macro` and `-dry-run` record carry the settings that `tfui.hcl` gives `default`, whichever workspace is selected, and terraform runs them in the selected one when you pipe them to `sh`.

They also carry the values of `-var` and of the `var` blocks in `tfui.hcl`, so the printed commands, and a file you save them to, hold them in plain text. Terraform also writes its command line to its own log when `TF_LOG` is set. Set a secret in the environment as `TF_VAR_<name>` instead. Terraform before 1.10 and OpenTofu before 1.11 refuse variables with a saved plan: there, remove `-var` and `-var-file` from the recorded `apply` of a plan file.

## Tape Format

One command per line. Empty lines and lines starting with `#` are ignored.

```tape
# This is a comment

key p
wait ready
assert view aws_instance
screenshot /tmp/plan-view.txt
```

A comment takes a whole line: text after a command is read as its arguments.

A tape given on stdin as a single line, with no trailing newline, may separate commands with semicolons:

```bash
printf 'key p; wait ready; assert view aws_instance' | tfui -plan ./plan.json -macro -
```

## Commands

### `key <key>`

Send a key event to the TUI.

```tape
key p
key enter
key space
key ctrl+t
key /
```

**Supported special keys:** `enter`, `esc`, `tab`, `backspace`, `up`, `down`, `left`, `right`, `pgup`, `pgdown`, `home`, `end`, `space`, `ctrl+c`, `ctrl+r`, `ctrl+w`, `ctrl+t`, `ctrl+s`

**Single characters:** any single printable character (`a`–`z`, `0`–`9`, punctuation)

### `wait ready`

Block until the rendered view is non-empty and contains no `Loading`. Times out after 5 seconds, like every `wait`.

```tape
key p
wait ready
```

### `wait view <substring>`

Block until the rendered view contains the specified substring.

```tape
key p
wait view to add
```

The substring is everything after `view `, with runs of spaces collapsed to one: `wait view 1 to add` matches "Plan: 1 to add".

### `assert view <substring>`

Immediately check that the rendered view contains the substring. Fails the macro if not found.

```tape
key p
wait ready
assert view aws_instance
```

### `screenshot <path>`

Write the current rendered view to a file, styling included as the terminal's color profile renders it: raw ANSI escape codes on a color terminal, plain text otherwise. The file is readable only by you (0600), also when it already existed.

```tape
screenshot /tmp/plan-output.txt
screenshot ./golden/state-view.txt
```

### `resize <width> <height>`

Change the terminal dimensions for rendering.

```tape
resize 120 40
```

The default size is 80x24.

### `sleep <duration>`

Pause execution. Use sparingly — primarily for demos and recordings.

```tape
sleep 500ms
sleep 2s
```

Accepts Go duration format: `100ms`, `1s`, `1m30s`.

### `emit <event>`

Inject an app event, as if it came from the event bus: `stale` (plan invalidated), `refreshed` (state refreshed), `lock <who>` (state lock detected) or `lock-clear` (lock cleared).

```tape
emit lock deploy-bot
emit lock-clear
```

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | All assertions passed |
| 1 | Assertion failure, or a screenshot that cannot be written |
| 2 | Syntax error in tape |
| 3 | Timeout waiting for condition |

## Examples

### Apply all planned changes

```tape
wait ready
key p
wait view aws_instance.web
key a
wait view Are you sure
key y
```

```bash
# Outputs: terraform plan -out=<tmp>.tfplan, then terraform apply <tmp>.tfplan
tfui -plan ./plan.json -state ./state.json -macro ./apply.tape | sh
```

### Apply targeted (pinned resource)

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

```bash
# Outputs: the plan run on entry, terraform plan -out=<tmp>.tfplan -target=aws_instance.web,
# then terraform apply <tmp>.tfplan (targets go on plan, never on apply)
tfui -plan ./plan.json -state ./state.json -macro ./apply-targeted.tape | sh
```

### Taint a resource

```tape
wait ready
key s
wait view aws_instance.web
key t
wait view Taint
key y
```

```bash
# Outputs: terraform taint aws_instance.web
```

### Delete from state

```tape
wait ready
key s
wait view aws_instance.web
key d
wait view Remove
key y
```

```bash
# Outputs: terraform state rm aws_instance.web
```

### CI visual regression

```bash
#!/bin/bash
terraform show -json tfplan.out > plan.json
tfui -plan ./plan.json -macro ./tests/macros/verify-plan.tape
```

### CI apply via macro

```bash
#!/bin/bash
terraform show -json tfplan.out > plan.json
terraform state pull > state.json
tfui -plan ./plan.json -state ./state.json -macro ./deploy.tape | sh
```

## Programmatic Driver (Go API)

For Go test files, use the driver directly instead of tape:

```go
import "github.com/lmarqs/terraform-ui/internal/macro"

func TestPlanView(t *testing.T) {
    app := newApp(t) // any tea.Model, typically a ui.App over a test service
    d := macro.NewDriver(app, 80, 24)
    d.Init()

    d.SendKey("p")
    err := d.WaitUntil(func(v string) bool {
        return strings.Contains(v, "create")
    }, 5*time.Second)
    if err != nil {
        t.Fatal(err)
    }

    if !d.ViewContains("aws_instance") {
        t.Error("expected aws_instance in view")
    }
}
```

## Limitations

- No loops, conditionals, or variables (use Go tests for complex logic)
- Every `wait` times out after 5 seconds
