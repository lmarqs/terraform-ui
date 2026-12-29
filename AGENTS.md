# terraform-ui (tfui)

A k9s-style Terraform TUI and headless CLI: one Go binary, every feature a plugin. See [README](README.md).

Stack: Go 1.25 with BubbleTea, Lipgloss and Cobra (`go.mod`); golangci-lint 2.12, goreleaser 2.15 and terraform
1.14 (`mise.toml`).

## Quick reference

- Install or add a dependency: `mise install && mise run setup`; `go get <module>@<version>`
- Run: `mise run dev` (accepts `--project`, `--plan`, `--state`)
- Build: `mise run check:build` to compile; `mise run build` for the cross-platform binaries (goreleaser)
- Test one file: `mise run test:unit ./<package>/...` (Go tests run per package)
- Lint or format one file: `mise run fmt <file.go>`; lint runs repo-wide, `mise run check:lint`
- Generate code, local services: none
<!-- cook:begin io.github.lmarqs.cookbook:git#worktrees/worktrees -->
<!-- io.github.lmarqs.cookbook:git#worktrees --instructions=AGENTS.md -->
- Worktrees: branch `<branch>` is checked out at `.worktrees/<branch>`; `.worktrees/README.md` says how to
  create one ready to run and remove it.
<!-- cook:end io.github.lmarqs.cookbook:git#worktrees/worktrees -->
- Quick check, seconds on what changed: `mise run check:build && mise run test:unit ./<package>/...`
- Done check, which must pass before a change is done: `mise run check:lint && mise run test:unit && mise run check:build && mise run test:demo`,
  about 50 seconds; for UI changes also `mise run build && mise run test:macro`.
- Other tasks: `mise tasks`.

## Boundaries

**Always**

- Run the Quick check before moving on; a change is done when the Done check passes.
- Report each check's result, or that it did not run.
- Update this file in the change that alters a command, path or rule it names.
- Keep this file under 800 words; past 1,200, move a section into a skill or memory file before adding. All
  `AGENTS.md` files together stay under 16 KiB.
- Write the failing test first, via the `test-writer` agent, before implementation code.
- Coordinating agents own delivery review and routine follow-up fixes. Before delegating or accepting a
  worker's result, follow [Coordinating agents](docs/development/index.md#coordinating-agents). Proceed within
  existing authorization.

**Never**

- Commit secrets or credentials, or put personal data in logs, fixtures or commits.
- Edit generated files by hand: `CHANGELOG.md` and `VERSION`, which semantic-release writes.
- Make a check pass by weakening it: skipping a test, suppressing a warning, loosening an assertion.

**Stop and ask** before an unapproved change spanning 3+ files or adding a new abstraction (share a brief plan first), and when
a check fails again after a fix, a command is refused, or a decision is left open.

## Where things go

- New code: `cmd/tfui/` CLI wiring, `pkg/sdk/` the public SDK, `internal/` app internals, `plugins/<id>/` each
  feature. `docs/development/architecture.md` has the design and the import rules, which `.golangci.yaml` enforces.
- Tests: `_test.go` beside the code, table-driven; a plugin test builds its deps with `sdktest.NewDeps(svc)` and
  calls `Init()`, as `plugins/version/version_test.go` does; integration tests in `tests/integration/`.
- Settings: `tfui.hcl` per project ([configuration](docs/guides/configuration.md)).
- Decisions: `docs/decisions/`; the glossary is `CONTEXT.md`.
- Other documentation: [docs/README.md](docs/README.md) says what goes into the docs and on which page. The docs change
  before the code, in a pull request of their own; an implementation leaves them alone.
- A procedure an agent repeats: a skill in `.agents/skills/`.
- A trap in one area: `.agents/memory/`, listed under Deep dive.

## Rules

- A behavior change ships with a test; a bug fix with one that failed before the fix.
- Comments record only reasons the code cannot show.
- Change only what the task needs, matching the surrounding code.
- Plugins import only `pkg/sdk`; `internal/` belongs to the app.
- Production code treats no symlinks: use the path as given, let the error surface.
- Before you change or review code, read
  [tfui is a thin interface over terraform](docs/decisions/thin-interface-over-terraform.md). When the code and its
  rules disagree, suspect the code. The `tfui-conventions` skill lists what speculative code looks like.
- Commits: conventional commits (`feat:`, `fix:`, `test:`, `ci:`, `refactor:`, `docs:`, `chore:`); break large
  changes into reviewable chunks; planned work and reported bugs are GitHub issues
  (`docs/development/index.md`).
- Deploy: a push to `main` runs semantic-release, which tags, writes `CHANGELOG.md` and runs goreleaser.

## Gotchas

- "Context" is only the umbrella of Project + Chdir + Workspace; code says "chdir" for the member directory, never
  "scope" (`CONTEXT.md`), and `ContextChangedEvent` covers chdir, workspace and pin changes (`pkg/sdk/events.go`).
- Terraform ignores `-target` on a saved plan file and applies the whole plan: after a review, targets
  go on plan, never on apply ([why](docs/decisions/apply-runs-the-reviewed-plan.md)).
- CI runs `mise run test:coverage` at a 100% threshold: an untested branch outside `cmd/` and
  `internal/terraform/exec` turns it red.

## Deep dive (read on demand)

The `tfui-conventions` and `tfui-ci` skills hold the conventions and the CI pipeline; `tfui-architecture`,
`tfui-tui-ux` and `tfui-cli-ux` say which page to open for which change. Beyond them:

- Choosing what to test, and at which level: `docs/development/testing.md`
- Filing or labelling an issue: `docs/development/index.md`, Issues and labels
- A feature's behavior: its page in `docs/plugins/`
- Demo fixtures, tapes or GIFs: `demo/README.md`
