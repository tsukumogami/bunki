// The words and lengths the permission card, the hand-off notice and the
// Waiting mark put on the page. Reads the sources as text, with node's own
// modules only, so it runs bundled under .test-build/ and straight from
// test/ alike: both sit one folder under ui/.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const src = (name: string) => readFileSync(new URL(`../src/${name}`, import.meta.url), "utf8");

test("the permission, message box and hand-off sentences are the agreed ones", () => {
  const want: Record<string, string[]> = {
    "HandOffNotice.tsx": [
      "This session is waiting on a permission request.",
      "This session is waiting on a question.",
      "This session is waiting on a dialog.",
      "Answer it in the session's own terminal.",
    ],
    "MessageBox.tsx": ["Send when this turn ends. It's waiting on you.", "Sending declines the request.", "Sending turns the question down."],
    "PermissionCard.tsx": ["This session is no longer listed."],
    "TaskList.tsx": ["bunki can't receive permission requests right now, so each session's requests stay in its own terminal."],
  };
  const missing = Object.entries(want).flatMap(([file, sentences]) =>
    sentences.filter((s) => !src(file).includes(`"${s}"`)).map((s) => `${file}: ${s}`),
  );
  assert.deepEqual(missing, [], "the page strings say session not task");
});

test("the Waiting mark, the card, its line and the hand-off notice space on tokens", () => {
  const css = src("styles.css");
  const owned = /^\.(mark-asks|mark-knock|permission-line|permission-card|hand-off)\b/;
  // The lengths lint-css.mjs lets by for a reason of their own, matched whole.
  const listed = JSON.parse(readFileSync(new URL("../css-exceptions.json", import.meta.url), "utf8")) as {
    exceptions: { selector: string; property: string; value: string }[];
  };
  const lengths = /^\s*(margin(-\w+)?|padding(-\w+)?|gap|border-radius)\s*:\s*([^;]+);/;
  const raw: string[] = [];
  let selector = "";
  for (const line of css.split("\n")) {
    if (line.includes("{")) {
      selector = line.slice(0, line.indexOf("{")).trim();
      continue;
    }
    const m = lengths.exec(line);
    if (m === null || !owned.test(selector)) {
      continue;
    }
    const bad = m[4]
      .trim()
      .split(/\s+/)
      .filter((v) => v !== "0" && !/^var\(--(s|r)-\d\)$/.test(v));
    const allowed = listed.exceptions.some((e) => e.selector === selector && e.property === m[1] && e.value === m[4].trim());
    if (bad.length > 0 && !allowed) {
      raw.push(`${selector} ${m[1]}: ${m[4].trim()}`);
    }
  }
  assert.deepEqual(raw, [], "the branch CSS lengths are not on tokens");
});
