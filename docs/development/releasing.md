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
| Failed before publishing | No public GitHub release; the version may be tagged and a draft release may remain | Skipped | Red | Read the log, fix the cause and delete the draft. If `main` has no `chore(release)` commit for the version, rerun the job. Otherwise [check the tag](#a-release-commit-without-a-release) |
| Failed at the cask | GitHub release | Published | Red | [Redo the cask update](#redo-the-cask-update) |
| All well | GitHub release and cask | Published | Green | Nothing |

The image and the docs do not depend on the cask. A failed Docker step also turns the job red, and the docs are still
deployed.

When GoReleaser fails, the job asks GitHub whether the release is out. When GitHub cannot answer, the job counts the
release as unpublished and skips the image and the docs. It also skips them, and ends red, when it cannot pass the
version on to its later steps; the log says so. If the release turns out to be published:

- Deploy the docs with `gh workflow run pages.yaml --ref main`.
- The cask may be stale. No artifact was kept, so [redo it from the checksums](#without-the-artifact).
- The job does not rebuild the demo image for that version.

## A release commit without a release

The `chore(release)` commit reaches `main` before the tag does, so the commit does not prove that the tag exists.
Check the remote:

```bash
git ls-remote --tags origin v<version>
```

- It prints the tag: the version is used up. The next `fix:` or `feat:` commit on `main` releases a newer one.
- It prints nothing: the tag was not pushed. The next push to `main` releases the pending commits, and may use the same
  version again.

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

### Without the artifact

The artifact is gone when it has expired, and was never kept when the job counted the release as unpublished. Follow
steps 1 and 2, then:

1. Create the branch with the `git switch` command of step 3.
2. In `Casks/tfui.rb`, set `version` and the four `sha256` values. Take each value from
   `terraform-ui_<version>_checksums.txt` on the GitHub release, on the line of the archive that the `url` below it
   names.
3. Commit with the `git commit` command of step 3, and continue with step 4.
