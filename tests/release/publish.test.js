const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const { PassThrough } = require("node:stream");
const test = require("node:test");
const yaml = require("js-yaml");

const { root, optionsOf, tempDir } = require("./helpers.js");

function stub(dir, name, script) {
  fs.writeFileSync(path.join(dir, name), `#!/bin/sh\necho "$*" >> "$(dirname "$0")/${name}.args"\n${script}\n`, {
    mode: 0o755,
  });
}

function read(dir, name) {
  const file = path.join(dir, name);
  return fs.existsSync(file) ? fs.readFileSync(file, "utf8") : "";
}

function publish(t, { notes = "* a fix\n", goreleaser = 0, gh = "exit 1", output = "output" } = {}) {
  const cwd = tempDir(t);
  stub(cwd, "goreleaser", `exit ${goreleaser}`);
  stub(cwd, "gh", gh);
  if (notes !== null) {
    fs.mkdirSync(path.join(cwd, "reports"));
    fs.writeFileSync(path.join(cwd, "reports", "release-notes.md"), notes);
  }
  const { status, stderr } = spawnSync(path.join(root, ".mise", "tasks", "release", "publish"), {
    cwd,
    env: {
      ...process.env,
      PATH: `${cwd}:${process.env.PATH}`,
      GITHUB_OUTPUT: path.join(cwd, output),
      usage_version: "2.0.0",
    },
    encoding: "utf8",
  });
  return {
    status,
    stderr,
    output: read(cwd, output),
    goreleaser: read(cwd, "goreleaser.args"),
    gh: read(cwd, "gh.args"),
  };
}

const released = "version=2.0.0\n";
const askedGitHub = "release view v2.0.0 --json isDraft --jq .isDraft\n";

test("publishes with the saved notes and reports the version", (t) => {
  const result = publish(t);

  assert.equal(result.status, 0);
  assert.match(result.goreleaser, /^release .*--release-notes reports\/release-notes\.md$/m);
  assert.equal(result.output, released);
  assert.equal(result.gh, "");
});

test("reports the version when GoReleaser fails after publishing the release", (t) => {
  for (const goreleaser of [1, 3]) {
    const result = publish(t, { goreleaser, gh: "echo false" });

    assert.equal(result.status, goreleaser);
    assert.equal(result.output, released);
    assert.equal(result.gh, askedGitHub);
    assert.match(result.stderr, /v2\.0\.0 is published.*docs\/development\/releasing\.md/);
  }
});

test("reports no version when the release is not known to be published", (t) => {
  for (const gh of ["echo true", "exit 1"]) {
    const result = publish(t, { goreleaser: 1, gh });

    assert.equal(result.status, 1, gh);
    assert.equal(result.output, "", gh);
    assert.equal(result.gh, askedGitHub, gh);
    assert.doesNotMatch(result.stderr, /is published/, gh);
  }
});

test("fails when it cannot report the version of a published release", (t) => {
  for (const [goreleaser, expected] of [[0, 1], [3, 3]]) {
    const result = publish(t, { goreleaser, gh: "echo false", output: "missing/output" });

    assert.equal(result.status, expected);
    assert.match(result.stderr, /v2\.0\.0 is published but .*GITHUB_OUTPUT.*docs\/development\/releasing\.md/);
  }
});

test("does not publish without notes", (t) => {
  for (const notes of [null, ""]) {
    const result = publish(t, { notes });

    assert.equal(result.status, 1);
    assert.equal(result.goreleaser, "");
    assert.equal(result.output, "");
    assert.equal(result.stderr, "release notes: reports/release-notes.md is missing or empty\n");
  }
});

test("semantic-release passes the task the version", async (t) => {
  const name = "@semantic-release/exec";
  const exec = await import(name);
  const cwd = tempDir(t);
  stub(cwd, "mise", "");

  await exec.publish(optionsOf(name), {
    cwd,
    env: { ...process.env, PATH: `${cwd}:${process.env.PATH}` },
    stdout: new PassThrough(),
    stderr: new PassThrough(),
    logger: { log() {} },
    nextRelease: { version: "2.0.0" },
  });

  assert.equal(read(cwd, "mise.args"), "run release:publish 2.0.0\n");
});

const workflow = yaml.load(fs.readFileSync(path.join(root, ".github", "workflows", "release.yaml"), "utf8"));
const { steps } = workflow.jobs.release;
const releaseStep = steps.findIndex((step) => step.name === "Release");

function holds(condition, context, { failed, cancelled }) {
  let expression = String(condition ?? "success()").replace(/^\$\{\{|\}\}$/g, "");
  if (!/\b(success|failure|cancelled|always)\(/.test(expression)) {
    expression = `success() && (${expression})`;
  }
  const evaluate = new Function("steps", "success", "failure", "cancelled", "always", `return ${expression};`);
  return Boolean(evaluate(context, () => !failed && !cancelled, () => failed, () => cancelled, () => true));
}

// Every step after Release succeeds unless it is named in failing.
function trace({ outcome, version, cancelled = false, failing = [] }) {
  const context = { release: { outcome, outputs: version ? { version } : {} } };
  const job = { failed: outcome === "failure", cancelled };
  const ran = [];
  for (const step of steps.slice(releaseStep + 1)) {
    const result = !holds(step.if, { ...context }, job) ? "skipped" : failing.includes(step.name) ? "failure" : "success";
    if (result !== "skipped") ran.push(step.name);
    if (result === "failure") job.failed = true;
    if (step.id) context[step.id] = { outcome: result, outputs: {} };
  }
  return { ran, red: job.failed };
}

const keep = "Keep the cask";
const login = "Login to Docker Hub";
const image = "Build and push Docker image";
const pages = "Trigger pages deploy";

test("does nothing more when there is no release", () => {
  assert.deepEqual(trace({ outcome: "success" }), { ran: [], red: false });
});

test("skips the image and the docs when the release fails before publishing", () => {
  assert.deepEqual(trace({ outcome: "failure" }), { ran: [], red: true });
});

test("keeps the cask, publishes the image and the docs, and stays red when the cask fails", () => {
  assert.deepEqual(trace({ outcome: "failure", version: "2.0.0" }), {
    ran: [keep, login, image, pages],
    red: true,
  });
});

test("publishes the image and the docs after a release", () => {
  assert.deepEqual(trace({ outcome: "success", version: "2.0.0" }), { ran: [login, image, pages], red: false });
});

test("deploys the docs when the Docker login fails", () => {
  assert.deepEqual(trace({ outcome: "success", version: "2.0.0", failing: [login] }), {
    ran: [login, pages],
    red: true,
  });
});

test("runs nothing more when the run is cancelled", () => {
  assert.deepEqual(trace({ outcome: "cancelled", version: "2.0.0", cancelled: true }).ran, []);
});

test("lets a failed release turn the job red", () => {
  assert.equal(steps[releaseStep]["continue-on-error"], undefined);
});
