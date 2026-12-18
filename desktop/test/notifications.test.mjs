// The desktop app raises exactly one kind of signal outside its window: a
// desktop notification with a title and a body, shown from one place,
// src/main/notifier.ts, when the main process's rule says a need became
// stopped-on (src/shared/notify.ts). Nothing else notifies, plays a sound,
// sets a badge, flashes or bounces. This test reads every source file under
// src/ with the TypeScript compiler's own parser and holds the app to an
// exact allow-list: the identifier Notification appears only in
// src/main/notifier.ts, there once as a named import from electron, once in
// a `new Notification(...)` whose argument holds only title and body, and
// once as `Notification.isSupported()`. Its planted cases fail it unless
// each is caught. The page's own lint (ui/scripts/lint.mjs) holds ui/src to
// showing nothing outside the window: the page only sends the main process
// its snapshot.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// NOTIFIER is the one file allowed to name Notification.
const NOTIFIER = "src/main/notifier.ts";

// alertMethods badge, flash or sound the app from outside its window.
const alertMethods = new Set(["setBadgeCount", "setAppBadge", "flashFrame", "setOverlayIcon", "beep"]);

// alertNames reach a notification, a sound or a badge when written as a
// string, as in electron["Notification"].
const alertNames = new Set(["Notification", "Audio", ...alertMethods]);

// notificationUse is how one Notification identifier is used, if it's one
// of the three allowed: "import", "new" or "isSupported". undefined
// otherwise.
function notificationUse(node) {
  const parent = node.parent;
  if (ts.isImportSpecifier(parent) && parent.propertyName === undefined) {
    const decl = parent.parent.parent.parent;
    if (ts.isImportDeclaration(decl) && ts.isStringLiteral(decl.moduleSpecifier) && decl.moduleSpecifier.text === "electron" && !decl.importClause.isTypeOnly) {
      return "import";
    }
    return undefined;
  }
  if (ts.isNewExpression(parent) && parent.expression === node) {
    const args = parent.arguments ?? [];
    if (args.length !== 1 || !ts.isObjectLiteralExpression(args[0])) {
      return undefined;
    }
    const names = args[0].properties.map((p) => (ts.isPropertyAssignment(p) && ts.isIdentifier(p.name) ? p.name.text : "?"));
    return names.length === 2 && names.includes("title") && names.includes("body") ? "new" : undefined;
  }
  if (ts.isPropertyAccessExpression(parent) && parent.expression === node && parent.name.text === "isSupported" && ts.isCallExpression(parent.parent) && parent.parent.expression === parent) {
    return "isSupported";
  }
  return undefined;
}

// alerts returns each use of a notification, sound or badge interface in
// one source file that the allow-list doesn't take, as "<file>:<line>:
// <what>".
export function alerts(fileName, text) {
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const found = [];
  const uses = [];
  const report = (node, what) => {
    const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    found.push(`${fileName}:${line + 1}: ${what}`);
  };
  const visit = (node) => {
    if (ts.isIdentifier(node) && node.text === "Notification") {
      const use = fileName === NOTIFIER ? notificationUse(node) : undefined;
      if (use === undefined) {
        report(node, "Notification");
      } else {
        uses.push([node, use]);
      }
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
    if (ts.isIdentifier(node) && ["sound", "silent", "actions", "hasReply", "replyPlaceholder", "urgency", "closeButtonText", "toastXml"].includes(node.text)) {
      report(node, node.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  for (const want of ["import", "new", "isSupported"]) {
    const these = uses.filter(([, u]) => u === want);
    for (const [node] of these.slice(1)) {
      report(node, `a second Notification ${want}`);
    }
  }
  return found;
}

// allowed returns, for the notifier file, which of the three allowed uses
// it holds.
function allowed(text) {
  const sf = ts.createSourceFile(NOTIFIER, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const uses = [];
  const visit = (node) => {
    if (ts.isIdentifier(node) && node.text === "Notification") {
      uses.push(notificationUse(node));
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return uses.sort();
}

function sourceFiles(dir) {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? sourceFiles(join(dir, e.name)) : /\.(ts|mts|js|mjs)$/.test(e.name) ? [join(dir, e.name)] : [],
  );
}

const notifierText = readFileSync(join(root, NOTIFIER), "utf8");

// Plants under another file's name: any Notification there fails.
const plants = [
  ["import.ts", `import { Notification } from "electron";`],
  ["src/preload/bridge.ts", `import { Notification } from "electron";`],
  ["show.ts", `new Notification({ title: "A task is waiting on you", body: "x" }).show();`],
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

// Plants in the notifier itself: each change to the allowed file fails.
const notifierPlants = [
  ["a second new", notifierText.replace("note.show();", "note.show();\n        new Notification({ title: n.title, body: n.body }).show();")],
  ["a sound", notifierText.replace("{ title: n.title, body: n.body }", "{ title: n.title, body: n.body, sound: \"ping\" }")],
  ["silent off", notifierText.replace("{ title: n.title, body: n.body }", "{ title: n.title, body: n.body, silent: false }")],
  ["actions", notifierText.replace("{ title: n.title, body: n.body }", "{ title: n.title, body: n.body, actions: [] }")],
  ["a reply", notifierText.replace("{ title: n.title, body: n.body }", "{ title: n.title, body: n.body, hasReply: true }")],
  ["a spread", notifierText.replace("{ title: n.title, body: n.body }", "{ ...n }")],
  ["a passed object", notifierText.replace("{ title: n.title, body: n.body }", "n")],
  ["a string element", notifierText.replace("if (!Notification.isSupported())", "if (!electron[\"Notification\"].isSupported())")],
  ["a second import", `import { Notification as N2 } from "electron";\n${notifierText}`],
  ["a renamed import", notifierText.replace(`import { Notification } from "electron";`, `import { Notification as Note } from "electron";\nconst Notification = Note;`)],
  ["a stored constructor", notifierText.replace("const live", "const Make = Notification;\n  const live")],
];

test("the guard catches every planted notification, sound and badge outside the notifier", () => {
  for (const [name, text] of plants) {
    assert.notEqual(alerts(name.startsWith("src/") ? name : `planted/${name}`, text).length, 0, `${name} was not caught`);
  }
});

test("the guard catches every change to the notifier's one notification", () => {
  assert.deepEqual(alerts(NOTIFIER, notifierText), [], "the notifier as it is passes");
  for (const [name, text] of notifierPlants) {
    assert.notEqual(text, notifierText, `${name} didn't change the notifier`);
    assert.notEqual(alerts(NOTIFIER, text).length, 0, `${name} was not caught`);
  }
});

test("the guard passes code that only uses the window", () => {
  const clean = `win.show(); win.focus(); app.dock?.show(); shell.openExternal(url); const note = "notification";`;
  assert.deepEqual(alerts("planted/clean.ts", clean), []);
});

test("the notifier holds exactly the import, one new Notification of title and body, and isSupported", () => {
  assert.deepEqual(allowed(notifierText), ["import", "isSupported", "new"]);
});

test("nothing under src/ notifies, plays a sound or sets a badge but the notifier's one notification", () => {
  const files = sourceFiles("src");
  assert.ok(files.includes(NOTIFIER), "the notifier is under src/");
  const found = files.flatMap((f) => alerts(f, readFileSync(join(root, f), "utf8")));
  assert.deepEqual(found, []);
});
