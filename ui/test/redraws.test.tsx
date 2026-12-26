// The redraw count: off unless the window asks for it, and there in a release
// build too.
import { strict as assert } from "node:assert";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test, type TestContext } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import * as esbuild from "esbuild";
import { act, memo } from "react";
import { countRedraws, REDRAWS_KEY, useRedrawCount, type Redraws } from "../src/redraws";
import { installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

interface Window {
  localStorage: Pick<Storage, "getItem">;
  bunkiRedraws?: () => Redraws;
}

function windowWith(stored: string | null): Window {
  return { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? stored : null) } };
}

const Row = memo(({ id, text }: { id: string; text: string }) => {
  useRedrawCount("row", id);
  return <p>{text}</p>;
});

const Top = memo(() => {
  useRedrawCount("top");
  return null;
});

function draw(t: TestContext): (a: string, b: string) => void {
  const root = createRoot(dom.document.createElement("div") as unknown as HTMLElement);
  t.after(() => act(() => root.unmount()));
  return (a, b) =>
    act(() =>
      root.render(
        <>
          <Top />
          <Row id="a" text={a} />
          <Row id="b" text={b} />
        </>,
      ),
    );
}

test("switched on, it counts each part's draws by what the part shows", (t) => {
  const window = windowWith("1");
  countRedraws(window);
  const show = draw(t);
  show("1", "1");
  assert.deepEqual(window.bunkiRedraws?.(), { top: { "": 1 }, row: { a: 1, b: 1 } });
  show("2", "1");
  show("3", "1");
  assert.deepEqual(window.bunkiRedraws?.(), { top: { "": 1 }, row: { a: 3, b: 1 } });
});

test("off, it defines nothing on the window and the hook does nothing", (t) => {
  const throwing: Window = {
    get localStorage(): never {
      throw new Error("storage is blocked");
    },
  };
  const on = windowWith("1");
  countRedraws(on);
  for (const [what, window] of [["nothing stored", windowWith(null)], ["another value", windowWith("true")], ["storage that throws", throwing]] as const) {
    countRedraws(window);
    assert.equal("bunkiRedraws" in window, false, what);
    // A hook that did anything would throw here, outside a draw.
    assert.doesNotThrow(() => useRedrawCount("row", "a"), what);
    const show = draw(t);
    show("1", "1");
    show("2", "1");
  }
  assert.deepEqual(on.bunkiRedraws?.(), {});
});

// The page has no part that counts yet, so this builds a page of its own the
// way scripts/build.mjs builds bunki's, with React's release build in it.
test("a release build can have it switched on, and is read from the page", async (t) => {
  const ui = join(dirname(fileURLToPath(import.meta.url)), "..");
  const out = mkdtempSync(join(tmpdir(), "bunki-redraws-"));
  t.after(() => rmSync(out, { recursive: true, force: true }));
  const page = `
    import { createElement, memo } from "react";
    import { flushSync } from "react-dom";
    import { createRoot } from "react-dom/client";
    import { countRedraws, useRedrawCount } from "./src/redraws";
    const Row = memo(({ id, text }) => { useRedrawCount("row", id); return createElement("p", null, text); });
    export function run(window, container, texts) {
      countRedraws(window);
      const root = createRoot(container);
      for (const text of texts) {
        flushSync(() => root.render([createElement(Row, { key: "a", id: "a", text }), createElement(Row, { key: "b", id: "b", text: "same" })]));
      }
      flushSync(() => root.unmount());
    }`;
  const built = await esbuild.build({
    stdin: { contents: page, resolveDir: ui, loader: "tsx" },
    outfile: join(out, "page.mjs"),
    bundle: true,
    minify: true,
    format: "esm",
    target: "es2022",
    jsx: "automatic",
    define: { "process.env.NODE_ENV": '"production"' },
    metafile: true,
  });
  const inputs = Object.keys(built.metafile.inputs);
  assert.ok(inputs.some((f) => f.endsWith("react-dom-client.production.js")) && !inputs.some((f) => f.includes("development")), inputs.join(" "));
  const { run } = (await import(pathToFileURL(join(out, "page.mjs")).href)) as { run: (window: Window, container: unknown, texts: string[]) => void };
  const on = windowWith("1");
  run(on, dom.document.createElement("div"), ["1", "2", "2", "3"]);
  assert.deepEqual(on.bunkiRedraws?.(), { row: { a: 3, b: 1 } });
  const off = windowWith(null);
  run(off, dom.document.createElement("div"), ["1", "2"]);
  assert.equal("bunkiRedraws" in off, false);
});
