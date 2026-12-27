// Tests for the release notes generator options in .releaserc.cjs.
// Run with: mise run test:release
const assert = require("node:assert/strict");
const path = require("node:path");
const test = require("node:test");

const root = path.join(__dirname, "..", "..");

async function generate(message) {
  const { plugins } = require("../../.releaserc.cjs");
  const name = "@semantic-release/release-notes-generator";
  const plugin = plugins.find((entry) => [entry].flat()[0] === name);
  const { generateNotes } = await import(name);
  return generateNotes([plugin].flat()[1] ?? {}, {
    cwd: root,
    commits: [{ hash: "0123456789abcdef", message }],
    lastRelease: { gitTag: "v1.0.0" },
    nextRelease: { gitTag: "v2.0.0", version: "2.0.0" },
    options: { repositoryUrl: "https://github.com/lmarqs/terraform-ui.git" },
  });
}

const breaking = "run `rm \"$HOME/x\"`, it's $(id) \\1.";

test("drops commit trailers from a breaking change", async () => {
  const notes = await generate([
    "feat!: reject the old option",
    "",
    `BREAKING CHANGE: ${breaking}`,
    "",
    "Co-Authored-By: A <a@example.com>",
    "co-authored-by: B <b@example.com>",
    "Signed-off-by: C <c@example.com>",
    "Claude-Session: https://example.com/s",
  ].join("\n"));

  assert.ok(notes.includes(breaking), notes);
  assert.doesNotMatch(notes, /-by:/i);
  assert.doesNotMatch(notes, /claude-session/i);
  assert.doesNotMatch(notes, /example\.com/);
});

test("keeps the text around a trailer", async () => {
  const notes = await generate([
    "feat!: reject the old option",
    "",
    "BREAKING CHANGE: first line.",
    "Co-Authored-By: A <a@example.com>",
    "",
    "Second paragraph: still text.",
  ].join("\n"));

  assert.ok(notes.includes("first line."), notes);
  assert.ok(notes.includes("Second paragraph: still text."), notes);
  assert.doesNotMatch(notes, /Co-Authored-By/i);
});
