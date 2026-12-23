# Shared agent layout

Every coding agent in this repository reads the same knowledge and the same policy. What differs between two people
or two sessions is what each one selects: the harness, the model, and the approval mode.

## What lives where

Keep shared files in `.agents/` and harness-specific files in `adapters/<harness>/`. The `/.claude/` and
`/.codex/` directories link to the files each harness reads.

| Path | Holds | Decided by |
| --- | --- | --- |
| `/AGENTS.md` | Instructions for every agent, whatever its harness. Each harness reads it natively | The team |
| `skills/` | One directory per skill with its `SKILL.md`. Codex reads it natively; Claude through `/.claude/skills` | The team |
| `hooks/` | Scripts that each harness's hook settings run, by their path from the repository root, and the files they load | The team |
| `memory/` | Durable facts the code and `README.md` do not show, read when `AGENTS.md` points to them; no secrets | The team |
| `agents/` | One Markdown file per subagent. Cook renders each into `adapters/<harness>/agents/`, which `/.claude/agents` and `/.codex/agents` link to | The team |
| `permission/policy.yaml` | What agents may run: `sets` of commands, and `runs` that allow, ask about or deny them; every session loads the `base` run, `attended` | The team |
| `adapters/<harness>/` | Each harness's settings. Cook renders the base run into `permissions.allow`, `ask` and `deny` in `claude/settings.json`, and into `codex/rules/cook.rules` | Cook |
| `adapters/<harness>/`, every other key and file | Settings such as `permissions.disableBypassPermissionsMode`, `hooks`, `env`, Codex's sandbox and approval keys, and `[mcp_servers]`, written in the harness's own format | The team |
| `runs/README.md` | What each run leaves to each person | Cook |
| `bin/launch` | The launcher, which starts a run the policy names: `.agents/bin/launch attended claude` | Cook |
| `/.claude/`, `/.codex/` links | Committed, so a fresh clone, a cloud session or CI reads the setup with no cooking | Cook |
| `/.claude/settings.local.json` | Personal preferences and standing approvals | Each person; Cook never writes it |

After editing `permission/policy.yaml`, cook the adapters again with every harness the team uses, using the version in
`cook.lock`:

```sh
cook io.github.lmarqs.cookbook:agents:<version>#connect --harness=claude --harness=codex
```

`cook help io.github.lmarqs.cookbook:agents:<version>#connect` lists its other parameters, and `cook --help`
Cook's own options.

## Launching

Plain `claude` and `codex` load the settings above, so nobody needs the launcher. Add `--model <model>` to any line.

| Harness | Mode | Command |
| --- | --- | --- |
| Claude | attended | `claude` |
| Claude | unattended | `claude -p --permission-prompts none "<task>"` |
| Codex | attended | `codex` |
| Codex | unattended | `codex exec -c approval_policy=never "<task>"` |

Claude applies the project's allow rules only in a workspace someone has trusted, so start `claude` here once,
interactively, before relying on unattended runs. Codex loads `.codex/rules` only in a trusted project. A worktree of
this clone, inside it or beside it, needs no setup of its own: the layout is committed, both harnesses take its trust
from this checkout, Codex's hook trust included, and Claude reads this checkout's `.claude/settings.local.json` there.
Codex trusts each hook as it was when accepted: after a cook or a pull changes `.codex/hooks.json`, start `codex` here
interactively and accept the hook review again, or Codex skips the changed hooks without a message.

## Personal settings

Each person customizes in their harness's own settings, never in this directory. `.claude/settings.local.json` holds
one person's settings for this project; Claude writes "don't ask again" approvals there. External user settings may
override this behavior.

Claude reads an `AGENTS.md` only while no `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` exists in its
directory or one above; any of them makes it skip that `AGENTS.md`. `.gitignore` keeps them out of commits, so none
reaches the team, but a local one still takes effect for whoever has it. Reading `AGENTS.md` needs Claude Code 2.1.277 or later.

This directory sets what the team shares, not what a person may do. A personal `allow` does not outrank a team `ask`
or `deny`, but anyone can still override the shared setup on their machine: `claude --setting-sources user` skips the
project's settings, the bypass refusal included, and `codex exec --ignore-rules` skips the rules. Enforcing a rule on
everyone takes the organization's managed settings, outside the repository.
