// scripts/testsetup.mjs, which the runner puts into every test file: a failed
// comparison of page elements has a short text, and no comparison changes its
// answer.
import nodeAssert, { strict as assert } from "node:assert";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { test } from "node:test";
import { copyWith } from "./runnercopy";

test("a failed comparison of elements stays short in a page drawn whole", (t) => {
  // The limits are this run's own: when the setup doesn't do its work, the
  // tests in elementerrors.tsx are ended at 1000 MB or after 30 seconds.
  const copy = copyWith(t, { "elementerrors.test.ts": `import ${JSON.stringify(resolve("test/elementerrors.tsx"))};` });
  const run = copy.run(["--memory-limit=1000", "--test-timeout=30000"]);
  assert.equal(run.status, 0, `${run.stderr}\n${run.stdout.slice(0, 4000)}`);
  // As many as elementerrors.tsx has.
  assert.match(run.stdout, /^(#|ℹ) pass 6$/m);
});

// answers compares plain values in every way node has, and says for each
// comparison whether it passed and otherwise what its error says. It's handed
// to a node of its own as text, so it uses nothing from outside itself.
function answers(assert: typeof import("node:assert")): string[] {
  const list = [1, 2];
  const pairs: [unknown, unknown][] = [
    [1, 1],
    [1, 2],
    [1, "1"],
    [0, -0],
    [NaN, NaN],
    [null, undefined],
    ["a\nb", "a\nc"],
    [list, list],
    [[1, 2], [1, 2]],
    [[1, 2], [1, "2"]],
    [{ a: 1, b: { c: 2 } }, { a: 1, b: { c: 2 } }],
    [{ a: 1, b: 2 }, { a: 1 }],
    [{ a: 1 }, { a: 1, b: undefined }],
    [new Map([["a", 1]]), new Map([["a", 2]])],
    [new Set([1]), new Set([1])],
    [new Date(0), new Date(1)],
    [/a/g, /a/i],
    [Object.create(null), {}],
  ];
  const names = ["equal", "notEqual", "strictEqual", "notStrictEqual", "deepEqual", "notDeepEqual", "deepStrictEqual", "notDeepStrictEqual", "partialDeepStrictEqual"];
  const said: string[] = [];
  for (const holder of [assert, assert.strict]) {
    for (const name of names) {
      const compare = Reflect.get(holder, name) as ((...args: unknown[]) => void) | undefined;
      // partialDeepStrictEqual came with node 22.13.
      if (compare === undefined) continue;
      for (const args of [...pairs, ...pairs.map((pair) => [...pair, "a message"]), [1], []]) {
        try {
          compare(...args);
          said.push(`${name} passed`);
        } catch (error) {
          const { code, message, operator, generatedMessage } = error as Record<string, unknown>;
          said.push(JSON.stringify([name, code, message, operator, generatedMessage]));
        }
      }
    }
  }
  return said;
}

test("comparisons of anything else answer and read as node's own", () => {
  // This process has the setup, and the other one is node alone.
  const code = `process.stdout.write(JSON.stringify((${answers.toString()})(require("node:assert"))))`;
  const run = spawnSync(process.execPath, ["-e", code], { encoding: "utf8", timeout: 30_000 });
  assert.equal(run.status, 0, run.stderr);
  const own = JSON.parse(run.stdout) as string[];
  assert.ok(own.some((line) => line.endsWith("passed")) && own.some((line) => line.includes("ERR_ASSERTION")));
  assert.deepEqual(answers(nodeAssert), own);
});

test("a comparison that failed stays failed when its values change on being read", () => {
  let reads = 0;
  const changes = { get at() { return reads++ === 0 ? 1 : 2; } };
  assert.throws(() => assert.deepStrictEqual(changes, { at: 2 }), { code: "ERR_ASSERTION" });
});
