// Tests for scripts/make-icon.mjs, run under plain Node with `npm test`: the
// two committed drawings read, the reader refuses what it can't draw, each
// size comes out at its size from the right drawing with the drawing's
// colours where they belong, the .icns holds every entry macOS reads, and
// two runs write the same bytes.
import { describe, test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { inflateSync } from "node:zlib";
import {
  drawingFor,
  ICNS_ENTRIES,
  LINUX_SIZES,
  parseSvg,
  readDrawings,
  render,
  SMALL_BELOW,
  writeIcons,
  encodePng,
} from "../scripts/make-icon.mjs";

const INDIGO = [0x17, 0x27, 0x4d];
const INK = [0xee, 0xf1, 0xf8];
const GOLD = [0xf6, 0xc4, 0x53];

function newDist(t) {
  const dist = mkdtempSync(join(tmpdir(), "bunki-icon-test-"));
  t.after(() => rmSync(dist, { recursive: true, force: true }));
  return dist;
}

// Decodes a PNG make-icon wrote (8-bit RGBA, filter 0 on every row).
function decodePng(png) {
  assert.deepEqual([...png.subarray(0, 8)], [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  let at = 8;
  let size = 0;
  const data = [];
  while (at < png.length) {
    const length = png.readUInt32BE(at);
    const type = png.toString("ascii", at + 4, at + 8);
    const body = png.subarray(at + 8, at + 8 + length);
    if (type === "IHDR") {
      size = body.readUInt32BE(0);
      assert.equal(body.readUInt32BE(4), size, "the icon isn't square");
      assert.equal(body[8], 8);
      assert.equal(body[9], 6);
    }
    if (type === "IDAT") data.push(body);
    at += 12 + length;
  }
  const rows = inflateSync(Buffer.concat(data));
  const pixels = Buffer.alloc(size * size * 4);
  for (let y = 0; y < size; y++) rows.copy(pixels, y * size * 4, y * (size * 4 + 1) + 1, (y + 1) * (size * 4 + 1));
  return { size, pixels };
}

function pixel({ size, pixels }, x, y) {
  const o = (y * size + x) * 4;
  return [...pixels.subarray(o, o + 4)];
}

function readIcns(file) {
  assert.equal(file.toString("ascii", 0, 4), "icns");
  assert.equal(file.readUInt32BE(4), file.length, "the .icns length isn't the file's");
  const entries = [];
  for (let at = 8; at < file.length; ) {
    const length = file.readUInt32BE(at + 4);
    entries.push([file.toString("ascii", at, at + 4), file.subarray(at + 8, at + length)]);
    at += length;
  }
  return entries;
}

describe("the drawings", () => {
  test("both committed drawings read, each 512 units square", () => {
    const { full, small } = readDrawings();
    assert.equal(full.size, 512);
    assert.equal(small.size, 512);
    assert.ok(full.paints.length > small.paints.length, "the full drawing should have more to it than the small one");
  });

  const svg = (body) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">${body}</svg>`;
  const refused = [
    ["an element it doesn't draw", svg('<ellipse cx="1" cy="1" rx="1" ry="1" fill="#000000"/>'), /<ellipse> isn't an element/],
    ["an attribute it doesn't draw", svg('<rect width="1" height="1" fill="#000000" opacity="0.5"/>'), /opacity isn't an attribute/],
    ["a relative path command", svg('<path d="M0 0 l10 10" fill="none" stroke="#000000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>'), /path command l/],
    ["an arc", svg('<path d="M0 0 A1 1 0 0 0 2 2" fill="#000000"/>'), /path command A/],
    ["a named colour", svg('<rect width="1" height="1" fill="red"/>'), /isn't #RRGGBB/],
    ["a shape with no fill", svg('<circle cx="1" cy="1" r="1"/>'), /has no fill/],
    ["a square stroke cap", svg('<path d="M0 0 L9 9" fill="none" stroke="#000000" stroke-width="2" stroke-linecap="butt" stroke-linejoin="round"/>'), /round/],
    ["a group", svg('<g><rect width="1" height="1" fill="#000000"/></g>'), /<g> isn't an element/],
    ["a viewBox that isn't square", '<svg viewBox="0 0 512 256"></svg>', /viewBox/],
    ["text", svg("hello"), /text outside the elements/],
  ];
  for (const [name, text, error] of refused) {
    test(`the reader refuses ${name}`, () => {
      assert.throws(() => parseSvg(text), error);
    });
  }
});

describe("the icons", () => {
  test("the small drawing is used below 64 pixels and the full one from there", () => {
    const drawings = readDrawings();
    assert.equal(SMALL_BELOW, 64);
    for (const size of [16, 24, 32, 48]) assert.equal(drawingFor(drawings, size), drawings.small);
    for (const size of [64, 128, 256, 512, 1024]) assert.equal(drawingFor(drawings, size), drawings.full);
    assert.notDeepEqual(render(drawings.small, 48), render(drawings.full, 48));
  });

  test("each Linux size is a PNG of that size, from its drawing", (t) => {
    const dist = newDist(t);
    writeIcons(dist);
    assert.deepEqual(
      readdirSync(join(dist, "icons")).sort(),
      LINUX_SIZES.map((s) => `${s}x${s}.png`).sort(),
    );
    const drawings = readDrawings();
    for (const size of LINUX_SIZES) {
      const file = readFileSync(join(dist, "icons", `${size}x${size}.png`));
      assert.equal(decodePng(file).size, size);
      assert.deepEqual(file, encodePng(render(drawingFor(drawings, size), size), size), `${size}x${size}.png isn't its drawing`);
    }
  });

  test("the 512-pixel icon has the drawing's colours where they belong", (t) => {
    const dist = newDist(t);
    writeIcons(dist);
    const icon = decodePng(readFileSync(join(dist, "icons", "512x512.png")));
    assert.deepEqual(pixel(icon, 2, 2), [0, 0, 0, 0], "the corner outside the tile should be clear");
    assert.deepEqual(pixel(icon, 450, 120), [...INDIGO, 255], "the tile should be indigo");
    assert.deepEqual(pixel(icon, 160, 112), [...INK, 255], "the root should be ink");
    assert.deepEqual(pixel(icon, 370, 300), [...INDIGO, 255], "the ring's middle should be the tile");
    assert.deepEqual(pixel(icon, 370, 330), [...INK, 255], "the ring should be ink");
    assert.deepEqual(pixel(icon, 278, 404), [...GOLD, 255], "the diamond should be gold");
  });

  test("the .icns holds every entry, each a PNG of its size with Apple's margin", (t) => {
    const dist = newDist(t);
    writeIcons(dist);
    const entries = readIcns(readFileSync(join(dist, "bunki.icns")));
    assert.deepEqual(entries.map(([type]) => type), ICNS_ENTRIES.map(([type]) => type));
    for (const [[type, png], [, size]] of entries.map((e, i) => [e, ICNS_ENTRIES[i]])) {
      const icon = decodePng(png);
      assert.equal(icon.size, size, `${type} isn't ${size} pixels`);
      const margin = Math.floor((size * 100) / 1024) - 1;
      assert.equal(pixel(icon, margin, size >> 1)[3], 0, `${type} should be clear in its margin`);
      assert.equal(pixel(icon, size >> 1, size >> 1)[3], 255, `${type} should be solid in its middle`);
    }
    const big = decodePng(entries.at(-1)[1]);
    assert.deepEqual(pixel(big, 100 + Math.round(278 * 1.609375), 100 + Math.round(404 * 1.609375)), [...GOLD, 255]);
  });

  test("two runs write the same bytes", (t) => {
    const a = newDist(t);
    const b = newDist(t);
    writeIcons(a);
    writeIcons(b);
    for (const name of LINUX_SIZES.map((s) => join("icons", `${s}x${s}.png`)).concat("bunki.icns")) {
      assert.deepEqual(readFileSync(join(a, name)), readFileSync(join(b, name)), `${name} differs between runs`);
    }
  });
});
