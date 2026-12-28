---
name: tfui-ci
description: "tfui CI/CD: build, test and release workflow stages, semantic-release with goreleaser, version resolution, mise task namespaces and how to add a CI check. Use before editing .github/, .goreleaser.yaml, .releaserc.cjs, mise.toml or .mise/tasks/."
---

# CI/CD Pipeline

## Flow

```
PR / push to main → main.yaml
  ├── build.yaml    lint → unit tests → release tests → coverage → binaries (ubuntu+macos)
  ├── test.yaml     macro tapes (built artifacts) + integration tests + demo stitcher tests
  └── release.yaml  semantic-release → goreleaser (if new version)
```

## Stage Responsibilities

| Stage | File | Produces |
|-------|------|----------|
| Build | `build.yaml` | `dist/` artifact (4 binaries) |
| Test | `test.yaml` | Pass/fail (no artifacts) |
| Release | `release.yaml` | Git tag, CHANGELOG.md, GitHub release |

## semantic-release + goreleaser

In order:
1. semantic-release analyzes the conventional commits, picks the version and generates the notes without commit trailers
2. it writes the notes to `CHANGELOG.md`
3. `mise run release:prepare` saves the version's section to `reports/release-notes.md`, and stops the release when the section is missing
4. it makes the release commit, then the tag
5. `mise run release:publish <version>` runs goreleaser, which builds the binaries, creates the GitHub release with that file as its body, then updates the Homebrew cask
6. the same task writes the version to `$GITHUB_OUTPUT` when the release is published, even if the cask update failed, and exits with goreleaser's status; without the version, `release.yaml` skips the Docker image and the Pages deploy

[Releasing](../../../docs/development/releasing.md) lists the outcomes of a release run and how to redo a failed cask update.

Config:
- `.releaserc.cjs`: the plugins, the trailer filter and the commands of steps 3 and 5
- `.goreleaser.yaml`: leave `changelog.disable` unset, because goreleaser reads `--release-notes` in its changelog step and ignores the file when that step is disabled

`mise run test:release` tests the trailer filter, the section extraction, the publish outcomes and the conditions of the steps after `Release`.

## Versioning

| Context | Source |
|---------|--------|
| CI build | git tag via ldflags |
| `go install @vX.Y.Z` | module metadata (ReadBuildInfo) |
| `go run ./cmd/tfui` (dev) | `"0.0.0-SNAPSHOT"` |
| goreleaser snapshot | git describe |

Resolution in `cmd/tfui/main.go`:
```
ldflags → ReadBuildInfo().Main.Version → "0.0.0-SNAPSHOT"
```

## Mise Task Convention

| Namespace | Purpose |
|-----------|---------|
| `check:*` | Static analysis (no build) |
| `build` | Produce artifacts |
| `test:*` | Verify correctness |
| `docs:*` | Jekyll documentation site |
| `demo:*` | Demo GIF generation and Python lockfile |
| `release` | Publish (CI only) |
| _(top-level)_ | Developer tools |

Rules:
- Each task does ONE thing
- CI orchestrates order, not mise
- All tasks callable standalone
- Task names map directly to workflow calls

## Adding a CI check

1. Create mise task in `mise.toml` under appropriate namespace
2. Call from relevant workflow stage
3. Workflow files stay thin — just `mise run <task>`
