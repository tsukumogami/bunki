// Lints the page's source with the TypeScript compiler's own parser. The
// rules keep the page safe under the core's Content-Security-Policy and keep
// every string rendered as text:
//
//   - no dangerouslySetInnerHTML, innerHTML, outerHTML, insertAdjacentHTML or
//     document.write: every string reaches the screen through React as text
//   - no eval, new Function, or string passed to setTimeout/setInterval
//   - no inline style attribute, which the policy blocks
//   - no URL with a scheme: the page talks only to its own origin
//   - no desktop notification, sound or badge (Notification, new Audio,
//     setBadgeCount, setAppBadge, dock.setBadge, dock.bounce, flashFrame,
//     setOverlayIcon, shell.beep): a task waiting on the person shows in
//     the page, and the one notification outside it is the desktop app's,
//     raised by its main process from the snapshot the page sends
//
// --self-test lints planted violations and fails unless each is reported.
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// alertMethods are the methods that badge, flash or sound the app from
// outside the page.
const alertMethods = new Set(["setBadgeCount", "setAppBadge", "flashFrame", "setOverlayIcon", "beep"]);

// alertNames are the names that reach a notification, a sound or a badge
// when written as a string, as in window["Notification"].
const alertNames = new Set(["Notification", "Audio", ...alertMethods]);

export function lint(fileName, text) {
  const kind = fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind);
  const found = [];
  const report = (node, msg) => {
    const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    found.push(`${fileName}:${line + 1}: ${msg}`);
  };
  const visit = (node) => {
    if (ts.isIdentifier(node) && node.text === "Notification") {
      report(node, "Notification shows a desktop notification; a wait shows only in the page");
    }
    if (ts.isStringLiteralLike(node) && alertNames.has(node.text)) {
      report(node, `${node.text} notifies outside the page; a wait shows only in the page`);
    }
    if (ts.isNewExpression(node) && /(^|\.)Audio$/.test(node.expression.getText(sf))) {
      report(node, "new Audio plays a sound; a wait shows only in the page");
    }
    if (ts.isPropertyAccessExpression(node)) {
      const name = node.name.text;
      const on = node.expression.getText(sf);
      if (alertMethods.has(name) || ((name === "setBadge" || name === "bounce") && /(^|\.)dock$/.test(on))) {
        report(node, `${name} notifies outside the page; a wait shows only in the page`);
      }
    }
    if (ts.isJsxAttribute(node)) {
      const name = node.name.getText(sf);
      if (name === "dangerouslySetInnerHTML") report(node, "dangerouslySetInnerHTML renders a string as HTML");
      if (name === "style") report(node, "inline style attributes are blocked by the page's CSP; use a class");
    }
    if (ts.isPropertyAccessExpression(node)) {
      const name = node.name.text;
      if (name === "innerHTML" || name === "outerHTML" || name === "insertAdjacentHTML") {
        report(node, `${name} renders a string as HTML`);
      }
      if (name === "write" && node.expression.getText(sf) === "document") {
        report(node, "document.write renders a string as HTML");
      }
    }
    if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
      const callee = node.expression.text;
      if (callee === "eval") report(node, "eval runs a string as code");
      if ((callee === "setTimeout" || callee === "setInterval") && node.arguments[0] && ts.isStringLiteralLike(node.arguments[0])) {
        report(node, `${callee} with a string runs it as code`);
      }
    }
    if (ts.isNewExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === "Function") {
      report(node, "new Function runs a string as code");
    }
    if ((ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node)) &&
        /\b[a-z][a-z0-9+.-]*:\/\//i.test(node.text)) {
      report(node, "the page talks only to its own origin; use a path, not a URL with a scheme");
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return found;
}

function sourceFiles(dir) {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((e) =>
    e.isDirectory()
      ? sourceFiles(join(dir, e.name))
      : /\.(ts|tsx)$/.test(e.name)
        ? [join(dir, e.name)]
        : [],
  );
}

const plants = [
  ["html.tsx", `export const A = () => <div dangerouslySetInnerHTML={{ __html: "x" }} />;`],
  ["style.tsx", `export const B = () => <div style={{ color: "red" }} />;`],
  ["inner.ts", `document.body.innerHTML = "x";`],
  ["write.ts", `document.write("x");`],
  ["eval.ts", `eval("1");`],
  ["func.ts", `export const f = new Function("return 1");`],
  ["timer.ts", `setTimeout("go()", 1);`],
  ["url.ts", `fetch("https://example.com/api");`],
  ["template.ts", "const host = 'x'; fetch(`http://${host}/api`);"],
  ["notification.ts", `new Notification("A task is waiting on you");`],
  ["notification-permission.ts", `void Notification.requestPermission();`],
  ["notification-window.ts", `const N = window["Notification"];`],
  ["audio.ts", `void new Audio("/assets/ping.ogg").play();`],
  ["audio-window.ts", `void new window.Audio("/assets/ping.ogg").play();`],
  ["badge.ts", `void navigator.setAppBadge(1);`],
  ["badge-count.ts", `app.setBadgeCount(1);`],
  ["dock-badge.ts", `app.dock.setBadge("1");`],
  ["dock-bounce.ts", `app.dock.bounce("critical");`],
  ["flash.ts", `win.flashFrame(true);`],
  ["overlay.ts", `win.setOverlayIcon(null, "");`],
  ["beep.ts", `shell.beep();`],
];

if (process.argv.includes("--self-test")) {
  let failed = false;
  for (const [name, text] of plants) {
    const found = lint(`planted/${name}`, text);
    if (found.length === 0) {
      console.log(`MISSED: planted/${name}`);
      failed = true;
    } else {
      console.log(`caught: ${found[0]}`);
    }
  }
  const clean = lint("planted/clean.tsx", `export const C = () => <p className="x">{"<b>text</b>"}</p>; fetch("/api/tasks");`);
  if (clean.length > 0) {
    console.log(`FAIL: clean code was reported: ${clean.join("; ")}`);
    failed = true;
  }
  process.exit(failed ? 1 : 0);
}

const problems = sourceFiles("src").flatMap((f) => lint(f, readFileSync(join(root, f), "utf8")));
for (const p of problems) {
  console.log(p);
}
if (problems.length > 0) {
  console.log(`lint: ${problems.length} problems`);
  process.exit(1);
}
console.log("lint: no problems");
