// What bunki knows about macOS's permission for its notifications, written
// without electron so `npm test` runs it under plain Node, with macOS and the
// clock handed in. Only macOS has one of these; on Linux there's none.
//
// macOS is reached through bunki's native part (main/macnotify.ts), which can
// read the state and ask for the permission. While macOS's own question is
// open a reading says refused, as after a no, so only the answer to bunki's
// own request, or a reading that says allowed, ends the question. bunki keeps
// no record of what the person answered.
import type { Gate, NotifyClock, Verdict } from "./notify.ts";

/** What macOS says when it's read; "unknown" when it gives no answer. */
export type Reading = "not_asked" | "refused" | "allowed" | "unknown";

/** macOS's permission, as the native part reaches it. Each answers once, later, or never. */
export interface MacNotify {
  read(fn: (reading: Reading) => void): void;
  ask(fn: (allowed: boolean) => void): void;
}

/**
 * What the window says about notifications: nothing (""), that macOS is
 * asking, that macOS isn't showing them, that bunki can't tell, or that a
 * refusal turned them off until bunki restarts.
 */
export type NotifyLine = "" | "asking" | "not_shown" | "cant_tell" | "off";

/** How long a reading may take before bunki goes on without it. */
export const READ_MS = 2000;

/** How long the window says macOS is asking, when no answer comes. */
export const ASKING_MS = 5 * 60_000;

export interface PermissionDeps {
  /** null when the native part couldn't be loaded. */
  mac: MacNotify | null;
  clock: NotifyClock;
  /** Called each time the line changes. */
  onLine: () => void;
  /** Called when the open question ends: true when a kept notification may show. */
  onAnswer: (show: boolean) => void;
}

/**
 * MacPermission reads macOS's state when the first workspace page has listed
 * its sessions (begin), when a bunki window comes to the front (look) and just
 * before a notification (check). It asks at most once, and only when macOS says it
 * was never asked. Nothing waits on the answer: a due notification is told to
 * keep, and a reading that doesn't come within READ_MS is gone on without.
 */
export class MacPermission implements Gate {
  private readonly deps: PermissionDeps;
  private begun = false;
  private asked = false;
  private open = false;
  private overdue = false;
  private timer: unknown = undefined;
  private state: "unread" | Exclude<Reading, "not_asked"> = "unread";
  // Readings are numbered, so one that arrives after a newer one, or that was
  // made before the answer came, changes nothing.
  private made = 0;
  private applied = 0;

  constructor(deps: PermissionDeps) {
    this.deps = deps;
  }

  get line(): NotifyLine {
    if (!this.begun) {
      return "";
    }
    if (this.open) {
      return this.overdue ? "not_shown" : "asking";
    }
    switch (this.state) {
      case "refused":
        return "not_shown";
      case "unknown":
        return "cant_tell";
      default:
        return "";
    }
  }

  /** The first workspace page is there: reads, and asks if macOS never was. Does nothing once begun. */
  begin(): void {
    if (!this.begun) {
      this.check(() => {});
    }
  }

  /** A bunki window came to the front: reads again, once begun. */
  look(): void {
    if (this.begun) {
      this.check(() => {});
    }
  }

  /**
   * Reads again and says what a due notification does. It begins too: this
   * reading may be the one that asks, and the window has to say so.
   */
  check(fn: (verdict: Verdict) => void): void {
    this.change(() => {
      this.begun = true;
    });
    const mac = this.deps.mac;
    if (mac === null) {
      this.change(() => {
        this.state = "unknown";
      });
      fn(this.verdict());
      return;
    }
    const number = ++this.made;
    let told = false;
    const tell = (): void => {
      if (!told) {
        told = true;
        this.deps.clock.clear(timer);
        fn(this.verdict());
      }
    };
    const timer = this.deps.clock.set(() => {
      this.apply(number, "unknown");
      tell();
    }, READ_MS);
    // In this order: a reading that ends the open question brings back what was
    // kept, and it has to be there before the notification hears its verdict.
    mac.read((reading) => {
      this.apply(number, reading);
      tell();
    });
  }

  /**
   * A notification failed. True when this takes care of it, by reading again;
   * false when bunki can't tell macOS's state, so the failure is all it has.
   */
  failed(): boolean {
    if (this.deps.mac === null || this.state === "unknown") {
      return false;
    }
    this.check(() => {});
    return true;
  }

  private verdict(): Verdict {
    if (this.open) {
      return "keep";
    }
    return this.state === "refused" ? "drop" : "show";
  }

  private apply(number: number, reading: Reading): void {
    if (number < this.applied) {
      return;
    }
    if (reading === "unknown") {
      // One slow reading doesn't undo what an earlier one said.
      if (this.state === "unread" && !this.open) {
        this.change(() => {
          this.state = "unknown";
        });
      }
      return;
    }
    this.applied = number;
    if (this.open) {
      if (reading === "allowed") {
        this.answered(true);
      }
      return;
    }
    if (reading === "not_asked" && !this.asked) {
      this.ask();
      return;
    }
    // Still not asked after bunki has asked: macOS shows nothing, and asking
    // again wouldn't change that.
    this.change(() => {
      this.state = reading === "not_asked" ? "refused" : reading;
    });
  }

  private ask(): void {
    this.asked = true;
    this.change(() => {
      this.open = true;
    });
    this.timer = this.deps.clock.set(() => {
      this.change(() => {
        this.overdue = true;
      });
    }, ASKING_MS);
    this.deps.mac?.ask((allowed) => {
      if (this.open) {
        this.answered(allowed);
      }
      // The answer may come long after it was given: the reading has the last word.
      this.check(() => {});
    });
  }

  private answered(allowed: boolean): void {
    this.deps.clock.clear(this.timer);
    this.applied = this.made + 1;
    this.made = this.applied;
    this.change(() => {
      this.open = false;
      this.state = allowed ? "allowed" : "refused";
    });
    this.deps.onAnswer(allowed);
  }

  private change(make: () => void): void {
    const was = this.line;
    make();
    if (this.line !== was) {
      this.deps.onLine();
    }
  }
}
