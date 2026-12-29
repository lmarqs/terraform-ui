---
name: tfui-ci
description: "tfui CI/CD: what each workflow runs, where the release steps live, and how to add a CI check. Use before editing .github/, .goreleaser.yaml, .releaserc.cjs, mise.toml or .mise/tasks/."
---

# CI/CD pipeline

`.github/workflows/main.yaml` runs on a pull request and on a push to `main`. It calls, in order:

| Workflow | Runs |
|----------|------|
| `build.yaml` | Lint, unit and release tests, coverage; then the binaries on Linux and macOS |
| `test.yaml` | Macro tapes on the built Linux binary, integration tests, demo tests |
| `release.yaml` | semantic-release, which calls goreleaser; only on a push |

`pages.yaml` deploys the docs site.

## Release

`docs/development/releasing.md` has the outcomes and the repairs. `.releaserc.cjs` calls `mise run release:prepare`, then
`mise run release:publish`. After you change any of these, run `mise run test:release`.

Keep the changelog step of `.goreleaser.yaml` enabled: without it goreleaser ignores the release notes it is given.

## Add a check

1. Write the task as an executable file, `.mise/tasks/<namespace>/<name>`, with a `#MISE description`. It does one thing
   and runs on its own. `mise tasks` shows the namespaces.
2. Call it from the workflow above that fits, as `mise run <namespace>:<name>`. The workflow decides the order.
3. Run the task locally. The check is added when it passes there and fails on the mistake it is for.
