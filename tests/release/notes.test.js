const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { PassThrough } = require("node:stream");
const test = require("node:test");

const root = path.join(__dirname, "..", "..");

function optionsOf(name) {
  const { plugins } = require("../../.releaserc.cjs");
  return plugins.find((entry) => entry[0] === name)[1];
}

async function generate(message) {
  const name = "@semantic-release/release-notes-generator";
  const { generateNotes } = await import(name);
  return generateNotes(optionsOf(name), {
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

const sections = {
  "2.0.10": "### Bug Fixes\n\n* ten",
  "2.0.1": "### Bug Fixes\n\n* one",
  "2.0.0": [
    "### BREAKING CHANGES",
    "",
    `* ${breaking} $HOME 'single' "double" C:\\n\\t %s`,
    "",
    "## 2.0.0 migration cutover (2026-12-27)",
    "",
    "Move the option.",
  ].join("\n"),
  "1.0.1": "",
  "0.29.0": "- the first one",
};

const headings = {
  "2.0.10": "## [2.0.10](https://x/compare/v2.0.1...v2.0.10) (2026-01-04)",
  "2.0.1": "## [2.0.1](https://x/compare/v2.0.0...v2.0.1) (2026-01-03)",
  "2.0.0": "# [2.0.0](https://x/compare/v1.0.0...v2.0.0) (2026-01-02)",
  "1.0.1": "## [1.0.1](https://x/compare/v1.0.0...v1.0.1) (2026-01-01)",
  "0.29.0": "## 0.29.0 — 2025-05-09",
};

function tempDir(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "release-"));
  t.after(() => fs.rmSync(dir, { recursive: true }));
  return dir;
}

function notesOf(t, version) {
  const cwd = tempDir(t);
  const order = ["2.0.10", "2.0.1", "2.0.0", "1.0.1", "0.29.0"];
  const changelog = order.map((v) => `${headings[v]}\n\n\n${sections[v]}\n\n`).join("");
  fs.writeFileSync(path.join(cwd, "CHANGELOG.md"), changelog);
  return runNotes(cwd, version);
}

function runNotes(cwd, version) {
  return spawnSync(path.join(root, ".mise", "tasks", "release", "notes"), {
    cwd,
    env: { ...process.env, usage_version: version },
    encoding: "utf8",
  });
}

test("prints the section of exactly one version", (t) => {
  const { status, stdout } = notesOf(t, "2.0.1");

  assert.equal(status, 0);
  assert.equal(stdout, `${sections["2.0.1"]}\n`);
});

test("prints a section byte for byte", (t) => {
  const { status, stdout } = notesOf(t, "2.0.0");

  assert.equal(status, 0);
  assert.equal(stdout, `${sections["2.0.0"]}\n`);
});

test("prints the oldest section", (t) => {
  const { status, stdout } = notesOf(t, "0.29.0");

  assert.equal(status, 0);
  assert.equal(stdout, `${sections["0.29.0"]}\n`);
});

test("fails when the version has no notes", (t) => {
  for (const version of ["9.9.9", "2.0", "1.0.1"]) {
    const { status, stdout, stderr } = notesOf(t, version);

    assert.equal(status, 1, version);
    assert.equal(stdout, "", version);
    assert.equal(stderr, `release notes: CHANGELOG.md has no notes for version ${version}\n`);
  }
});

test("fails when there is no changelog", (t) => {
  const { status, stdout, stderr } = runNotes(tempDir(t), "2.0.0");

  assert.equal(status, 1);
  assert.equal(stdout, "");
  assert.equal(stderr, "release notes: CHANGELOG.md does not exist\n");
});

function publish(t, notes) {
  const cwd = tempDir(t);
  const goreleaser = path.join(cwd, "goreleaser");
  fs.writeFileSync(goreleaser, "#!/bin/sh\necho \"goreleaser $*\"\n", { mode: 0o755 });
  if (notes !== undefined) {
    fs.mkdirSync(path.join(cwd, "reports"));
    fs.writeFileSync(path.join(cwd, "reports", "release-notes.md"), notes);
  }
  return spawnSync(path.join(root, ".mise", "tasks", "release", "publish"), {
    cwd,
    env: { ...process.env, PATH: `${cwd}:${process.env.PATH}` },
    encoding: "utf8",
  });
}

test("publishes with the saved notes", (t) => {
  const { status, stdout } = publish(t, "* a fix\n");

  assert.equal(status, 0);
  assert.match(stdout, /^goreleaser release .*--release-notes reports\/release-notes\.md$/m);
});

test("does not publish without notes", (t) => {
  for (const notes of [undefined, ""]) {
    const { status, stdout, stderr } = publish(t, notes);

    assert.equal(status, 1);
    assert.equal(stdout, "");
    assert.equal(stderr, "release notes: reports/release-notes.md is missing or empty\n");
  }
});

test("gives the workflow the version it released", async (t) => {
  const name = "@semantic-release/exec";
  const { success } = await import(name);
  const cwd = tempDir(t);
  const output = path.join(cwd, "output");

  await success(optionsOf(name), {
    cwd,
    env: { ...process.env, GITHUB_OUTPUT: output },
    stdout: new PassThrough(),
    stderr: new PassThrough(),
    logger: { log() {} },
    nextRelease: { version: "2.0.0" },
  });

  assert.equal(fs.readFileSync(output, "utf8"), "version=2.0.0\n");
});
