// Tests for _includes/icons/. Run with: mise run test:docs
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");

const icons = path.join(__dirname, "..", "_includes", "icons");

// Browsers draw nothing, and report nothing, for a rect without a nonzero width and height.
function undrawnRects(svg) {
  const rects = svg.match(/<rect\b("[^"]*"|'[^']*'|[^>"'])*>/g) ?? [];
  return rects.filter((rect) => {
    const attributes = Object.fromEntries(
      [...rect.matchAll(/([^\s=]+)\s*=\s*(["'])(.*?)\2/gs)].map(([, name, , value]) => [name, value]));
    return !parseFloat(attributes.width) || !parseFloat(attributes.height);
  });
}

test("every rect in an icon has a width and height", () => {
  const files = fs.readdirSync(icons).filter((file) => file.endsWith(".svg"));
  assert.notEqual(files.length, 0);
  const undrawn = files.flatMap((file) =>
    undrawnRects(fs.readFileSync(path.join(icons, file), "utf8")).map((rect) => `${file}: ${rect}`));
  assert.deepEqual(undrawn, []);
});
