import { useEffect, useRef } from "react";
import { IDLE_MS, type InputEvent, type PresenceHost } from "./presence";
import type { TaskList } from "./types";

// The list of workspaces is read again by itself, again and again while the page
// shows it or something is wrong with it, and otherwise once as the person comes
// back to the window, and once when the window's sessions have all gone
// (useReadOnceEmptied). App.tsx says when. Each read has bunki-core run
// `niwa workspace list` once, so with nothing wrong and nobody coming a window
// starts none.

// WORKSPACES_AGAIN_MS is how long after one read's end the next one begins.
export const WORKSPACES_AGAIN_MS = 5000;

// INPUTS are the inputs that show a person at the window, those presence.ts
// counts. Here they count without the focus too: the wheel turns a window
// beside the one being typed in.
const INPUTS = ["keydown", "pointerdown", "wheel", "pointermove"];

// Reads is what the hook tells its timer: whether a read is out.
interface Reads {
  out(is: boolean): void;
}

// useWorkspaceReads calls read again and again while often is true, each time
// WORKSPACES_AGAIN_MS after the last read ended; reading says one is out. It
// rests while the page is hidden, and once IDLE_MS have gone by since the last
// input or focus, so a window that was left reads nothing for hours. The first
// input or focus, or the page coming back into sight, has it read at once and go
// on. A minimized window whose page doesn't count as hidden rests only after
// IDLE_MS. While often is false it reads once when the window gets the focus or
// comes back into sight, unless the last read ended less than
// WORKSPACES_AGAIN_MS ago. With no host, as in tests of other views, nothing is
// read by itself.
export function useWorkspaceReads(host: PresenceHost | undefined, often: boolean, reading: boolean, read: () => void): void {
  const latest = useRef(read);
  latest.current = read;
  const reads = useRef<Reads | null>(null);
  const rests = useRef(false);
  const out = useRef(reading);
  out.current = reading;
  // endedAt is when the last read ended.
  const endedAt = useRef(0);
  useEffect(() => {
    if (host !== undefined && !reading) {
      endedAt.current = host.now();
    }
  }, [host, reading]);

  useEffect(() => {
    if (host === undefined || often) {
      return;
    }
    const back = () => {
      // After the clock was set back, that end lies ahead, and says nothing.
      const since = host.now() - endedAt.current;
      if (!out.current && !host.hidden() && (since < 0 || since >= WORKSPACES_AGAIN_MS)) {
        latest.current();
      }
    };
    host.addEventListener("focus", back, false);
    host.addEventListener("visibilitychange", back, false);
    return () => {
      host.removeEventListener("focus", back, false);
      host.removeEventListener("visibilitychange", back, false);
    };
  }, [host, often]);

  useEffect(() => {
    if (host === undefined || !often) {
      return;
    }
    // What starts these reads is nearly always a press just now.
    let seenAt = host.now();
    let timer: unknown = null;
    let pointer: { x: number; y: number } | null = null;
    const stop = () => {
      if (timer !== null) {
        host.clearTimeout(timer);
        timer = null;
      }
    };
    // No timer runs while the page is hidden.
    const due = () => {
      timer = null;
      if (host.now() - seenAt >= IDLE_MS) {
        rests.current = true;
      } else {
        latest.current();
      }
    };
    const seen = () => {
      seenAt = host.now();
      if (rests.current && !host.hidden()) {
        rests.current = false;
        latest.current();
      }
    };
    // Chromium also sends a pointermove when the page moves under a pointer that
    // rests, so the first one only says where it is, and a script's events
    // aren't a person's.
    const onInput = (event: InputEvent) => {
      if (!event.isTrusted) {
        return;
      }
      if (event.type === "pointermove") {
        const at = { x: event.screenX ?? 0, y: event.screenY ?? 0 };
        const moved = pointer !== null && (pointer.x !== at.x || pointer.y !== at.y);
        pointer = at;
        if (!moved) {
          return;
        }
      }
      seen();
    };
    const onVisibility = () => {
      if (!host.hidden()) {
        seen();
      } else if (timer !== null) {
        stop();
        rests.current = true;
      }
    };
    reads.current = {
      out: (is) => {
        stop();
        // A read somebody asked for ends the rest, and its end starts the timer.
        // Where the last read is old, as when the form opens, it's due now.
        rests.current = !is && host.hidden();
        if (!is && !rests.current) {
          // Never longer than that, also after the clock was set back.
          const wait = endedAt.current + WORKSPACES_AGAIN_MS - host.now();
          timer = host.setTimeout(due, Math.min(WORKSPACES_AGAIN_MS, Math.max(0, wait)));
        }
      },
    };
    for (const type of INPUTS) {
      host.addEventListener(type, onInput, true);
    }
    host.addEventListener("focus", seen, false);
    host.addEventListener("visibilitychange", onVisibility, false);
    return () => {
      stop();
      reads.current = null;
      rests.current = false;
      for (const type of INPUTS) {
        host.removeEventListener(type, onInput, true);
      }
      host.removeEventListener("focus", seen, false);
      host.removeEventListener("visibilitychange", onVisibility, false);
    };
  }, [host, often]);

  // After the effect above, so the timer is there to be told.
  useEffect(() => {
    reads.current?.out(reading);
  }, [host, often, reading]);
}

// useReadOnceEmptied calls read once when list, the sessions of the workspace at
// root, holds none and the one before held some: niwa may no longer list the
// workspace, which the session list doesn't say. An empty list with a problem
// says nothing, since the sessions may still be there. While another read is out,
// which may have begun before, it waits for that one's end. In a hidden page it
// waits for the first list once the page is in sight, unless coming back has had
// the workspaces read by then.
export function useReadOnceEmptied(host: PresenceHost | undefined, list: TaskList | null, root: string | null | undefined, reading: boolean, read: () => void): void {
  const held = useRef({ root, some: false, owed: false });
  const wasReading = useRef(reading);
  useEffect(() => {
    if (held.current.root !== root) {
      held.current = { root, some: false, owed: false };
    }
    const now = held.current;
    if (reading && !wasReading.current) {
      now.owed = false;
    }
    wasReading.current = reading;
    if (typeof root !== "string" || list === null) {
      return;
    }
    if (list.tasks.length > 0) {
      now.some = true;
      now.owed = false;
    } else if (now.some && list.problems.length === 0) {
      now.some = false;
      now.owed = true;
    }
    if (now.owed && !reading && host?.hidden() !== true) {
      now.owed = false;
      read();
    }
  }, [host, list, root, reading, read]);
}
