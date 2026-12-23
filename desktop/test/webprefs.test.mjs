// Every window the app makes keeps its page away from Node: each
// `new BrowserWindow(...)` under src/ is given an object literal whose
// webPreferences is an object literal setting sandbox: true,
// contextIsolation: true and nodeIntegration: false, as the literal values,
// and no spread in it may set any of the three. The preload's bridge
// (bridge.test.mjs) is safe only while those hold. This test reads every
// source file under src/ with the TypeScript compiler's own parser; its
// planted cases fail it unless each is caught.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// PINNED are the preferences each window must set, with the literal each
// must have.
const PINNED = { sandbox: true, contextIsolation: true, nodeIntegration: false };

// propName is a property's name when it's written as an identifier or a
// string, undefined otherwise.
function propName(p) {
  if (p.name === undefined) {
    return undefined;
  }
  if (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) {
    return p.name.text;
  }
  return undefined;
}

// literalBool is true or false for a boolean literal, undefined otherwise.
function literalBool(node) {
  if (node.kind === ts.SyntaxKind.TrueKeyword) {
    return true;
  }
  if (node.kind === ts.SyntaxKind.FalseKeyword) {
    return false;
  }
  return undefined;
}

// spreadSets names the keys of watched a spread may set: those of every
// object literal it can give (through a conditional or parentheses), and
// all of them for anything else, which the test can't read.
function spreadSets(expr, watched) {
  if (ts.isParenthesizedExpression(expr)) {
    return spreadSets(expr.expression, watched);
  }
  if (ts.isConditionalExpression(expr)) {
    return [...spreadSets(expr.whenTrue, watched), ...spreadSets(expr.whenFalse, watched)];
  }
  if (ts.isObjectLiteralExpression(expr)) {
    return expr.properties.flatMap((p) => {
      if (ts.isSpreadAssignment(p)) {
        return spreadSets(p.expression, watched);
      }
      // A computed name could be any of them.
      const name = propName(p);
      if (name === undefined) {
        return watched;
      }
      return watched.includes(name) ? [name] : [];
    });
  }
  return watched;
}

// windowProblems lists what's wrong with every new BrowserWindow in one
// file's text.
export function windowProblems(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const problems = [];
  const at = (node) => `${file}:${source.getLineAndCharacterOfPosition(node.getStart()).line + 1}`;
  const visit = (node) => {
    if (ts.isNewExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === "BrowserWindow") {
      const options = node.arguments?.[0];
      if (options === undefined || !ts.isObjectLiteralExpression(options)) {
        problems.push(`${at(node)}: a BrowserWindow made without an object literal of options`);
      } else {
        const prefs = options.properties.filter((p) => propName(p) === "webPreferences");
        for (const p of options.properties) {
          if (ts.isSpreadAssignment(p) && spreadSets(p.expression, ["webPreferences"]).length > 0) {
            problems.push(`${at(p)}: a spread in a BrowserWindow's options may set webPreferences`);
          }
        }
        if (prefs.length !== 1 || !ts.isPropertyAssignment(prefs[0]) || !ts.isObjectLiteralExpression(prefs[0].initializer)) {
          problems.push(`${at(node)}: a BrowserWindow without one object literal of webPreferences`);
        } else {
          const props = prefs[0].initializer.properties;
          for (const [key, want] of Object.entries(PINNED)) {
            const set = props.filter((p) => propName(p) === key);
            if (set.length !== 1 || !ts.isPropertyAssignment(set[0]) || literalBool(set[0].initializer) !== want) {
              problems.push(`${at(node)}: webPreferences must set ${key}: ${want}, once, as a literal`);
            }
          }
          for (const p of props) {
            if (ts.isSpreadAssignment(p)) {
              for (const key of new Set(spreadSets(p.expression, Object.keys(PINNED)))) {
                problems.push(`${at(p)}: a spread in webPreferences may set ${key}`);
              }
            }
          }
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return problems;
}

// sources are every .ts file under src/, as paths from the package root.
function sources(dir = "src") {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    return e.isDirectory() ? sources(path) : e.name.endsWith(".ts") ? [path] : [];
  });
}

test("every window the app makes is sandboxed, isolated and without Node", () => {
  const files = sources();
  const made = files.filter((f) => readFileSync(join(root, f), "utf8").includes("new BrowserWindow"));
  assert.ok(made.length >= 1, "no source file makes a BrowserWindow; the test reads nothing");
  assert.deepEqual(
    files.flatMap((f) => windowProblems(f, readFileSync(join(root, f), "utf8"))),
    [],
  );
});

// window is a source text making one window with the webPreferences body
// given.
const window = (prefs, extra = "") => `const w = new BrowserWindow({ width: 800, ${extra} webPreferences: { ${prefs} } });`;
const GOOD = "sandbox: true, contextIsolation: true, nodeIntegration: false, webviewTag: false";

test("planted windows that could reach Node are caught", () => {
  assert.deepEqual(
    windowProblems("good.ts", window(`${GOOD}, ...(preload === "core" ? { preload: "p.js", backgroundThrottling: false } : {}), ...(preload === "tool-check" ? { preload: "s.js" } : {})`, "...(mac ? { titleBarOverlay: true } : { titleBarOverlay: overlay }),")),
    [],
    "the shape window.ts uses passes",
  );
  const planted = {
    "sandbox off": window("sandbox: false, contextIsolation: true, nodeIntegration: false"),
    "sandbox missing": window("contextIsolation: true, nodeIntegration: false"),
    "isolation off": window("sandbox: true, contextIsolation: false, nodeIntegration: false"),
    "node on": window("sandbox: true, contextIsolation: true, nodeIntegration: true"),
    "sandbox from a variable": window("sandbox: on, contextIsolation: true, nodeIntegration: false"),
    "sandbox set twice": window(`${GOOD}, sandbox: false`),
    "a spread that turns isolation off": window(`${GOOD}, ...(debug ? { contextIsolation: false } : {})`),
    "a spread of a variable": window(`${GOOD}, ...extra`),
    "no webPreferences": "const w = new BrowserWindow({ width: 800 });",
    "webPreferences from a variable": "const w = new BrowserWindow({ webPreferences: prefs });",
    "options from a variable": "const w = new BrowserWindow(options);",
    "a spread of a variable in the options": window(GOOD, "...more,"),
    "a spread in the options that sets webPreferences": window(GOOD, "...(x ? { webPreferences: {} } : {}),"),
    "a computed name in a spread": window(`${GOOD}, ...{ [key]: false }`),
  };
  for (const [name, text] of Object.entries(planted)) {
    assert.notDeepEqual(windowProblems(`${name}.ts`, text), [], `planted "${name}" isn't caught`);
  }
});
