const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const root = path.join(__dirname, "..", "..");

function optionsOf(name) {
  const { plugins } = require("../../.releaserc.cjs");
  return plugins.find((entry) => entry[0] === name)[1];
}

function tempDir(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "release-"));
  t.after(() => fs.rmSync(dir, { recursive: true }));
  return dir;
}

module.exports = { root, optionsOf, tempDir };
