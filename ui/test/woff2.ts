// Reads the character map of a WOFF2 file: which characters it has a glyph
// for. Only what the page's subset files need is understood (one font per
// file, cmap subtables of format 4 or 12); anything else throws, so a file
// this can't read is never taken to cover a character.
import { brotliDecompressSync } from "node:zlib";

const HEADER = 48;
// cmap is the first of WOFF2's known table tags, glyf and loca the eleventh
// and twelfth.
const CMAP = 0;
const GLYF = 10;
const LOCA = 11;
const ARBITRARY_TAG = 63;

function base128(data: Buffer, at: number): { value: number; next: number } {
  let value = 0;
  for (let i = 0; i < 5; i++) {
    const byte = data.readUInt8(at + i);
    value = value * 128 + (byte & 0x7f);
    if ((byte & 0x80) === 0) {
      return { value, next: at + i + 1 };
    }
  }
  throw new Error("a table length in the WOFF2 directory runs past five bytes");
}

function cmapTable(data: Buffer): Buffer {
  if (data.length < HEADER || data.toString("latin1", 0, 4) !== "wOF2") {
    throw new Error("not a WOFF2 file");
  }
  if (data.toString("latin1", 4, 8) === "ttcf") {
    throw new Error("a font collection, which this reader doesn't know");
  }
  const tables = data.readUInt16BE(12);
  const compressed = data.readUInt32BE(20);
  let at = HEADER;
  let offset = 0;
  let found: { offset: number; length: number } | null = null;
  for (let i = 0; i < tables; i++) {
    const flags = data.readUInt8(at);
    at += 1;
    const tag = flags & 0x3f;
    const transform = flags >> 6;
    if (tag === ARBITRARY_TAG) {
      at += 4;
    }
    const orig = base128(data, at);
    at = orig.next;
    let length = orig.value;
    // glyf and loca are transformed at version 0, every other table at any other.
    const transformed = tag === GLYF || tag === LOCA ? transform === 0 : transform !== 0;
    if (transformed) {
      const stored = base128(data, at);
      at = stored.next;
      length = stored.value;
      if (tag === CMAP) {
        throw new Error("a transformed cmap table, which this reader doesn't know");
      }
    }
    if (tag === CMAP) {
      found = { offset, length };
    }
    offset += length;
  }
  if (found === null) {
    throw new Error("no cmap table");
  }
  const stream = brotliDecompressSync(data.subarray(at, at + compressed));
  if (found.offset + found.length > stream.length) {
    throw new Error("the cmap table runs past the font's data");
  }
  return stream.subarray(found.offset, found.offset + found.length);
}

function format4(table: Buffer, at: number, into: Set<number>): void {
  const segments = table.readUInt16BE(at + 6) / 2;
  const ends = at + 14;
  const starts = ends + 2 * segments + 2;
  const deltas = starts + 2 * segments;
  const ranges = deltas + 2 * segments;
  for (let i = 0; i < segments; i++) {
    const end = table.readUInt16BE(ends + 2 * i);
    const start = table.readUInt16BE(starts + 2 * i);
    const delta = table.readUInt16BE(deltas + 2 * i);
    const range = table.readUInt16BE(ranges + 2 * i);
    for (let c = start; c <= end && c !== 0xffff; c++) {
      let glyph: number;
      if (range === 0) {
        glyph = (c + delta) & 0xffff;
      } else {
        glyph = table.readUInt16BE(ranges + 2 * i + range + 2 * (c - start));
        if (glyph !== 0) {
          glyph = (glyph + delta) & 0xffff;
        }
      }
      if (glyph !== 0) {
        into.add(c);
      }
    }
  }
}

function format12(table: Buffer, at: number, into: Set<number>): void {
  const groups = table.readUInt32BE(at + 12);
  for (let i = 0; i < groups; i++) {
    const group = at + 16 + 12 * i;
    const start = table.readUInt32BE(group);
    const end = table.readUInt32BE(group + 4);
    const glyph = table.readUInt32BE(group + 8);
    for (let c = start; c <= end; c++) {
      if (glyph + (c - start) !== 0) {
        into.add(c);
      }
    }
  }
}

/** The code points a WOFF2 file has a glyph for. */
export function woff2Characters(data: Buffer): Set<number> {
  const table = cmapTable(data);
  const into = new Set<number>();
  const subtables = table.readUInt16BE(2);
  if (subtables === 0) {
    throw new Error("a cmap table with no subtable");
  }
  for (let i = 0; i < subtables; i++) {
    const at = table.readUInt32BE(4 + 8 * i + 4);
    const format = table.readUInt16BE(at);
    if (format === 4) {
      format4(table, at, into);
    } else if (format === 12) {
      format12(table, at, into);
    } else {
      throw new Error(`a cmap subtable of format ${format}, which this reader doesn't know`);
    }
  }
  return into;
}
