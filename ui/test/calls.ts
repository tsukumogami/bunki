// Made-up calls, in the shape bunki-core gives of what a session ran.
import type { CallFact, Item } from "../src/types";

let made = 0;

export function call(kind: CallFact["kind"], about: string, state: CallFact["state"] = "done", at?: string): CallFact {
  made++;
  return { id: `call-${made}`, kind, about, state, ...(at === undefined ? {} : { at }) };
}

// ran is a run of calls of the named tools. The calls' ids come from the run's,
// so the same run made again is equal to the first.
export function ran(id: string, ...tools: string[]): Item {
  const list = tools.map((tool, i): CallFact => ({ id: `${id}-${i}`, kind: "other", about: `Used ${tool}`, state: "done" }));
  return { id, kind: "burst", calls: tools.length, tools: [...new Set(tools)], list };
}

function named(kind: "read" | "change", verb: string, file: string, state: CallFact["state"], at?: string): CallFact {
  return { ...call(kind, `${verb} ${file}`, state, at), files: [file], file_count: 1 };
}

export const read = (file: string, state: CallFact["state"] = "done", at?: string) => named("read", "Read", file, state, at);
export const change = (file: string, state: CallFact["state"] = "done", at?: string) => named("change", "Changed", file, state, at);
