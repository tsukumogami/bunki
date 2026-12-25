import type { Fetch } from "../api";
import type { Entry, Key, Line, Tail, Talk } from "../store";
import { Hub, join, type FeedState, type FromHub, type ToHub } from "./hub";
import type { Shown } from "./requests";

// A window's side of the feed: it says what the window shows and gives the
// window the feed's lines, ready for its store.

// Link carries what the window says to the hub, and what the hub says to
// receive.
export type Link = (receive: (message: FromHub) => void) => (message: ToHub) => void;

// WORKER_META is the name under which the page's HTML carries the worker's
// address; scripts/build.mjs writes it.
export const WORKER_META = "bunki-feed-worker";

// openLink connects to the shared worker all windows use. In a browser without
// shared workers, or when the worker doesn't load, the window runs a hub of
// its own. When that happens after the link was made, onSwap is called and must
// call the client's hello: the new hub knows nothing of the window yet.
export function openLink(fetchFn: Fetch, address: string | null, onSwap: () => void): Link {
  // A hub in the page is told and answers later, as over a port, so that
  // neither side is called in the middle of what it's doing.
  const own = (receive: (message: FromHub) => void): ((message: ToHub) => void) => {
    const said = new Hub(fetchFn).join((message) => queueMicrotask(() => receive(message)));
    return (message) => queueMicrotask(() => said(message));
  };
  return (receive) => {
    if (address === null || typeof SharedWorker === "undefined") {
      return own(receive);
    }
    const worker = new SharedWorker(address, { type: "module", name: "bunki feed" });
    const { port } = worker;
    let send = (message: ToHub): void => port.postMessage(message);
    port.onmessage = (event: MessageEvent<FromHub>) => receive(event.data);
    worker.onerror = () => {
      port.onmessage = null;
      worker.onerror = null;
      send = own(receive);
      onSwap();
    };
    return (message) => send(message);
  };
}

// workerAddress is the worker's address as the page's HTML carries it.
export function workerAddress(page: Document): string | null {
  return page.querySelector(`meta[name="${WORKER_META}"]`)?.getAttribute("content") ?? null;
}

export interface ClientOptions {
  link: Link;
  credential: string;
  shown: Shown;
  // onLine is given each line, for Store.apply. A conversation in it is whole
  // and starts where the window's part does, so its talks are always empty.
  onLine: (line: Line) => void;
  onState: (state: FeedState) => void;
  // page tells when the window's page goes away and comes back.
  page: Pick<EventTarget, "addEventListener">;
}

export class Client {
  private readonly send: (message: ToHub) => void;
  private readonly credential: string;
  private readonly onLine: (line: Line) => void;
  private readonly onState: (state: FeedState) => void;

  // shown is what the window shows, with the start of the part it holds.
  private shown: Shown;
  // away is set while the page is gone.
  private away = false;

  // talks are the conversations as the hub sent them, from the earliest start
  // of any window, and view is the open one as this window was given it.
  private readonly talks = new Map<Key, Talk>();
  private view: Talk | undefined;

  constructor(options: ClientOptions) {
    this.credential = options.credential;
    this.shown = options.shown;
    this.onLine = options.onLine;
    this.onState = options.onState;
    this.send = options.link((message) => this.receive(message));
    options.page.addEventListener("pagehide", () => {
      this.away = true;
      this.send({ kind: "bye" });
    });
    // A page the browser had put away and shows again is still the same page.
    options.page.addEventListener("pageshow", () => {
      if (this.away) {
        this.away = false;
        this.hello();
      }
    });
    this.hello();
  }

  // hello brings the window to a hub that doesn't know it, or has it start
  // over with one that does. A whole line follows.
  readonly hello = (): void => {
    this.send({ kind: "hello", credential: this.credential, shown: this.shown });
  };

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
    this.send({ kind: "show", shown: this.shown });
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
    switch (message.kind) {
      case "ask":
        this.send({ kind: "here" });
        return;
      case "state":
        this.onState(message.state);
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
      this.send({ kind: "show", shown });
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
