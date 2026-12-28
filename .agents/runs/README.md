# Runs

Written by io.github.lmarqs.cookbook:agents#connect from .agents/permission/policy.yaml; cook it again to update it.
Start a run with its command below, from the repository root: the paths in it are relative to that root. Further arguments, such as `--model <model>`, go at its end.

A command with `--permission-mode` needs Claude Code 2.1.302 or later.

Codex reads `.codex/`, the base run's rules and settings included, only in a project the person trusts. `--sandbox` or `-s` at the end of a command replaces the sandbox the run sets. The commands were tested with codex-cli 0.171.0.

- attended (base): approvals and contain are left to each person.
  - Claude: `claude`
  - Codex: `codex`
  - Codex does not enforce these Claude rules: deny `Bash(git push origin main --force*)`, `Bash(git push origin main -f*)`, `Bash(git push origin HEAD:main --force*)`, `Bash(git push origin HEAD:main -f*)`, `Bash(mise * ::: *)`.
