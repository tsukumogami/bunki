// Temporary (#506). Writes a copy of the installed app's test that ends with
// the Alt+F4 case, every later one skipped, so it runs after the cases before
// it as in the desktop job: in-order.mjs <from> <to>.
import { readFileSync, writeFileSync } from "node:fs";

const source = readFileSync(process.argv[2], "utf8");
const start = source.indexOf('test("a quit during niwa\'s clean-up says what bunki waits for, and closing');
const end = source.indexOf("\n});\n", start);
if (start < 0 || end < 0) {
  throw new Error("the case isn't there");
}
writeFileSync(process.argv[3], source.slice(0, end) + source.slice(end).replace(/^(\s*)test\(/gm, "$1test.skip("));
