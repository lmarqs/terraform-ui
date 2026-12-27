// Tests for assets/tour.js. Run with: mise run test:docs
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const docs = path.join(__dirname, "..");

function element() {
  const listeners = {};
  return {
    dataset: {},
    hidden: false,
    innerHTML: "",
    clientHeight: 600,
    classList: { add() {}, remove() {}, toggle() {} },
    addEventListener(type, listener) { listeners[type] = listener; },
    dispatch(type, event) { listeners[type](event); },
  };
}

function openTour() {
  const parts = {};
  const part = (selector) => (parts[selector] ??= element());
  const root = { ...element(), querySelector: part, querySelectorAll: () => [], closest: () => null };
  part(".stage .live").hidden = true;
  const byId = {
    "how-it-works": root,
    "tour-data": { textContent: fs.readFileSync(path.join(docs, "_data", "tour.json"), "utf8") },
  };
  // An observer that never reports the stage as visible keeps the scenes from playing.
  const IntersectionObserver = class { observe() {} };
  const document = { getElementById: (id) => byId[id] ?? null, addEventListener() {} };
  const window = { IntersectionObserver, addEventListener() {} };
  const getComputedStyle = () => ({ fontSize: "14", paddingTop: "0", paddingBottom: "0" });
  const source = fs.readFileSync(path.join(docs, "assets", "tour.js"), "utf8");
  vm.runInNewContext(source, { window, document, getComputedStyle, IntersectionObserver });

  const stage = part(".stage pre");
  return {
    press: (key) => stage.dispatch("keydown", { key, preventDefault() {} }),
    screen: () => stage.innerHTML,
  };
}

test("Enter leaves the apply confirmation open and y applies", () => {
  const tour = openTour();

  tour.press("a");
  assert.match(tour.screen(), /y apply {2}n cancel/);

  tour.press("Enter");
  assert.match(tour.screen(), /y apply {2}n cancel/);

  tour.press("y");
  assert.match(tour.screen(), /Apply complete\./);
  const rows = [...tour.screen().matchAll(/<span class="ln[^"]*">(.*?)<\/span>(?=<span class="ln|$)/g)]
    .map((row) => row[1].replace(/<[^>]*>/g, ""));
  const summary = rows.indexOf(" Apply complete.");
  assert.match(rows[summary + 1], /^ Resources: \d+ added, \d+ changed, \d+ destroyed\.$/);
  // The stage clips what is wider than its 56 columns.
  for (const row of rows) assert.ok(row.length <= 56, row);
});

test("With a pin, a shows the targeted plan first and a there asks to apply it", () => {
  const tour = openTour();
  tour.press(" ");

  tour.press("a");
  assert.match(tour.screen(), /\[targeted\]/);
  assert.match(tour.screen(), /Nothing applied yet: review this plan,/);
  assert.match(tour.screen(), /then press a or A again\./);
  assert.doesNotMatch(tour.screen(), /y apply/);

  tour.press("a");
  assert.match(tour.screen(), /y apply {2}n cancel/);

  tour.press("y");
  assert.match(tour.screen(), /Apply complete\./);
});

test("A on the targeted plan applies it without a confirmation", () => {
  const tour = openTour();
  tour.press(" ");
  tour.press("a");

  tour.press("A");

  assert.match(tour.screen(), /Apply complete\./);
});

test("Esc leaves the targeted plan for the list", () => {
  const tour = openTour();
  tour.press(" ");
  tour.press("a");

  tour.press("Escape");

  assert.match(tour.screen(), /\d+ pinned/);
  assert.doesNotMatch(tour.screen(), /Nothing applied yet/);
});
