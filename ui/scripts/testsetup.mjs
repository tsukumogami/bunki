// Runs before every page test file: scripts/test.mjs puts it into each bundle.
//
// It keeps a failed comparison of page elements short. For the error's text
// node writes out both values with everything they link to, and an element of
// the tests' stand-in page links to its parent, its children, the document and
// React's own tree. That grows by more than a gigabyte a second and doesn't
// end. Here the error names the elements by tag and class instead.
//
// What passes and what fails is node's own answer every time. Each comparison
// is node's function, called with an error of ours as its message: node throws
// that error as it is when the comparison fails, and writes nothing out.
import assert from "node:assert";
import { writeFileSync } from "node:fs";
import { syncBuiltinESMExports } from "node:module";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { Worker } from "node:worker_threads";

// The runner looks at its test processes by number, and learns here which file
// each one runs.
const started = process.env.BUNKI_TEST_STARTED;
const runner = Number(process.env.BUNKI_TEST_RUNNER);
if (started !== undefined) {
  const bundle = basename(fileURLToPath(import.meta.url));
  writeFileSync(join(started, String(process.pid)), bundle);
  // A file that ends by itself after its time limit says so.
  process.on("exit", () => {
    if (process.uptime() * 1000 > Number(process.env.BUNKI_TEST_LIMIT)) {
      writeFileSync(join(started, `late-${process.pid}`), bundle);
    }
  });
}

// A test process whose runner is gone has nobody left to stop it, so it ends
// itself. A thread of its own looks, since a failing test can keep the main one
// busy for good.
const ALONE = `const runner = require("node:worker_threads").workerData;
function look() {
  try {
    process.kill(runner, 0);
  } catch {
    process.kill(process.pid, "SIGKILL");
  }
}
look();
setInterval(look, 1000);`;
if (runner > 0) {
  new Worker(ALONE, { eval: true, execArgv: [], workerData: runner }).unref();
}

const COMPARISONS = [
  "equal",
  "notEqual",
  "strictEqual",
  "notStrictEqual",
  "deepEqual",
  "notDeepEqual",
  "deepStrictEqual",
  "notDeepStrictEqual",
  "partialDeepStrictEqual",
];

// How many values holdsElement looks at. A value with more behind it is too
// large to write out as well, and gets the short text even without an element.
const LOOKED_AT = 10_000;

const isObject = (value) => (typeof value === "object" && value !== null) || typeof value === "function";

// field reads a field, a value's own or an inherited one, without running a
// getter.
function field(value, name) {
  for (let at = value; at !== null; at = Object.getPrototypeOf(at)) {
    const found = Object.getOwnPropertyDescriptor(at, name);
    if (found !== undefined) {
      return found.value;
    }
  }
  return undefined;
}

// Elements, text nodes and the document of the stand-in page. They're told by
// their fields, so that this file needs nothing from the tests. Both have to stay
// plain fields in ui/test/dom.ts: field sees nothing behind a getter.
const isNode = (value) =>
  isObject(value) && typeof field(value, "nodeType") === "number" && typeof field(value, "nodeName") === "string";

// behind gives what a property holds. It runs a getter of the value's own, as
// node does when it writes the value out.
function behind(value, key) {
  const found = Object.getOwnPropertyDescriptor(value, key);
  if (found?.get === undefined || !found.enumerable) {
    return found?.value;
  }
  try {
    return value[key];
  } catch {
    return undefined;
  }
}

function holdsElement(...values) {
  const seen = new Set(values.filter(isObject));
  for (const value of seen) {
    if (isNode(value) || seen.size > LOOKED_AT) {
      return true;
    }
    if (value instanceof Map) {
      for (const [key, held] of value) {
        for (const each of [key, held]) if (isObject(each)) seen.add(each);
      }
    } else if (value instanceof Set) {
      for (const each of value) if (isObject(each)) seen.add(each);
    }
    if (ArrayBuffer.isView(value)) {
      continue;
    }
    for (const key of Reflect.ownKeys(value)) {
      const held = behind(value, key);
      if (isObject(held)) seen.add(held);
    }
  }
  return false;
}

const cut = (text, most) => (text.length > most ? `${text.slice(0, most)}...` : text);

function short(value, inside = false) {
  if (isNode(value)) {
    const name = value.nodeName.toLowerCase();
    if (name.startsWith("#")) {
      return typeof value.nodeValue === "string" ? `${name} ${JSON.stringify(cut(value.nodeValue, 40))}` : name;
    }
    const classes = value.getAttribute?.("class");
    return typeof classes === "string" ? `<${name} class=${JSON.stringify(cut(classes, 80))}>` : `<${name}>`;
  }
  if (Array.isArray(value)) {
    if (inside) {
      return `a list of ${value.length}`;
    }
    const more = value.length > 5 ? `, and ${value.length - 5} more` : "";
    return `[${value.slice(0, 5).map((each) => short(each, true)).join(", ")}${more}]`;
  }
  if (typeof value === "string") {
    return JSON.stringify(cut(value, 80));
  }
  if (!isObject(value)) {
    return typeof value === "bigint" ? `${value}n` : String(value);
  }
  const made = field(value, "constructor");
  const kind = typeof made === "function" ? field(made, "name") : undefined;
  return `(${typeof value === "function" ? "function" : typeof kind === "string" && kind !== "" ? kind : "object"})`;
}

function text(name, actual, expected) {
  if (name.startsWith("not")) {
    return `${name}: both are ${actual}`;
  }
  const alike = actual === expected ? ", which reads the same here but isn't" : "";
  return `${name}: got ${actual}, expected ${expected}${alike}`;
}

// The error handed to node as the message. It's never shown.
const FAILED = new Error("a comparison failed");

function shortened(compare) {
  const wrapper = function (...args) {
    const [actual, expected, message] = args;
    // Without two values node complains about the call itself. A test's own
    // error as the message is thrown as it is, so nothing is written out.
    if (args.length < 2 || message instanceof Error) {
      return compare(...args);
    }
    try {
      return compare(actual, expected, FAILED);
    } catch (error) {
      if (error !== FAILED) {
        throw error;
      }
    }
    if (!holdsElement(actual, expected)) {
      compare(...args);
      // It failed the first time, and a value that changes when it's read
      // doesn't undo that.
      throw new assert.AssertionError({ message: `${compare.name} failed, and passed when it was asked again for its text` });
    }
    const [got, wanted] = [short(actual), short(expected)];
    const says = text(compare.name, got, wanted);
    const failed = new assert.AssertionError({
      message: message === undefined ? says : `${typeof message === "string" ? message : short(message)} (${says})`,
      stackStartFn: wrapper,
    });
    // Set here because node adds both values to a message it's given together
    // with some of the operators.
    throw Object.assign(failed, { actual: got, expected: wanted, operator: compare.name });
  };
  return Object.defineProperty(wrapper, "name", { value: compare.name });
}

// assert.strict.equal is assert.strictEqual, and stays so.
const made = new Map();
for (const on of [assert, assert.strict]) {
  for (const name of COMPARISONS) {
    const compare = on[name];
    if (typeof compare === "function") {
      if (!made.has(compare)) {
        made.set(compare, shortened(compare));
      }
      on[name] = made.get(compare);
    }
  }
}
// For a file that imports a comparison by its name.
syncBuiltinESMExports();
