// Made-up calls, in the shape bunki-core gives of what a session ran.
import type { CallFact } from "../src/types";

let made = 0;

export function call(kind: CallFact["kind"], about: string, state: CallFact["state"] = "done", at?: string): CallFact {
  made++;
  return { id: `call-${made}`, kind, about, state, ...(at === undefined ? {} : { at }) };
}

function named(kind: "read" | "change", verb: string, file: string, state: CallFact["state"], at?: string): CallFact {
  return { ...call(kind, `${verb} ${file}`, state, at), files: [file], file_count: 1 };
}

export const read = (file: string, state: CallFact["state"] = "done", at?: string) => named("read", "Read", file, state, at);
export const change = (file: string, state: CallFact["state"] = "done", at?: string) => named("change", "Changed", file, state, at);
