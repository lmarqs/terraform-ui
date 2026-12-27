// Tests for _includes/icons/. Run with: mise run test:docs
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");

const icons = path.join(__dirname, "..", "_includes", "icons");

// Browsers draw nothing, and report nothing, for a shape that lacks one of these.
// image and use are absent because they draw without a width and height.
const required = {
  rect: ["width", "height"],
  foreignObject: ["width", "height"],
  circle: ["r"],
  ellipse: ["rx", "ry"],
  path: ["d"],
  polyline: ["points"],
  polygon: ["points"],
};

function undrawnShapes(svg) {
  return [...svg.matchAll(/<([a-zA-Z]+)([^>]*)>/g)].flatMap(([tag, name, attributes]) => {
    const missing = (required[name] ?? []).filter((attribute) => {
      const value = attributes.match(new RegExp(`\\s${attribute}\\s*=\\s*(["'])(.*?)\\1`, "s"))?.[2].trim();
      return !value || Number(value) === 0;
    });
    return missing.length ? [`${tag} needs ${missing.join(" and ")}`] : [];
  });
}

test("every shape in an icon has the size it needs to be drawn", () => {
  const files = fs.readdirSync(icons).filter((file) => file.endsWith(".svg"));
  assert.notEqual(files.length, 0);
  const undrawn = files.flatMap((file) =>
    undrawnShapes(fs.readFileSync(path.join(icons, file), "utf8")).map((shape) => `${file}: ${shape}`));
  assert.deepEqual(undrawn, []);
});
