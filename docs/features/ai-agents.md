---
layout: default
title: Terraform for AI Coding Agents
seo:
  description: Run terraform through AI coding agents. Automatic headless mode, plan output in a fraction of the tokens, terraform's own errors and meaningful exit codes.
description: "Shows what a coding agent gets when it runs tfui, and what to write in its instructions."
audience: "Users who let a coding agent work with terraform"
---

# tfui for AI coding agents

When a coding agent runs a command such as `tfui plan`, no screen opens. The agent gets a few lines instead of
terraform's full output:

```console
$ tfui plan
+ local_file.f00
+ local_file.f01

Plan: 2 to add, 0 to change, 0 to destroy.
Risk: low
```

You set nothing up: tfui recognizes the agent by the `CLAUDECODE` or `AI_AGENT` variable in its environment. For an agent
that sets neither, add `-ci`. [Mode resolution](../reference/cli-io-contract.md#mode-resolution) has every case.

## How much shorter the output is

{% assign ba = site.data.before_after -%}
Measured on the landing page's demo plan ({{ ba.changes }} changes: {{ ba.add }} to add, {{ ba.change }} to change, {{ ba.destroy }} to destroy; Terraform v1.14.9, identical configuration for both commands). Tokens are the input tokens Claude ({{ ba.token_model }}) counts for each output.

| Command | Tokens | Lines | Bytes |
|---|---|---|---|
| `terraform plan -no-color` | {{ ba.before_tokens }} | {{ ba.before_lines }} | {{ ba.before_bytes }} |
| `tfui plan` (headless) | {{ ba.agent_tokens }} | {{ ba.agent_lines }} | {{ ba.agent_bytes }} |

**{{ ba.before_tokens | divided_by: ba.agent_tokens }}× fewer tokens, {{ ba.before_lines | divided_by: ba.agent_lines }}× fewer lines**.
In a clone of tfui, `mise run demo:before-after` regenerates these numbers.

## Tell your agent to use it

Add this to the `CLAUDE.md` or `AGENTS.md` of your project:

```markdown
## Terraform

To read or review, use `tfui` instead of `terraform`:

- `tfui plan`: one line per changed resource or output, terraform's counts and the risk level. `+` create, `~` update,
  `-` delete, `-/+` replace, `.` forget, `~.` move, `+.` import. With `-detailed-exitcode` it exits 2 when there are changes. `(phantom)` marks an
  update that differs only in null against absent fields.
- `tfui plan -refresh-only`: what changed outside terraform, in the same form.
- `tfui plan -destroy`: what a destroy would remove.
- `tfui plan -json`: terraform's own plan document, with every attribute and output value, **sensitive values
  included**.
- `tfui validate`: errors and warnings with file and line. Exits 1 when the configuration is invalid.
- `tfui state`: the resource addresses, one per line.
- `tfui output`: `name = value` for each output.

When a command fails, it exits 1 and terraform's error is on stderr.
```

The [I/O contract](../reference/cli-io-contract.md#full-io-table) has the output and exit codes of every command.

## Commands that change something

Nobody is asked first when an agent runs `tfui taint`, `tfui import` or `tfui state rm`: they change the state at once.
`tfui apply` applies only with `-auto-approve` or a plan file. If your agent may only read, say so in
its instructions.
