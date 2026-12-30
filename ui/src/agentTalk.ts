import { browserView, type PageView } from "./agents";
import { getAgentConversation, type AgentConversationResult, type AgentWindow, type Fetch } from "./api";
import { keepItems } from "./conversationParts";
import { realClock, type Clock } from "./poller";
import type { AgentConversation, Item } from "./types";

// TALK_POLL_MS is how often an opened agent's conversation is read, from one
// start to the next, so what's recorded shows within 2 seconds.
export const TALK_POLL_MS = 1500;

// TALK_RETRY_MS is how long after a busy answer (503) a read is asked again.
export const TALK_RETRY_MS = 400;

// MOST_BUSY is how many busy answers in a row say nothing yet. The next one
// counts as a failed read.
const MOST_BUSY = 3;

// MOST_ITEMS is the largest window the core gives (MaxWindow).
const MOST_ITEMS = 500;

// FirstAsk is what the agent was asked at its start. further says it's further
// back than the page has read, and none that the record starts with something
// else.
export type FirstAsk = { kind: "known"; text: string } | { kind: "reading" | "further" | "none" };

// Talk is what the page holds of an agent's conversation. items are the ones it
// has read, oldest first, without the first ask, and null until the core gave
// some. earlier says the record holds more before them. trouble is what the last
// read said when it brought no conversation: gone, that the core has no such agent;
// nothing, that there's no record; unreadable, that it can't tell.
export interface Talk {
  items: Item[] | null;
  first: FirstAsk;
  earlier: boolean;
  earlierState: "idle" | "loading" | "failed";
  trouble: "gone" | "nothing" | "unreadable" | null;
}

// Again is what came of reading the held window again: whether that worked, and
// the items it brought.
export interface Again {
  ok: boolean;
  items: readonly Item[];
}

const NOT_READ: Again = { ok: false, items: [] };

const EMPTY: Talk = { items: null, first: { kind: "reading" }, earlier: false, earlierState: "idle", trouble: null };

// firstOf reads the first ask out of items that begin at the record's start.
function firstOf(items: readonly Item[]): FirstAsk {
  const [item] = items;
  return item?.kind === "asked" ? { kind: "known", text: item.text ?? "" } : { kind: "none" };
}

// AgentTalk reads the conversation of one agent for as long as something
// watches it and the window can be seen. It polls one window, from its start to
// the record's end, so the window only grows. Earlier messages puts the ones
// before it in front, and the polls go on from there: a call at work in them is
// read again too. An answer that starts elsewhere than asked is the core's latest
// window, after the record was replaced, and takes the place of everything held.
//
// The core reads two of these at once. The polls take one place, and the other is
// for Earlier messages and the look for the first ask, which gives way to it.
export class AgentTalk {
  private held: Talk = EMPTY;
  private window: AgentConversation | null = null;
  private first: FirstAsk = EMPTY.first;
  private earlierState: Talk["earlierState"] = "idle";
  private trouble: Talk["trouble"] = null;

  private readonly watchers = new Set<() => void>();
  private unlisten: (() => void) | undefined;
  private poll: AbortController | undefined;
  private side: AbortController | undefined;
  private timer: unknown;
  private due = false;
  private busy = 0;
  private refused = false;
  private ended = false;
  private asking: { answer: Promise<Again>; tell: (r: Again) => void } | undefined;

  constructor(
    private readonly fetchFn: Fetch,
    private readonly session: string,
    private readonly agent: string,
    private readonly onRefused: () => void = () => {},
    private readonly view: PageView = browserView,
    private readonly clock: Clock = realClock,
  ) {}

  // watch reads until the function it returns is called, and calls fn when what's
  // held changes.
  readonly watch = (fn: () => void): (() => void) => {
    const watcher = () => fn();
    this.watchers.add(watcher);
    this.unlisten ??= this.view.onChange(this.run);
    this.run();
    return () => {
      this.watchers.delete(watcher);
      if (this.watchers.size === 0) {
        this.unlisten?.();
        this.unlisten = undefined;
        this.run();
      }
    };
  };

  readonly get = (): Talk => this.held;

  // again reads the held window now rather than at the next poll, and says what
  // came. The core then knows the calls in it again. A request joins the read
  // that's under way, and none is made again because of its answer. While nothing
  // is read, with nobody watching or the window hidden, it says at once that it
  // didn't work. Nothing on the page calls it yet: it's for the Output tab (#599).
  readonly again = (): Promise<Again> => {
    if (!this.reading()) {
      return Promise.resolve(NOT_READ);
    }
    if (this.asking === undefined) {
      let tell: (r: Again) => void = () => {};
      const answer = new Promise<Again>((resolve) => (tell = resolve));
      this.asking = { answer, tell };
      if (this.poll === undefined) {
        this.next();
      }
      return answer;
    }
    return this.asking.answer;
  };

  // end stops every read for good, whoever still watches.
  end(): void {
    this.ended = true;
    this.run();
  }

  // loadEarlier reads the window before the earliest one held. A press while one
  // is on its way does nothing.
  readonly loadEarlier = (): void => {
    const before = this.window?.start;
    if (this.earlierState === "loading" || before === undefined || !this.reading()) {
      return;
    }
    this.earlierState = "loading";
    this.tell();
    void this.readBefore({ before }).then((doc) => {
      if (doc === undefined) {
        return;
      }
      if (doc === null) {
        this.earlierState = "failed";
      } else if (doc.end === before && doc.start !== undefined) {
        this.earlierState = "idle";
        this.window = { ...doc, items: [...doc.items, ...(this.window?.items ?? [])] };
      } else {
        this.replace(doc);
      }
      this.tell();
      this.findFirst();
    });
  };

  private reading(): boolean {
    return this.watchers.size > 0 && !this.view.hidden() && !this.refused && !this.ended;
  }

  // run reads while it should, and otherwise ends every read and timer.
  private readonly run = () => {
    if (this.reading()) {
      if (this.poll === undefined && this.timer === undefined) {
        this.next();
      }
      return;
    }
    this.poll?.abort();
    this.poll = undefined;
    this.endSide();
    this.clock.clear(this.timer);
    this.timer = undefined;
    this.due = false;
    this.busy = 0;
    this.answer(NOT_READ);
  };

  private answer(r: Again): void {
    const { asking } = this;
    this.asking = undefined;
    asking?.tell(r);
  }

  // endSide ends the read before the window. An Earlier messages that was
  // waiting for it can be pressed again.
  private endSide(): void {
    this.side?.abort();
    this.side = undefined;
    if (this.earlierState === "loading") {
      this.earlierState = "idle";
      this.tell();
    }
  }

  // next starts a poll, and the next one TALK_POLL_MS later or, when this one
  // takes longer, as it ends.
  private next(): void {
    this.wait(TALK_POLL_MS);
    const own = new AbortController();
    this.poll = own;
    const from = this.window?.start;
    void this.read(from === undefined ? {} : { from }, own.signal).then((r) => {
      if (this.poll !== own) {
        return;
      }
      this.poll = undefined;
      if (!r.ok && r.reason === "busy" && this.busy < MOST_BUSY) {
        this.busy++;
        this.wait(TALK_RETRY_MS);
        return;
      }
      this.busy = 0;
      this.take(r, from);
      this.answer(r.ok && r.value.status === "ok" ? { ok: true, items: r.value.items } : NOT_READ);
      if (this.due && this.reading()) {
        this.next();
      }
    });
  }

  private wait(ms: number): void {
    this.clock.clear(this.timer);
    this.due = false;
    this.timer = this.clock.set(() => {
      this.timer = undefined;
      if (this.poll === undefined) {
        this.next();
      } else {
        this.due = true;
      }
    }, ms);
  }

  private async read(window: AgentWindow, signal: AbortSignal): Promise<AgentConversationResult> {
    try {
      return await getAgentConversation(this.fetchFn, this.session, this.agent, window, signal);
    } catch {
      return { ok: false, reason: "failed" };
    }
  }

  private take(r: AgentConversationResult, from: string | undefined): void {
    if (!r.ok) {
      if (r.reason === "refused") {
        this.refuse();
        return;
      }
      this.trouble = r.reason === "gone" ? "gone" : "unreadable";
    } else if (r.value.status !== "ok") {
      this.trouble = r.value.status === "nothing_recorded" ? "nothing" : "unreadable";
    } else {
      this.trouble = null;
      if (from !== undefined && r.value.start !== from) {
        this.replace(r.value);
      } else if (from === this.window?.start) {
        this.window = r.value;
      }
      // Any other answer was asked for before earlier messages came in front.
      // The next poll reads from where those start.
    }
    this.tell();
    this.findFirst();
  }

  private refuse(): void {
    this.refused = true;
    this.run();
    this.onRefused();
  }

  // replace holds the core's latest window in place of everything.
  private replace(doc: AgentConversation): void {
    this.side?.abort();
    this.side = undefined;
    this.window = doc;
    this.first = EMPTY.first;
    this.earlierState = "idle";
  }

  // findFirst looks for the first ask once, in the largest window before the
  // earliest one held. A read that fails is asked again after the next poll.
  private findFirst(): void {
    const before = this.window?.start;
    if (this.first.kind !== "reading" || this.side !== undefined || before === undefined || this.trouble !== null || !this.reading()) {
      return;
    }
    void this.readBefore({ before, limit: MOST_ITEMS }).then((doc) => {
      if (doc !== undefined && doc !== null && doc.end === before) {
        this.first = doc.earlier === true ? { kind: "further" } : firstOf(doc.items);
        this.tell();
      }
    });
  }

  // readBefore reads in the second place, and ends what's being read there. It
  // answers null for a read that failed and undefined for one that was ended.
  private async readBefore(window: AgentWindow): Promise<AgentConversation | null | undefined> {
    this.side?.abort();
    const own = new AbortController();
    this.side = own;
    let r = await this.read(window, own.signal);
    for (let i = 0; i < MOST_BUSY && this.side === own && !r.ok && r.reason === "busy"; i++) {
      await new Promise<void>((resolve) => this.clock.set(resolve, TALK_RETRY_MS));
      if (this.side === own) {
        r = await this.read(window, own.signal);
      }
    }
    if (this.side !== own) {
      return undefined;
    }
    this.side = undefined;
    if (!r.ok && r.reason === "refused") {
      this.refuse();
      return undefined;
    }
    return r.ok && r.value.status === "ok" ? r.value : null;
  }

  // tell works out what's held and calls the watchers when it changed. An item
  // that didn't change stays the same object, so the view draws only the others.
  private tell(): void {
    let items: Item[] | null = null;
    const earlier = this.window?.earlier === true;
    if (this.window !== null) {
      ({ items } = this.window);
      if (!earlier) {
        this.first = items.length === 0 ? EMPTY.first : firstOf(items);
        items = this.first.kind === "known" ? items.slice(1) : items;
      }
      items = keepItems(this.held.items ?? [], items);
    }
    const { items: was, ...rest } = this.held;
    const now = { first: this.first, earlier, earlierState: this.earlierState, trouble: this.trouble };
    if (items !== was || JSON.stringify(now) !== JSON.stringify(rest)) {
      this.held = { items, ...now };
      this.watchers.forEach((w) => w());
    }
  }
}

// TalkReads is what the views need of an AgentTalk.
export type TalkReads = Pick<AgentTalk, "watch" | "get" | "loadEarlier" | "again">;

const keyOf = (session: string, agent: string) => JSON.stringify([session, agent]);

// OneTalk holds the AgentTalk of the opened agent, so that what shows the agent
// and what shows a call of it read through the same one, and what was read is
// there when the agent shows again. It reads only while something watches it.
// keepTo ends every other one, so one at most lives once an agent is opened. of
// ends none, since it's called while the page is drawn.
export class OneTalk {
  private readonly held = new Map<string, AgentTalk>();

  constructor(private readonly make: (session: string, agent: string) => AgentTalk) {}

  readonly of = (session: string, agent: string): AgentTalk => {
    const key = keyOf(session, agent);
    const talk = this.held.get(key) ?? this.make(session, agent);
    this.held.set(key, talk);
    return talk;
  };

  // keepTo ends all but the one of this agent, or all when none is opened.
  keepTo(session: string | null, agent: string | undefined): void {
    const kept = session === null || agent === undefined ? undefined : keyOf(session, agent);
    for (const [key, talk] of this.held) {
      if (key !== kept) {
        this.held.delete(key);
        talk.end();
      }
    }
  }
}
