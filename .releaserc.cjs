const trailer = /^(?:[a-z]+(?:-[a-z]+)*-by|claude-session|change-id): /i;

// The parser takes the trailers that follow a BREAKING CHANGE footer as part of its text.
function dropTrailers(context) {
  for (const note of context.noteGroups.flatMap((group) => group.notes)) {
    note.text = note.text.split("\n").filter((line) => !trailer.test(line)).join("\n").trim();
  }
  return context;
}

module.exports = {
  "branches": ["main"],
  "plugins": [
    "@semantic-release/commit-analyzer",
    ["@semantic-release/release-notes-generator", {
      "writerOpts": { "finalizeContext": dropTrailers }
    }],
    "@semantic-release/changelog",
    ["@semantic-release/exec", {
      "prepareCmd": "mise run release:prepare ${nextRelease.version}",
      "publishCmd": "mise run release:publish",
      // release.yaml publishes the Docker image and the site only when this wrote a version.
      "successCmd": "echo version=${nextRelease.version} >> \"$GITHUB_OUTPUT\""
    }],
    ["@semantic-release/git", {
      "assets": ["CHANGELOG.md", "VERSION"],
      "message": "chore(release): v${nextRelease.version} [skip ci]"
    }]
  ]
};
