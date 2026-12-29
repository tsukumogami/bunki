// The shape of the line a permission request or a question leaves in the
// conversation: it wraps, so a window too narrow for one row shows more of why
// a request was refused, and it stops after three rows, since what was asked can
// be long. In a very narrow window those rows can still end before the reason does.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { readStylesheet } from "../scripts/css.mjs";

test("an ended request's line wraps, and stops after three rows", () => {
  const style = Object.fromEntries(
    readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").flatMap((n) =>
      n.type === "rule" && n.selectors.includes(".permission-words") ? n.declarations.map((d) => [d.property, d.value]) : [],
    ),
  );
  assert.equal(style["white-space"], undefined, "the line is kept on one row");
  assert.equal(style["overflow-wrap"], "anywhere", "a long word widens the page");
  assert.deepEqual(
    [style.display, style["-webkit-box-orient"], style["-webkit-line-clamp"], style.overflow],
    ["-webkit-box", "vertical", "3", "hidden"],
    "the line isn't cut after three rows",
  );
});
