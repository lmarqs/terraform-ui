---
layout: default
title: Releasing
parent: Development
nav_order: 4
description: "Lists the outcomes of a release run and shows how to redo a failed Homebrew cask update."
audience: "The maintainer after a red release job, who knows Git and the GitHub CLI"
---

# Releasing

A push to `main` runs the release job (`.github/workflows/release.yaml`). When the commits call for a new version,
semantic-release writes `CHANGELOG.md`, commits and tags. GoReleaser then creates the GitHub release with the
binaries, and updates the Homebrew cask in `Casks/tfui.rb`. The job then pushes the demo Docker image and deploys the
docs.

## Outcomes

| Outcome | Published | Demo image and docs | Job | What to do |
|---------|-----------|---------------------|-----|------------|
| No release | Nothing | Skipped | Green | Nothing |
| Failed before publishing | No GitHub release; the version may be tagged | Skipped | Red | Read the log and fix the cause. If the version is not tagged, rerun the job. If it is tagged, the next `fix:` or `feat:` commit on `main` releases a newer version |
| Failed at the cask | GitHub release | Published | Red | [Redo the cask update](#redo-the-cask-update) |
| All well | GitHub release and cask | Published | Green | Nothing |

The image and the docs do not depend on the cask. A failed Docker step also turns the job red, and the docs are still
deployed.

The job asks GitHub whether the release is out. When GitHub cannot answer, the job counts the release as unpublished
and skips the image and the docs. If the release turns out to be published, deploy the docs with
`gh workflow run pages.yaml --ref main`.

## Redo the cask update

Rerunning the job does not help, because the version is already tagged.

The failed job keeps the cask that GoReleaser generated, as an artifact named `cask`. The artifact expires with the
repository's artifact retention, 90 days by default.

1. Fetch `main` and read the version its cask names:

   ```bash
   git fetch origin
   git show origin/main:Casks/tfui.rb | grep '^  version'
   ```

2. Stop if it is the failed version or a newer one.
3. Commit the generated cask on a new branch. `<run-id>` is the number in the URL of the failed run.

   ```bash
   dir=$(mktemp -d)
   gh run download <run-id> --name cask --dir "$dir"
   git switch -c cask-<version> origin/main
   cp "$dir/tfui.rb" Casks/tfui.rb
   git commit -m "chore(brew): update terraform-ui cask to v<version>" Casks/tfui.rb
   ```

4. Push the branch and open a pull request. A `chore:` commit releases no new version.
