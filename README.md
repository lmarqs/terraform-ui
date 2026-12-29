# terraform-ui

terraform-ui (`tfui`) is a k9s-style terminal UI for Terraform, OpenTofu and Terragrunt. Review a plan with a risk level
on each change, apply all of it or only what you pinned, and browse and edit the state, all from the keyboard.

![tfui home screen, then a plan review with risk badges and an apply confirmation](docs/assets/demo/hero.gif)

tfui runs the `terraform` you have, with your credentials and configuration, and shows what it returns. Opening tfui or
running a plan changes no infrastructure; an apply does.

## Install

tfui is one binary for Linux and macOS, on amd64 and arm64.

```bash
# Homebrew; version 7 and later ask you to trust a third-party cask
brew tap lmarqs/terraform-ui https://github.com/lmarqs/terraform-ui
brew trust --cask lmarqs/terraform-ui/tfui
brew install --cask tfui

# mise
mise use github:lmarqs/terraform-ui

# Go 1.25 or newer
go install github.com/lmarqs/terraform-ui/cmd/tfui@latest
```

Or download the archive for your system from the [releases](https://github.com/lmarqs/terraform-ui/releases) and put
`tfui` on your `PATH`.

## First run

In a directory where `terraform init` has run:

```bash
tfui
```

Press `p` to plan, `Enter` to read a change, `Esc` to go back and `q` to quit.
[Getting started](docs/guides/getting-started.md) goes on from here. For OpenTofu or Terragrunt, start with
`tfui -terraform-bin tofu` or `tfui -terraform-bin terragrunt`.

## Main screens

| Key | Screen | What you do there |
|-----|--------|-------------------|
| `p` | [Plan](docs/plugins/plan.md) | Read the changes as a list or a tree of modules, pin some, replan with only those, and apply |
| `R` | [Risk Analysis](docs/plugins/risk.md) | See the changes from critical to low, with the reason for each level |
| `B` | [Blast Radius](docs/plugins/blastradius.md) | See which modules the plan hits hardest |
| `P` | [Phantom Changes](docs/plugins/phantom.md) | Find updates that differ only in list order, or in null against absent fields |
| `s` | [State](docs/plugins/state.md) | Search and inspect resources; remove, move, import, taint or untaint them |
| `w` | [Workspaces](docs/plugins/workspace.md) | Switch, create and delete workspaces |

[All features](https://lmarqs.github.io/terraform-ui/features/) lists the other screens.

## In scripts, CI and coding agents

With `-ci`, or when a coding agent runs it, a command such as `tfui plan` prints its result and opens no screen:

```bash
tfui plan -ci   # one line per change, a summary and the risk level
```

The [CLI reference](docs/reference/cli-reference.md) has the commands and flags, the
[I/O contract](docs/reference/cli-io-contract.md) the output and exit codes, and
[AI coding agents](docs/features/ai-agents.md) what to tell your agent.

## Read more

- [Configuration](docs/guides/configuration.md): several root modules, var-files and the other settings of `tfui.hcl`
- [Keys](docs/reference/keys.md): the keys that work in every view
- [Comparison](docs/features/comparison.md) with TFTUI, Terraprism and SayYoungMan/tfui, another project whose command is
  also `tfui`
- [Contributing](docs/development/index.md): from a clone to a pull request, and the roadmap

## License

[MIT](LICENSE)
