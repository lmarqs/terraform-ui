---
layout: default
title: Releasing
description: "Says what to do after each outcome of a release job, and how to redo a failed Homebrew cask update."
audience: "The maintainer after a red release job, who knows Git and the GitHub CLI"
---

# Releasing

Releases need no action from you: a push to `main` that holds a `feat:` or `fix:` commit publishes one. When the release
job (`.github/workflows/release.yaml`) is red, find out how far it came:

| On GitHub | What to do |
|---|---|
| No published release for the version | Correct the cause, then [see whether to rerun the job](#nothing-was-published) |
| The release is out, `Casks/tfui.rb` on `main` names an older version | [Redo the cask update](#redo-the-cask-update) |
| Release and cask are out | Read the log: a later step failed, such as the demo image |

The job runs these steps in order: semantic-release writes `CHANGELOG.md` and `VERSION`, commits them and pushes the tag;
GoReleaser publishes the GitHub release and then updates the cask; the job builds the demo image and deploys the docs.

The docs are deployed whenever the release is out, unless the log says that the image and the docs were skipped. Then run
`gh workflow run pages.yaml --ref main`.

## Nothing was published

Delete the draft release if there is one. Then see whether the version has a tag:

```bash
git fetch origin
git log --oneline -5 origin/main
git ls-remote --tags origin v<version>
```

| Commit `chore(release): v<version>` on `main` | Tag | What to do |
|---|---|---|
| No | No | Rerun the job |
| Yes | No | Nothing: the next push to `main` releases the pending commits |
| Yes | Yes | The version is used up. The next `feat:` or `fix:` commit releases a newer one |

## Redo the cask update

Rerunning the job does not help, because the version already has a tag. The failed job keeps the new cask for 90 days, as
an artifact named `cask`. `<run-id>` is the number in the URL of the failed run.

```bash
git fetch origin
git switch -c cask-<version> origin/main
dir=$(mktemp -d)
gh run download <run-id> --name cask --dir "$dir"
cp "$dir/tfui.rb" Casks/tfui.rb
git commit -m "chore(brew): update terraform-ui cask to v<version>" Casks/tfui.rb
```

Push the branch and open a pull request. A `chore:` commit releases no new version.

If there is no such artifact, edit `Casks/tfui.rb` instead of copying it: set `version`, and take each of the four
`sha256` values from `terraform-ui_<version>_checksums.txt` on the GitHub release.
