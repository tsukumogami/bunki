// The tests of scripts/testsetup.mjs on a page drawn whole.
// shorterrors.test.ts runs this file through a copy of the runner with a low
// memory limit and a short time limit: without the setup, the first failed
// comparison here uses up all memory.
import nodeAssert from "node:assert";
import { test } from "node:test";
import { inspect } from "node:util";
import { FakeEvent, type FakeElement } from "./dom";
import { one, withPage } from "./framepage";

type Compare = (actual: unknown, expected: unknown, message?: string | Error) => void;
const ok: typeof nodeAssert.ok = nodeAssert.ok;

// Each comparison, from the loose assert and from the strict one.
const NAMES = ["equal", "strictEqual", "deepEqual", "deepStrictEqual", "partialDeepStrictEqual"];
const NOT_NAMES = ["notEqual", "notStrictEqual", "notDeepEqual", "notDeepStrictEqual"];
function each(names: string[], run: (compare: Compare, name: string) => void): void {
  for (const [from, holder] of [["assert", nodeAssert], ["assert.strict", nodeAssert.strict]] as const) {
    for (const name of names) {
      const compare = Reflect.get(holder, name) as Compare | undefined;
      // partialDeepStrictEqual came with node 22.13.
      ok(compare !== undefined || name === "partialDeepStrictEqual", `${from}.${name} is there`);
      if (compare !== undefined) run(compare, `${from}.${name}`);
    }
  }
}

// failure runs a comparison that has to fail and gives its error, which has to
// be node's kind of error and short however it's printed.
function failure(what: string, run: () => void): nodeAssert.AssertionError {
  let error: unknown;
  try {
    run();
  } catch (thrown) {
    error = thrown;
  }
  ok(error !== undefined, `${what} passed`);
  ok(error instanceof nodeAssert.AssertionError, `${what} failed with another kind of error`);
  ok(error.message.length < 400, `${what} says ${error.message.length} characters`);
  ok(typeof error.actual === "string" && typeof error.expected === "string", `${what} carries the values themselves`);
  ok(inspect(error).length < 4000, `${what} prints as ${inspect(error).length} characters`);
  return error;
}

const says = (error: Error, text: string) => ok(error.message.includes(text), `the error says: ${error.message}`);

async function drawn(run: (main: FakeElement, tasks: FakeElement) => void): Promise<void> {
  await withPage({ width: 1600 }, async (page) => run(one(page.root, "main"), one(page.root, "tasks")));
}

test("a failed comparison of two elements names both", () =>
  drawn((main, tasks) => {
    each(NAMES, (compare, name) => {
      const error = failure(name, () => compare(main, tasks));
      says(error, `got <${main.localName} class=${JSON.stringify(main.getAttribute("class"))}>`);
      says(error, `expected <${tasks.localName} class=${JSON.stringify(tasks.getAttribute("class"))}>`);
      ok(error.stack?.includes("elementerrors"), "the error points at the test");
    });
  }));

test("a failed not comparison names the element", () =>
  drawn((main) => {
    each(NOT_NAMES, (compare, name) => says(failure(name, () => compare(main, main)), `both are <${main.localName} class=`));
  }));

test("a failed comparison of values that hold elements is as short", () =>
  drawn((main, tasks) => {
    const click = new FakeEvent("click");
    click.target = main;
    const pairs: [string, unknown, unknown][] = [
      ["lists", [main], [tasks]],
      ["a long list", Array.from({ length: 500 }, () => main), [tasks]],
      ["lists in lists", [[main]], [[tasks]]],
      ["objects", { at: main }, { at: tasks }],
      ["objects with getters", { get at() { return main; } }, { get at() { return tasks; } }],
      ["maps", new Map([["at", main]]), new Map([["at", tasks]])],
      ["sets", new Set([main]), new Set([tasks])],
      ["an event", click, new FakeEvent("click")],
      ["an element and null", main, null],
      ["nothing and an element", undefined, main],
      ["the document and an element", main.ownerDocument, main],
    ];
    for (const [what, a, b] of pairs) {
      each(NAMES, (compare, name) => failure(`${name} on ${what}`, () => compare(a, b)));
      const same = a ?? b;
      each(NOT_NAMES, (compare, name) => failure(`${name} on ${what}`, () => compare(same, same)));
    }
  }));

test("a test's own message comes first, and its own error is thrown as it is", () =>
  drawn((main, tasks) => {
    each(NAMES, (compare, name) => {
      const error = failure(name, () => compare(main, tasks, "the focus stayed"));
      ok(error.message.startsWith("the focus stayed ("), error.message);
      const own = new Error("mine");
      let thrown: unknown;
      try {
        compare(main, tasks, own);
      } catch (e) {
        thrown = e;
      }
      ok(thrown === own, `${name} threw another error`);
    });
  }));

test("an element compared with itself passes, and two different ones pass a not comparison", () =>
  drawn((main, tasks) => {
    each(NAMES, (compare) => compare(main, main));
    each(NAMES.slice(2), (compare) => compare([main, { at: tasks }], [main, { at: tasks }]));
    each(NOT_NAMES, (compare) => compare(main, tasks));
  }));

test("two different elements that look the same stay different", () =>
  drawn((main) => {
    const document = main.ownerDocument;
    ok(document !== null);
    const alike = (parent: string) => {
      const above = document.createElement(parent);
      const e = document.createElement("li");
      e.setAttribute("class", "row");
      above.appendChild(e);
      return e;
    };
    // The same all the way up: not one element, but deeply equal, as node has
    // always had it.
    const [a, b] = [alike("ul"), alike("ul")];
    each(["strictEqual"], (compare, name) =>
      says(failure(name, () => compare(a, b)), 'got <li class="row">, expected <li class="row">, which reads the same here but isn\'t'),
    );
    each(["deepStrictEqual"], (compare) => compare(a, b));
    // Only what is above them differs, so a comparison that left out the links
    // would call them equal.
    const c = alike("ol");
    each(["strictEqual", "deepEqual", "deepStrictEqual"], (compare, name) => failure(name, () => compare(a, c)));
    each(["notStrictEqual", "notDeepEqual", "notDeepStrictEqual"], (compare) => compare(a, c));
  }));
