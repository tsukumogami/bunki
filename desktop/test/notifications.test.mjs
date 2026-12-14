// The desktop app never notifies outside its window: no desktop
// notification, no sound, no badge, no flashing or bouncing. A task waiting
// on the person shows only in the page. This test reads every source file
// under src/ with the TypeScript compiler's own parser and fails on any use
// of those interfaces; its planted cases fail it unless each is caught. The
// page's own lint (ui/scripts/lint.mjs) holds ui/src to the same rule.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// alertMethods badge, flash or sound the app from outside its window.
const alertMethods = new Set(["setBadgeCount", "setAppBadge", "flashFrame", "setOverlayIcon", "beep"]);

// alertNames reach a notification, a sound or a badge when written as a
// string, as in electron["Notification"].
const alertNames = new Set(["Notification", "Audio", ...alertMethods]);

// alerts returns each use of a notification, sound or badge interface in
// one source file, as "<file>:<line>: <what>".
export function alerts(fileName, text) {
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const found = [];
  const report = (node, what) => {
    const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    found.push(`${fileName}:${line + 1}: ${what}`);
  };
  const visit = (node) => {
    if (ts.isIdentifier(node) && node.text === "Notification") {
      report(node, "Notification");
    }
    if (ts.isStringLiteralLike(node) && alertNames.has(node.text)) {
      report(node, node.text);
    }
    if (ts.isNewExpression(node) && /(^|\.)Audio$/.test(node.expression.getText(sf))) {
      report(node, "new Audio");
    }
    if (ts.isPropertyAccessExpression(node)) {
      const name = node.name.text;
      const on = node.expression.getText(sf);
      if (alertMethods.has(name) || ((name === "setBadge" || name === "bounce") && /(^|\.)dock$/.test(on))) {
        report(node, name);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return found;
}

function sourceFiles(dir) {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? sourceFiles(join(dir, e.name)) : /\.(ts|mts|js|mjs)$/.test(e.name) ? [join(dir, e.name)] : [],
  );
}

const plants = [
  ["import.ts", `import { Notification } from "electron";`],
  ["show.ts", `new Notification({ title: "A task is waiting on you" }).show();`],
  ["element.ts", `const N = electron["Notification"];`],
  ["audio.ts", `void new Audio("ping.ogg").play();`],
  ["badge-count.ts", `app.setBadgeCount(1);`],
  ["app-badge.ts", `void navigator.setAppBadge(1);`],
  ["dock-badge.ts", `app.dock.setBadge("1");`],
  ["dock-bounce.ts", `app.dock?.bounce("critical");`],
  ["dock-bounce-plain.ts", `app.dock.bounce();`],
  ["flash.ts", `win.flashFrame(true);`],
  ["overlay.ts", `win.setOverlayIcon(null, "");`],
  ["beep.ts", `shell.beep();`],
];

test("the guard catches every planted notification, sound and badge", () => {
  for (const [name, text] of plants) {
    assert.notEqual(alerts(`planted/${name}`, text).length, 0, `planted/${name} was not caught`);
  }
});

test("the guard passes code that only uses the window", () => {
  const clean = `win.show(); win.focus(); app.dock?.show(); shell.openExternal(url); const note = "notification";`;
  assert.deepEqual(alerts("planted/clean.ts", clean), []);
});

test("nothing under src/ shows a notification, plays a sound or sets a badge", () => {
  const files = sourceFiles("src");
  assert.ok(files.length > 0, "no source files found under src/");
  const found = files.flatMap((f) => alerts(f, readFileSync(join(root, f), "utf8")));
  assert.deepEqual(found, []);
});
