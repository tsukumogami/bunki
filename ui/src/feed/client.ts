import type { Fetch } from "../api";
import type { Entry, Key, Line, Tail, Talk } from "../store";
import { Hub, join, keepTime, LOST_SILENT_MS, realClock, SILENCE_MS, type Clock, type FeedState, type FromHub, type ToHub } from "./hub";
import type { Shown } from "./requests";

// A window's side of the feed: it says what the window shows and gives the
// window the feed's lines, ready for its store.

// The hub asks every 5 seconds, so SILENCE_MS without a word from it means that
// its worker is gone, as the same silence means for the feed. No event a
// window can count on says so: a worker's error event is about its script. A
// worker started in its place has SPEAK_MS to answer the hello.
const SPEAK_MS = 5_000;

// Link carries what the window says to the hub.
export interface Link {
  send(message: ToHub): void;
  // again is for a worker that has gone quiet: it connects to another hub. A
  // window that runs its own already keeps that.
  again(): void;
}

// Connect makes a window's link. What the hub says goes to receive. swapped is
// called when the link goes to another hub from then on, which knows nothing
// of the window yet.
export type Connect = (receive: (message: FromHub) => void, swapped: () => void) => Link;

// WORKER_META is the name under which the page's HTML carries the worker's
// address; scripts/build.mjs writes it.
export const WORKER_META = "bunki-feed-worker";

// openLink connects to the shared worker all windows use. When that one goes
// quiet it starts the worker again, by the same address and name, so that the
// windows that notice meet in one. In a browser without shared workers, when
// the worker doesn't load, or while the one started again says nothing either,
// the window runs a hub of its own.
export function openLink(fetchFn: Fetch, address: string | null, clock: Clock = realClock): Connect {
  return (receive, swapped) => {
    let send: (message: ToHub) => void;
    // leave ends the window's part in the worker; undefined without one. own
    // is the window's own hub while it runs one, and unheard is set while a
    // worker started again hasn't spoken.
    let leave: (() => void) | undefined;
    let own: Hub | undefined;
    let unheard = false;

    // A hub in the page is told and answers later, as over a port, so that
    // neither side is called in the middle of what it's doing.
    const alone = (): void => {
      own = new Hub(fetchFn, clock);
      const said = own.join((message) => queueMicrotask(() => receive(message)));
      send = (message) => queueMicrotask(() => said(message));
    };
    const share = (at: string): void => {
      const worker = new SharedWorker(at, { type: "module", name: "bunki feed" });
      const { port } = worker;
      const post = (message: ToHub): void => port.postMessage(message);
      send = post;
      port.onmessage = (event: MessageEvent<FromHub>) => {
        unheard = false;
        // The worker was only slow. Other windows may be in it, so this one's
        // hub and its feed have no more use.
        if (own !== undefined) {
          own.stop();
          own = undefined;
          send = post;
          swapped();
        }
        receive(event.data);
      };
      leave = () => {
        port.onmessage = null;
        worker.onerror = null;
        leave = undefined;
        // It may only have been stuck, and mustn't go on counting the window.
        post({ kind: "bye" });
      };
      worker.onerror = () => {
        leave?.();
        if (own === undefined) {
          alone();
          swapped();
        }
      };
    };

    if (address === null || typeof SharedWorker === "undefined") {
      alone();
    } else {
      share(address);
    }
    return {
      send: (message) => send(message),
      again: () => {
        if (address === null || leave === undefined || own !== undefined) {
          return;
        }
        if (unheard) {
          alone();
        } else {
          unheard = true;
          leave();
          share(address);
        }
        swapped();
      },
    };
  };
}

// workerAddress is the worker's address as the page's HTML carries it.
export function workerAddress(page: Document): string | null {
  return page.querySelector(`meta[name="${WORKER_META}"]`)?.getAttribute("content") ?? null;
}

export interface ClientOptions {
  link: Connect;
  credential: string;
  shown: Shown;
  // onLine is given each line, for Store.apply. A conversation in it is whole
  // and starts where the window's part does, so its talks are always empty.
  onLine: (line: Line) => void;
  onState: (state: FeedState) => void;
  // page tells when the window's page goes away and comes back.
  page: Pick<EventTarget, "addEventListener">;
  clock?: Clock;
}

export class Client {
  private readonly link: Link;
  private readonly clock: Clock;
  private readonly credential: string;
  private readonly onLine: (line: Line) => void;
  private readonly onState: (state: FeedState) => void;

  // shown is what the window shows, with the start of the part it holds.
  private shown: Shown;
  // away is set while the page is gone.
  private away = false;

  // heard is when the hub last spoke, or when the window came to it, and quiet
  // how long it may say nothing. told is the state the window was last told.
  private heard: number;
  private quiet = SILENCE_MS;
  private told: FeedState | undefined;
  // anew is set while a hub taken in place of another hasn't said how the feed
  // is, and lostAt is when the window is told that it's lost if none has by
  // then.
  private anew = false;
  private lostAt: number | undefined;

  // talks are the conversations as the hub sent them, from the earliest start
  // of any window, and view is the open one as this window was given it.
  private readonly talks = new Map<Key, Talk>();
  private view: Talk | undefined;

  constructor(options: ClientOptions) {
    this.credential = options.credential;
    this.shown = options.shown;
    this.onLine = options.onLine;
    this.onState = options.onState;
    this.clock = options.clock ?? realClock;
    this.heard = this.clock.now();
    this.link = options.link((message) => this.receive(message), () => this.swapped());
    options.page.addEventListener("pagehide", () => {
      this.away = true;
      this.link.send({ kind: "bye" });
    });
    // A page the browser had put away and shows again is still the same page.
    options.page.addEventListener("pageshow", () => {
      if (this.away) {
        this.away = false;
        this.recount(this.clock.now());
        this.hello();
      }
    });
    this.hello();
    keepTime(this.clock, () => (this.away ? [] : [this.heard + this.quiet, this.lostAt]), (now) => this.act(now), (now) => this.recount(now));
  }

  // hello brings the window to a hub that doesn't know it, or has it start
  // over with one that does. A whole line follows.
  hello(): void {
    this.link.send({ kind: "hello", credential: this.credential, shown: this.shown });
  }

  // act does what's due.
  private act(now: number): void {
    if (this.away) {
      return;
    }
    if (this.lostAt !== undefined && this.lostAt <= now) {
      this.lostAt = undefined;
      this.tell("lost");
    }
    if (this.heard + this.quiet <= now) {
      this.link.again();
      this.heard = now;
    }
  }

  // recount starts the counts over after a time in which the window heard
  // nothing because nothing of it ran.
  private recount(now: number): void {
    this.heard = now;
    if (this.lostAt !== undefined) {
      this.lostAt = now + LOST_SILENT_MS;
    }
  }

  // swapped brings the window to the hub its link has gone over to. What it
  // shows stays, and so does the state it was told, for as long as a broken
  // feed's would.
  private swapped(): void {
    this.lostAt ??= this.told === "lost" ? undefined : this.heard + LOST_SILENT_MS;
    this.heard = this.clock.now();
    this.quiet = SPEAK_MS;
    this.anew = true;
    if (!this.away) {
      this.hello();
    }
  }

  // state takes in how the hub says the feed is. A hub that has just started
  // says connecting, which isn't news to a window that was told more.
  private state(state: FeedState): void {
    if (state !== "connecting") {
      this.anew = false;
      this.lostAt = undefined;
    } else if (this.anew && this.told !== undefined) {
      return;
    }
    this.tell(state);
  }

  private tell(state: FeedState): void {
    if (state !== this.told) {
      this.told = state;
      this.onState(state);
    }
  }

  // show says that the window shows something else. With a start and its
  // record the window holds the conversation from there: from an earlier place
  // than before, or as it was kept. Without them the start of a conversation
  // that was open already stays.
  show(shown: Shown): void {
    const before = this.shown;
    const same = shown.open !== undefined && shown.open === before.open;
    if (!same) {
      this.view = undefined;
    }
    const held = same && shown.start === undefined ? before : shown;
    this.shown = place(shown, held.start, held.record);
    this.link.send({ kind: "show", shown: this.shown });
    // Another window may have had the conversation read from there already.
    const key = this.openKey();
    const talk = key && this.talks.get(key);
    if (key !== undefined && talk !== undefined) {
      const view = this.viewOf(talk);
      if (view !== undefined) {
        this.onLine({ kind: "commit", put: { [key]: view } });
      }
    }
  }

  private receive(message: FromHub): void {
    this.heard = this.clock.now();
    this.quiet = SILENCE_MS;
    switch (message.kind) {
      case "ask":
        this.link.send({ kind: "here" });
        return;
      case "state":
        this.state(message.state);
        return;
      case "error":
        console.error(`bunki's feed: ${message.text}`);
        return;
      case "line":
        this.take(message.line);
    }
  }

  // take puts the line's conversations together and passes the line on with
  // the open one as this window shows it.
  private take(line: Line): void {
    if (line.whole === true) {
      this.talks.clear();
    }
    for (const key of line.drop ?? []) {
      this.talks.delete(key);
    }
    for (const [key, tail] of Object.entries(line.talks ?? {}) as [Key, Tail][]) {
      const talk = join(this.talks.get(key), tail);
      if (talk === undefined) {
        // The hub sends no tail that doesn't fit, so one of the two has lost
        // its place: start over.
        this.hello();
        return;
      }
      this.talks.set(key, talk);
    }
    const put: Record<string, Entry<Key>> = { ...line.put };
    const key = this.openKey();
    if (key !== undefined && line.drop?.includes(key) === true) {
      this.view = undefined;
    }
    if (key !== undefined && line.talks?.[key] !== undefined) {
      const talk = this.talks.get(key);
      const view = talk && this.viewOf(talk);
      if (view !== undefined) {
        put[key] = view;
      }
    }
    this.onLine({ ...line, put, talks: {} });
  }

  private openKey(): Key | undefined {
    return this.shown.open === undefined ? undefined : `talk/${this.shown.open}`;
  }

  // viewOf is the open conversation from the window's own start on. Another
  // window's earlier start adds nothing to what this one shows. It's what the
  // window was given last while its own start is still to be read.
  private viewOf(talk: Talk): Talk | undefined {
    const { start, record } = this.shown;
    // A conversation that can't be read has no record. The window's start is
    // good again once it can be.
    if (talk.record === undefined) {
      return (this.view = talk);
    }
    if (start === undefined || record !== talk.record) {
      return this.adopt(talk);
    }
    if (talk.start === undefined || talk.start === start) {
      return (this.view = talk);
    }
    if (talk.start < start) {
      return (this.view = { ...talk, start, earlier: true, items: from(talk.items, start) });
    }
    // The entry starts later than the window's part. When the window's start
    // had been asked for, bunki-core couldn't use it.
    return talk.asked !== undefined && talk.asked <= start ? this.adopt(talk) : this.view;
  }

  // adopt takes a conversation as it is, in place of what the window held. Its
  // start is the window's own from now on, and the hub is told, so that an
  // entry read again for this window starts there too.
  private adopt(talk: Talk): Talk {
    const shown = place(this.shown, talk.start, talk.record);
    if (shown.start !== this.shown.start || shown.record !== this.shown.record) {
      this.shown = shown;
      this.link.send({ kind: "show", shown });
    }
    return (this.view = talk);
  }
}

// place gives what a window shows with another start, or with none.
function place(shown: Shown, start: number | undefined, record: string | undefined): Shown {
  const { workspace, open } = shown;
  return {
    workspace,
    ...(open !== undefined && { open }),
    ...(start !== undefined && record !== undefined && { start, record }),
  };
}

// from drops the items ahead of the first one whose place is at or after the
// start. A line of bunki's own has no place. When every place is before the
// start, those after the last one stay.
function from(items: Talk["items"], start: number): Talk["items"] {
  const first = items.findIndex((item) => item.at !== undefined && item.at >= start);
  return items.slice(first >= 0 ? first : items.map((item) => item.at !== undefined).lastIndexOf(true) + 1);
}
