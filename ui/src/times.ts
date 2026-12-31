import { useEffect, useState } from "react";

// Every time the page shows goes through clock, so an hour reads the same
// wherever it stands. dayWords names the day for a line of its own and for
// "since when" under the pointer; timeWords and dateWords are for a time inside
// a sentence, with the month in short; fullWords is a time with nothing left
// out. All are in the computer's own time zone unless a caller names one.

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

interface Parts {
  year: number;
  // month counts from 0.
  month: number;
  day: number;
  hour: number;
  minute: number;
  second: number;
}

const formats = new Map<string, Intl.DateTimeFormat>();

function formatOf(timeZone: string): Intl.DateTimeFormat {
  let format = formats.get(timeZone);
  if (format === undefined) {
    format = new Intl.DateTimeFormat("en-US", {
      timeZone,
      year: "numeric",
      month: "numeric",
      day: "numeric",
      hour: "numeric",
      minute: "numeric",
      second: "numeric",
      hourCycle: "h23",
    });
    formats.set(timeZone, format);
  }
  return format;
}

function partsOf(ms: number, timeZone: string | undefined): Parts {
  if (timeZone === undefined) {
    // A Date follows the computer's zone when that changes; a kept format
    // would go on in the old one.
    const at = new Date(ms);
    return { year: at.getFullYear(), month: at.getMonth(), day: at.getDate(), hour: at.getHours(), minute: at.getMinutes(), second: at.getSeconds() };
  }
  const parts = formatOf(timeZone).formatToParts(ms);
  const part = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? "0");
  return { year: part("year"), month: part("month") - 1, day: part("day"), hour: part("hour"), minute: part("minute"), second: part("second") };
}

// dayNumber counts days, so that yesterday is one less than today whatever the
// clocks did between them.
function dayNumber({ year, month, day }: Parts): number {
  return Math.round(Date.UTC(year, month, day) / 86_400_000);
}

const clockOf = (p: Parts): string => `${p.hour}:${String(p.minute).padStart(2, "0")}`;

// clock is a time of day, "9:12": 24 hours, and no zero before the hour.
export function clock(ms: number, timeZone?: string): string {
  return clockOf(partsOf(ms, timeZone));
}

// sameDay says that both times are on one day.
export function sameDay(a: number, b: number, timeZone?: string): boolean {
  return dayNumber(partsOf(a, timeZone)) === dayNumber(partsOf(b, timeZone));
}

// dayWords is a day and a time as a day's first message has them over it:
// "Today, 9:12", "Yesterday, 9:12", "12 March, 9:12", and with the year when
// it isn't this one.
export function dayWords(ms: number, now: number, timeZone?: string): string {
  const then = partsOf(ms, timeZone);
  const today = partsOf(now, timeZone);
  const ago = dayNumber(today) - dayNumber(then);
  let day = `${then.day} ${MONTHS[then.month] ?? ""}`;
  if (ago === 0) {
    day = "Today";
  } else if (ago === 1) {
    day = "Yesterday";
  } else if (then.year !== today.year) {
    day = `${day} ${then.year}`;
  }
  return `${day}, ${clockOf(then)}`;
}

const dateOf = (p: Parts): string => `${p.day} ${(MONTHS[p.month] ?? "").slice(0, 3)}`;

// dateWords is a day in a sentence, "18 Dec".
export function dateWords(ms: number, timeZone?: string): string {
  return dateOf(partsOf(ms, timeZone));
}

// timeWords is a time in a line of text: "14:30" today, "18 Dec 14:30" on
// another day. A time the page can't read shows as it came.
export function timeWords(at: string, now: number, timeZone?: string): string {
  const ms = Date.parse(at);
  if (Number.isNaN(ms)) {
    return at;
  }
  const then = partsOf(ms, timeZone);
  if (dayNumber(then) === dayNumber(partsOf(now, timeZone))) {
    return clockOf(then);
  }
  return `${dateOf(then)} ${clockOf(then)}`;
}

// fullWords is a time in full, "16 December 2026, 9:12:00". A time the page can't
// read shows as it came.
export function fullWords(at: string, timeZone?: string): string {
  const ms = Date.parse(at);
  if (Number.isNaN(ms)) {
    return at;
  }
  const then = partsOf(ms, timeZone);
  return `${then.day} ${MONTHS[then.month] ?? ""} ${then.year}, ${clockOf(then)}:${String(then.second).padStart(2, "0")}`;
}

// dayOf is the first moment of a time's day, the same number for every time of
// one day.
export function dayOf(ms: number): number {
  return new Date(ms).setHours(0, 0, 0, 0);
}

// DAY_CHECK_MS is how often a view looks whether a new day has begun. It looks
// again and again rather than once at midnight, since a computer that sleeps
// stops a timer's clock.
export const DAY_CHECK_MS = 30_000;

// useToday is a time of the current day. It changes, and draws the view again,
// only when the day does.
export function useToday(): number {
  const [today, setToday] = useState(() => Date.now());
  useEffect(() => {
    const look = () => setToday((was) => (sameDay(was, Date.now()) ? was : Date.now()));
    const timer = setInterval(look, DAY_CHECK_MS);
    return () => clearInterval(timer);
  }, []);
  return today;
}
