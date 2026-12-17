// The page's font files, as the build writes them: their size, where each
// comes from (src/fonts/README.md), their licences, and the characters they
// draw against the words the page and bunki-core show. The page is built
// into a scratch folder first, so this reads what ships, not the sources.
// The tests run from ui/, as scripts/test.mjs starts them.
import { strict as assert } from "node:assert";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import ts from "typescript";
import { WORDMARK as WORDMARK_TEXT } from "../src/App";
import { woff2Characters } from "./woff2";

const FONTS = "src/fonts";
const README = join(FONTS, "README.md");
const BUILD = join(".test-build", "font-build");
const CAP = 1_000_000;
const FIELDS = ["Family", "Licence", "Upstream", "Upstream version", "Upstream SHA-256", "Tool", "Command", "Characters", "SHA-256"] as const;
// The wordmark, which only the display face draws.
const DISPLAY_FAMILY = "Shippori Mincho B1";
const WORDMARK = [0x5206, 0x5c90];

interface FontFile {
  // The name as src/fonts and the README have it, without the build's hash.
  name: string;
  data: Buffer;
}

function show(c: number): string {
  return `U+${c.toString(16).toUpperCase().padStart(4, "0")} (${String.fromCodePoint(c)})`;
}

function readmeEntries(readme: string): Map<string, Map<string, string>> {
  const entries = new Map<string, Map<string, string>>();
  let current: Map<string, string> | null = null;
  for (const line of readme.split("\n")) {
    const heading = /^### (\S+\.woff2)$/.exec(line);
    if (heading !== null && heading[1] !== undefined) {
      current = new Map();
      entries.set(heading[1], current);
      continue;
    }
    if (line.startsWith("#")) {
      current = null;
      continue;
    }
    const field = /^- ([A-Za-z0-9 -]+): (.*)$/.exec(line);
    if (current !== null && field !== null && field[1] !== undefined && field[2] !== undefined && field[2].trim() !== "") {
      current.set(field[1], field[2].trim());
    }
  }
  return entries;
}

// "U+0020-007E, U+2026" as a set of code points; null when a part isn't one.
function listedCharacters(line: string): Set<number> | null {
  const out = new Set<number>();
  for (const part of line.split(",")) {
    const m = /^U\+([0-9A-F]{4,6})(?:-([0-9A-F]{4,6}))?$/.exec(part.trim());
    if (m === null || m[1] === undefined) {
      return null;
    }
    const from = parseInt(m[1], 16);
    const to = m[2] === undefined ? from : parseInt(m[2], 16);
    if (to < from) {
      return null;
    }
    for (let c = from; c <= to; c++) {
      out.add(c);
    }
  }
  return out;
}

/**
 * Everything wrong with the built font files: one line per problem. `needed`
 * maps each character the page or bunki-core shows to the file it was found
 * in; `licences` maps a licence file's name to its text.
 */
function fontProblems(readme: string, files: FontFile[], licences: Map<string, string>, needed: Map<number, string>, cap = CAP): string[] {
  const problems: string[] = [];
  const entries = readmeEntries(readme);
  const total = files.reduce((sum, f) => sum + f.data.length, 0);
  if (total > cap) {
    problems.push(`the font files total ${total} bytes, over the ${cap} allowed`);
  }
  for (const name of entries.keys()) {
    if (!files.some((f) => f.name === name)) {
      problems.push(`${name} has an entry in the README and isn't built into the page`);
    }
  }
  for (const file of files) {
    const entry = entries.get(file.name);
    if (entry === undefined) {
      problems.push(`${file.name} is built into the page and has no entry in the README`);
      continue;
    }
    for (const field of FIELDS) {
      if (!entry.has(field)) {
        problems.push(`${file.name}: the README entry lacks its ${field} line`);
      }
    }
    const upstream = entry.get("Upstream");
    if (upstream !== undefined && !/^https:\/\/\S+$/.test(upstream)) {
      problems.push(`${file.name}: the README's Upstream line isn't an https address`);
    }
    const tool = entry.get("Tool");
    if (tool !== undefined && !/\d+\.\d+/.test(tool)) {
      problems.push(`${file.name}: the README's Tool line names no version`);
    }
    const recorded = entry.get("SHA-256");
    const actual = createHash("sha256").update(file.data).digest("hex");
    if (recorded !== undefined && recorded !== actual) {
      problems.push(`${file.name}: its SHA-256 is ${actual} and the README records ${recorded}`);
    }
    const licence = entry.get("Licence");
    if (licence !== undefined && !(licences.get(licence) ?? "").includes("SIL OPEN FONT LICENSE")) {
      problems.push(`${file.name}: the licence file ${licence} is missing or isn't the Open Font License`);
    }
    let has: Set<number>;
    try {
      has = woff2Characters(file.data);
    } catch (err) {
      problems.push(`${file.name}: ${err instanceof Error ? err.message : String(err)}`);
      continue;
    }
    const line = entry.get("Characters");
    const listed = line === undefined ? undefined : listedCharacters(line);
    if (listed === null) {
      problems.push(`${file.name}: the README's Characters line isn't a list of U+ code points and ranges`);
    } else if (listed !== undefined) {
      for (const c of has) {
        if (!listed.has(c)) {
          problems.push(`${file.name} holds ${show(c)}, which its Characters line in the README doesn't list`);
        }
      }
      for (const c of listed) {
        if (!has.has(c)) {
          problems.push(`${file.name} lacks ${show(c)}, which its Characters line in the README lists`);
        }
      }
    }
    for (const [c, where] of needed) {
      if (!has.has(c)) {
        problems.push(`${file.name} lacks ${show(c)}, which ${where} shows`);
      }
    }
    if (entry.get("Family")?.startsWith(`${DISPLAY_FAMILY},`) === true) {
      for (const c of WORDMARK) {
        if (!has.has(c)) {
          problems.push(`${file.name} lacks ${show(c)}, which the wordmark shows`);
        }
      }
    }
  }
  return problems;
}

function sourceFiles(dir: string, keep: (name: string) => boolean): string[] {
  return readdirSync(dir, { recursive: true, encoding: "utf8" })
    .filter(keep)
    .map((name) => join(dir, name))
    .sort();
}

function note(into: Map<number, string>, text: string, where: string): void {
  for (const ch of text) {
    const c = ch.codePointAt(0) ?? 0;
    // Line breaks and tabs draw no glyph.
    if (c >= 0x20 && c !== 0x7f && !into.has(c)) {
      into.set(c, where);
    }
  }
}

// The characters of every string, template and JSX text of the page's source.
function pageCharacters(into: Map<number, string>): void {
  for (const file of sourceFiles("src", (name) => name.endsWith(".ts") || name.endsWith(".tsx"))) {
    const source = ts.createSourceFile(file, readFileSync(file, "utf8"), ts.ScriptTarget.ES2022, false, ts.ScriptKind.TSX);
    const walk = (node: ts.Node): void => {
      if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node) || ts.isJsxText(node)) {
        note(into, node.text, file);
      }
      ts.forEachChild(node, walk);
    };
    walk(source);
  }
}

// The characters of one Go file's string literals: comments and rune
// literals are skipped, and a \u or \U escape counts as its character.
function goStrings(source: string): string {
  let out = "";
  let i = 0;
  while (i < source.length) {
    const two = source.slice(i, i + 2);
    const c = source[i];
    if (two === "//") {
      const end = source.indexOf("\n", i);
      i = end < 0 ? source.length : end;
    } else if (two === "/*") {
      const end = source.indexOf("*/", i + 2);
      i = end < 0 ? source.length : end + 2;
    } else if (c === "`") {
      const end = source.indexOf("`", i + 1);
      const stop = end < 0 ? source.length : end;
      out += source.slice(i + 1, stop);
      i = stop + 1;
    } else if (c === "'") {
      i += source[i + 1] === "\\" ? 2 : 1;
      const end = source.indexOf("'", i + 1);
      i = end < 0 ? source.length : end + 1;
    } else if (c === '"') {
      i++;
      while (i < source.length && source[i] !== '"' && source[i] !== "\n") {
        if (source[i] === "\\") {
          const escape = /^\\(?:u([0-9a-fA-F]{4})|U([0-9a-fA-F]{8}))/.exec(source.slice(i, i + 10));
          const hex = escape?.[1] ?? escape?.[2];
          if (escape !== null && hex !== undefined) {
            out += String.fromCodePoint(parseInt(hex, 16));
            i += escape[0].length;
          } else {
            i += 2;
          }
        } else {
          out += source[i];
          i++;
        }
      }
      i++;
    } else {
      i++;
    }
  }
  return out;
}

// The characters of every sentence bunki-core can send: its string literals.
function coreCharacters(into: Map<number, string>): void {
  for (const file of sourceFiles(join("..", "core"), (name) => name.endsWith(".go") && !name.endsWith("_test.go"))) {
    note(into, goStrings(readFileSync(file, "utf8")), file);
  }
}

const built = spawnSync(process.execPath, [join("scripts", "build.mjs"), BUILD], { encoding: "utf8" });
assert.equal(built.status, 0, `the build failed:\n${built.stdout}\n${built.stderr}`);
const assets = join(BUILD, "assets");
const files: FontFile[] = readdirSync(assets)
  .filter((name) => name.endsWith(".woff2"))
  .sort()
  .map((name) => ({ name: name.replace(/-[A-Z0-9]{8}\.woff2$/, ".woff2"), data: readFileSync(join(assets, name)) }));
const readme = readFileSync(README, "utf8");
const licences = new Map(
  readdirSync(FONTS)
    .filter((name) => name.endsWith(".txt"))
    .map((name) => [name, readFileSync(join(FONTS, name), "utf8")] as const),
);
const needed = new Map<number, string>();
pageCharacters(needed);
coreCharacters(needed);
// The scan finds the wordmark's two characters in the page's source. Only
// the wordmark shows them, and it's drawn in the display face alone, so they
// aren't asked of the other two families; the display files are still held
// to them below.
const scannedWordmark = WORDMARK.filter((c) => needed.delete(c));

function only(problems: string[], expected: RegExp[]): void {
  assert.equal(problems.length, expected.length, `expected ${expected.length} problems, got:\n${problems.join("\n")}`);
  expected.forEach((re, i) => assert.match(problems[i] ?? "", re));
}

test("the build writes the seven font files, and the stylesheet names them by path", () => {
  assert.deepEqual(
    files.map((f) => f.name),
    [
      "m-plus-1-code-400.woff2",
      "m-plus-1-code-500.woff2",
      "shippori-mincho-b1-600.woff2",
      "shippori-mincho-b1-700.woff2",
      "zen-kaku-gothic-new-400.woff2",
      "zen-kaku-gothic-new-500.woff2",
      "zen-kaku-gothic-new-700.woff2",
    ],
  );
  const sheets = readdirSync(assets).filter((name) => name.endsWith(".css"));
  assert.equal(sheets.length, 1);
  const css = readFileSync(join(assets, sheets[0] ?? ""), "utf8");
  const urls = [...css.matchAll(/url\(\s*["']?([^"')]+)["']?\s*\)/g)].map((m) => m[1] ?? "");
  // The interface face's fallback faces (fonts.css) name code files again,
  // so a file can be named more than once; the files named are still seven.
  assert.equal(new Set(urls).size, 7, `the stylesheet names ${new Set(urls).size} files, not 7`);
  const names = new Set(readdirSync(assets));
  for (const url of urls) {
    assert.match(url, /^\.\/[a-z0-9-]+-[A-Z0-9]{8}\.woff2$/, `the stylesheet loads ${url.slice(0, 40)}, which isn't a font file beside it`);
    assert.ok(names.has(url.slice(2)), `the stylesheet names ${url}, which the build didn't write`);
  }
  assert.ok(!css.includes("data:"), "the stylesheet holds a data: address");
});

// The interface face draws these as marks with no width, so a backtick sat
// on the next letter (bunki#67); fonts.css draws them from the code face.
const ZERO_WIDTH_IN_UI = [0x60, 0xa8, 0xb4, 0xb8];

test("the interface face takes the backtick and the three accents from a code file that draws them, at every weight", () => {
  const source = readFileSync("src/fonts.css", "utf8");
  const faces = [...source.matchAll(/@font-face\s*\{([^}]*)\}/g)].map((m) => m[1] ?? "");
  const value = (face: string, property: string) => new RegExp(`${property}:\\s*([^;]+);`).exec(face)?.[1]?.trim();
  const fallbacks = faces.filter((face) => value(face, "font-family") === '"Zen Kaku Gothic New"' && value(face, "unicode-range") !== undefined);
  const weights = fallbacks.map((face) => value(face, "font-weight")).sort();
  assert.deepEqual(weights, ["400", "500", "700"], "one fallback face for each weight of the interface face");
  for (const face of fallbacks) {
    assert.equal(value(face, "unicode-range"), "U+0060, U+00A8, U+00B4, U+00B8");
    const file = /url\("\.\/fonts\/([^"]+)"\)/.exec(value(face, "src") ?? "")?.[1] ?? "";
    assert.match(file, /^m-plus-1-code-\d+\.woff2$/, `the fallback at ${value(face, "font-weight")} loads ${file}`);
    const has = woff2Characters(readFileSync(join(FONTS, file)));
    for (const c of ZERO_WIDTH_IN_UI) {
      assert.ok(has.has(c), `${file} doesn't draw U+${c.toString(16).toUpperCase().padStart(4, "0")}`);
    }
  }
  // Each fallback comes after the faces it stands in front of: among faces
  // that cover the same character, the browser tries the last one first.
  const lastPlain = faces.map((face) => value(face, "font-family") === '"Zen Kaku Gothic New"' && value(face, "unicode-range") === undefined).lastIndexOf(true);
  const firstFallback = faces.findIndex((face) => fallbacks.includes(face));
  assert.ok(firstFallback > lastPlain, "the fallback faces come after the interface face's own");
});

test("the words the page and bunki-core show are found", () => {
  // The scan must really reach both: an ellipsis is in the page's source,
  // and every letter is in the core's sentences.
  assert.match(needed.get(0x2026) ?? "", /^src\//);
  assert.ok([...needed.values()].some((where) => where.startsWith(join("..", "core"))));
  assert.ok(needed.size > 80, `only ${needed.size} characters found`);
  assert.equal(goStrings('a := "x\\u2192" // "comment"\nb := `raw→` + \'"\' + "y"'), "x→raw→y");
});

test("the built font files are under the cap, match the README and draw every character shown", () => {
  assert.deepEqual(fontProblems(readme, files, licences, needed), []);
});

test("font files over the cap are reported", () => {
  const total = files.reduce((sum, f) => sum + f.data.length, 0);
  only(fontProblems(readme, files, licences, needed, total - 1), [/^the font files total \d+ bytes, over the \d+ allowed$/]);
});

test("a file whose SHA-256 differs from the README's is reported", () => {
  const changed = readme.replace("- SHA-256: 9a39", "- SHA-256: 0a39");
  assert.notEqual(changed, readme);
  only(fontProblems(changed, files, licences, needed), [/^zen-kaku-gothic-new-400\.woff2: its SHA-256 is 9a39[0-9a-f]+ and the README records 0a39/]);
});

test("a family without its licence file is reported", () => {
  const without = new Map(licences);
  assert.ok(without.delete("m-plus-1-code-OFL.txt"));
  only(fontProblems(readme, files, without, needed), [
    /^m-plus-1-code-400\.woff2: the licence file m-plus-1-code-OFL\.txt is missing/,
    /^m-plus-1-code-500\.woff2: the licence file m-plus-1-code-OFL\.txt is missing/,
  ]);
});

test("a README entry without one of its lines is reported", () => {
  for (const field of FIELDS) {
    if (field === "Characters" || field === "Family") {
      continue;
    }
    // The first entry's line for this field, whatever its value.
    const changed = readme.replace(new RegExp(`^- ${field}: .*\\n`, "m"), "");
    assert.notEqual(changed, readme);
    only(fontProblems(changed, files, licences, needed), [new RegExp(`^zen-kaku-gothic-new-400\\.woff2: the README entry lacks its ${field} line$`)]);
  }
  const noList = readme.replace(/^- Characters: .*\n/m, "");
  only(fontProblems(noList, files, licences, needed), [/^zen-kaku-gothic-new-400\.woff2: the README entry lacks its Characters line$/]);
});

test("a built file with no README entry, and an entry with no file, are reported", () => {
  const renamed = readme.replace("### zen-kaku-gothic-new-400.woff2", "### zen-kaku-gothic-new-300.woff2");
  only(fontProblems(renamed, files, licences, needed), [
    /^zen-kaku-gothic-new-300\.woff2 has an entry in the README and isn't built into the page$/,
    /^zen-kaku-gothic-new-400\.woff2 is built into the page and has no entry in the README$/,
  ]);
});

test("a character the page shows that a file doesn't draw is reported, naming both", () => {
  const more = new Map(needed);
  more.set(0x2192, "src/Example.tsx");
  const problems = fontProblems(readme, files, licences, more);
  assert.equal(problems.length, 7);
  assert.equal(problems[0], "m-plus-1-code-400.woff2 lacks U+2192 (→), which src/Example.tsx shows");
});

test("the wordmark the page shows is the two characters the display face is held to, and nothing else is set aside", () => {
  assert.deepEqual(scannedWordmark, WORDMARK, "the page's source shows both of the wordmark's characters");
  const beyond = [...WORDMARK_TEXT].map((ch) => ch.codePointAt(0) ?? 0).filter((c) => c > 0x7e);
  assert.deepEqual(beyond, WORDMARK);
  for (const file of sourceFiles("src", (name) => name.endsWith(".ts") || name.endsWith(".tsx"))) {
    const text = readFileSync(file, "utf8");
    const uses = WORDMARK.reduce((n, c) => n + text.split(String.fromCodePoint(c)).length - 1, 0);
    assert.equal(uses, file === join("src", "App.tsx") ? 2 : 0, `${file} holds the wordmark's characters ${uses} times`);
  }
});

test("the wordmark's characters are needed in the display face only", () => {
  const moved = readme.replace("- Family: M PLUS 1 Code, weight 400", `- Family: ${DISPLAY_FAMILY}, weight 400`);
  assert.notEqual(moved, readme);
  only(fontProblems(moved, files, licences, needed), [
    /^m-plus-1-code-400\.woff2 lacks U\+5206 \(分\), which the wordmark shows$/,
    /^m-plus-1-code-400\.woff2 lacks U\+5C90 \(岐\), which the wordmark shows$/,
  ]);
});

test("a character a file holds outside its README list is reported, naming both", () => {
  const shorter = readme.replace("U+2022, U+2026\n", "U+2022\n");
  assert.notEqual(shorter, readme);
  only(fontProblems(shorter, files, licences, needed), [
    /^zen-kaku-gothic-new-400\.woff2 holds U\+2026 \(…\), which its Characters line in the README doesn't list$/,
  ]);
  const longer = readme.replace("U+2022, U+2026\n", "U+2022, U+2026, U+2192\n");
  only(fontProblems(longer, files, licences, needed), [
    /^zen-kaku-gothic-new-400\.woff2 lacks U\+2192 \(→\), which its Characters line in the README lists$/,
  ]);
});
