import { useEffect, useRef } from "react";
import { IDLE_MS, type InputEvent, type PresenceHost } from "./presence";

// The list of workspaces is read again by itself while the page shows it, in the
// title bar's menu or on the Workspaces screen, and at no other time. Each read
// has bunki-core run `niwa workspace list` once.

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

// useWorkspaceReads calls read again and again while shown is true, each time
// WORKSPACES_AGAIN_MS after the last read ended; reading says one is out. It
// rests while the page is hidden, and once IDLE_MS have gone by since the last
// input or focus, so a window that was left reads nothing for hours. The first
// input or focus, or the page coming back into sight, has it read at once and go
// on. A minimized window whose page doesn't count as hidden rests only after
// IDLE_MS. With no host, as in tests of other views, nothing is read by itself.
export function useWorkspaceReads(host: PresenceHost | undefined, shown: boolean, reading: boolean, read: () => void): void {
  const latest = useRef(read);
  latest.current = read;
  const reads = useRef<Reads | null>(null);

  useEffect(() => {
    if (host === undefined || !shown) {
      return;
    }
    // What shows the list is nearly always a press just now.
    let seenAt = host.now();
    let timer: unknown = null;
    let resting = false;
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
        resting = true;
      } else {
        latest.current();
      }
    };
    const seen = () => {
      seenAt = host.now();
      if (resting && !host.hidden()) {
        resting = false;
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
        resting = true;
      }
    };
    reads.current = {
      out: (is) => {
        stop();
        // A read somebody asked for ends the rest, and its end starts the timer.
        resting = !is && host.hidden();
        if (!is && !resting) {
          timer = host.setTimeout(due, WORKSPACES_AGAIN_MS);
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
      for (const type of INPUTS) {
        host.removeEventListener(type, onInput, true);
      }
      host.removeEventListener("focus", seen, false);
      host.removeEventListener("visibilitychange", onVisibility, false);
    };
  }, [host, shown]);

  // After the effect above, so the timer is there to be told.
  useEffect(() => {
    reads.current?.out(reading);
  }, [host, shown, reading]);
}
