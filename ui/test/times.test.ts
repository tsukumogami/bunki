// The one set of functions every time in the window goes through (times.ts).
// The computer's own zone is set to one with summer time, so what the page
// shows without naming a zone is read too.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

process.env.TZ = "Europe/Berlin";
const { clock, dayWords, fullWords, sameDay, timeWords } = await import("../src/times");
const { waitedWords } = await import("../src/waits");

const at = (...parts: [number, number, number, number, number]) => new Date(...parts).getTime();

test("an hour has no zero before it and a minute always two digits, in the computer's own zone", () => {
  assert.equal(clock(at(2026, 5, 1, 9, 5)), "9:05");
  assert.equal(clock(at(2026, 5, 1, 0, 0)), "0:00");
  assert.equal(clock(at(2026, 5, 1, 23, 59)), "23:59");
  assert.equal(clock(Date.parse("2026-06-01T07:12:00Z")), "9:12", "summer time isn't counted");
  assert.equal(clock(Date.parse("2026-12-01T08:12:00Z")), "9:12");
  assert.equal(clock(Date.parse("2026-12-01T08:12:00Z"), "America/New_York"), "3:12");
});

test("a day reads Today, Yesterday, then its date, with the year when it isn't this one's", () => {
  const now = at(2026, 2, 14, 12, 0);
  assert.equal(dayWords(at(2026, 2, 14, 0, 0), now), "Today, 0:00");
  assert.equal(dayWords(at(2026, 2, 13, 23, 59), now), "Yesterday, 23:59");
  assert.equal(dayWords(at(2026, 2, 12, 9, 12), now), "12 March, 9:12");
  assert.equal(dayWords(at(2025, 2, 12, 9, 12), now), "12 March 2025, 9:12");
  assert.equal(dayWords(at(2025, 11, 31, 22, 0), at(2026, 0, 1, 8, 0)), "Yesterday, 22:00", "the day before New Year's is yesterday");
});

test("the days on both sides of a change of the clocks are counted as days, not as 24 hours", () => {
  // Berlin's clocks go forward on 29 March 2026 and back on 25 October 2026.
  assert.equal(dayWords(at(2026, 2, 28, 23, 30), at(2026, 2, 29, 23, 30)), "Yesterday, 23:30");
  assert.equal(dayWords(at(2026, 2, 28, 0, 10), at(2026, 2, 30, 0, 5)), "28 March, 0:10");
  assert.equal(dayWords(at(2026, 9, 25, 0, 5), at(2026, 9, 25, 23, 55)), "Today, 0:05", "a day of 25 hours is one day");
  assert.equal(sameDay(at(2026, 9, 25, 0, 5), at(2026, 9, 25, 23, 55)), true);
  assert.equal(sameDay(at(2026, 9, 24, 23, 59), at(2026, 9, 25, 0, 0)), false);
});

test("a time in a line has its day when that isn't today, and one the page can't read shows as it came", () => {
  const now = at(2026, 11, 17, 15, 0);
  assert.equal(timeWords("2026-12-17T08:05:00Z", now), "9:05");
  assert.equal(timeWords("2026-12-16T08:05:00Z", now), "16 Dec 9:05");
  assert.equal(timeWords("soon", now), "soon");
});

test("a time in full has its date, year and seconds, in the zone it's read in", () => {
  assert.equal(fullWords("2026-12-16T08:12:00Z"), "16 December 2026, 9:12:00");
  assert.equal(fullWords("2026-12-16T23:30:05.9Z"), "17 December 2026, 0:30:05", "the day is the reader's too");
  assert.equal(fullWords("2026-01-01T03:04:59Z", "America/New_York"), "31 December 2025, 22:04:59");
  assert.equal(fullWords("soon"), "soon");
});

test("no other file of the page turns a date into a time of day itself", () => {
  for (const file of readdirSync("src", { recursive: true, encoding: "utf8" }).filter((f) => /\.tsx?$/.test(f) && f !== "times.ts")) {
    const found = /toLocale(Time|Date)String\(|to(Time|ISO)String\(|DateTimeFormat|get(UTC)?(Hours|Minutes)\(/.exec(readFileSync(join("src", file), "utf8"));
    assert.equal(found, null, `src/${file} has ${found?.[0]}`);
  }
});

test("how long something has waited, short for the page and in full for a screen reader", () => {
  const MINUTE = 60;
  const HOUR = 60 * MINUTE;
  const DAY = 24 * HOUR;
  const words = (seconds: number) => {
    const waited = waitedWords(seconds);
    return waited === undefined ? undefined : [waited.short, waited.full];
  };
  assert.deepEqual(words(59), ["now", "now"]);
  assert.deepEqual(words(-HOUR), ["now", "now"], "a time ahead of now");
  assert.deepEqual(words(MINUTE), ["1 min", "1 minute"]);
  assert.deepEqual(words(HOUR - 1), ["59 min", "59 minutes"]);
  assert.deepEqual(words(HOUR), ["1 h", "1 hour"]);
  assert.deepEqual(words(DAY - 1), ["23 h", "23 hours"]);
  assert.deepEqual(words(DAY), ["1 d", "1 day"]);
  assert.deepEqual(words(27 * DAY), ["27 d", "27 days"]);
  assert.equal(words(NaN), undefined, "a wait nobody can tell");
});
