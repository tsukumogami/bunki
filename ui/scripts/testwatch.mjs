// How scripts/test.mjs sees its test processes: who started which, and how
// much memory each one holds. Everything goes by process number. Nothing here
// asks for a command line or an environment, which can hold a secret.
//
// The memory counts what the system has compressed or swapped out. What a
// failing test writes out compresses so well that the usual resident size can
// stay small while it uses up the whole computer.
import { spawnSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";

// A look that takes longer has failed.
const LOOK_MS = 3000;

function ask(command, args) {
  const run = spawnSync(command, args, {
    encoding: "utf8",
    env: { LC_ALL: "C" },
    killSignal: "SIGKILL",
    maxBuffer: 16 * 1024 * 1024,
    stdio: ["ignore", "pipe", "ignore"],
    timeout: LOOK_MS,
  });
  if (run.error !== undefined || run.status !== 0) {
    const why = run.error?.code ?? (run.signal === null ? `it ended with ${run.status}` : `it ended on ${run.signal}`);
    throw new Error(`${command} gave no answer: ${why}`);
  }
  return run.stdout;
}

// readParents reads ps's two columns, a process and the one that started it.
export function readParents(text) {
  const found = new Map();
  for (const line of text.split("\n")) {
    const m = /^\s*(\d+)\s+(\d+)\s*$/.exec(line);
    if (m !== null) found.set(Number(m[1]), Number(m[2]));
  }
  return found;
}

const UNITS = { B: 1, K: 2 ** 10, M: 2 ** 20, G: 2 ** 30, T: 2 ** 40 };

// readTop reads the MEM column of macOS's top, which is the footprint the
// kernel keeps for a process, compressed memory included.
export function readTop(text) {
  const found = new Map();
  for (const line of text.split("\n")) {
    const m = /^\s*(\d+)\*?\s+(\d+(?:\.\d+)?)([BKMGT])[+-]?\s*$/.exec(line);
    if (m !== null) found.set(Number(m[1]), Number(m[2]) * UNITS[m[3]]);
  }
  return found;
}

// readStatus reads Linux's /proc/<pid>/status: what is resident and what is
// swapped out, compressed swap included. A process that has ended and waits to
// be collected has neither.
export function readStatus(text) {
  const number = (name) => Number(new RegExp(`^${name}:\\s+(\\d+)`, "m").exec(text)?.[1] ?? 0);
  return { parent: number("PPid"), memory: (number("VmRSS") + number("VmSwap")) * 1024 };
}

function status(pid) {
  try {
    return readStatus(readFileSync(`/proc/${pid}/status`, "utf8"));
  } catch (error) {
    // It ended between the list and this read.
    if (error.code === "ENOENT" || error.code === "ESRCH") return undefined;
    throw error;
  }
}

// parents says who started each process there is.
export function parents() {
  if (process.platform !== "linux") {
    return readParents(ask("/bin/ps", ["-axo", "pid=,ppid="]));
  }
  const found = new Map();
  for (const name of readdirSync("/proc")) {
    const read = /^\d+$/.test(name) ? status(name) : undefined;
    if (read !== undefined) found.set(Number(name), read.parent);
  }
  return found;
}

// memory says how many bytes each of these processes holds. One that has ended
// is left out. This process is read along with them, and a look that doesn't
// see it has failed: its silence about the others means nothing.
export function memory(pids) {
  const all = [process.pid, ...pids];
  let found;
  if (process.platform === "linux") {
    found = new Map(all.map((pid) => [pid, status(pid)?.memory]).filter(([, bytes]) => bytes !== undefined));
  } else {
    found = readTop(ask("/usr/bin/top", ["-l", "1", "-stats", "pid,mem", ...all.flatMap((pid) => ["-pid", String(pid)])]));
  }
  if (!(found.get(process.pid) > 0)) {
    throw new Error("the memory of the test processes can't be read here");
  }
  return new Map(pids.filter((pid) => found.has(pid)).map((pid) => [pid, found.get(pid)]));
}

// under lists the processes a process started, and the ones those started.
export function under(started, pid) {
  const found = new Set([pid]);
  for (const at of found) {
    for (const [child, parent] of started) {
      if (parent === at) found.add(child);
    }
  }
  found.delete(pid);
  return [...found];
}
