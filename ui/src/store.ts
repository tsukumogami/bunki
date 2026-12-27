import { createContext, useCallback, useContext, useSyncExternalStore } from "react";
import type { Card, ConversationStatus, DispatchRole, HandOff, Held, Item, Mark, ModeDoc, NeedChoice, NeedKind, NeedsStatus, Problem, StepRun, StepsStatus, Wait, WaitDoc } from "./types";

// The page's record of what bunki-core says about sessions: entries by key,
// changed a whole commit at a time. It's outside React, and a part of the page
// subscribes to the keys it reads, so a commit redraws only the parts whose
// content it changed.

// The lines of the feed and the entries they carry, under the names
// core/internal/store gives them in JSON (reader.go and values.go), which say
// what each field means. ui/test/store.test.tsx compares the names.

// Key names an entry. What comes before the first slash says what it holds:
// a session's id follows in most, a tree's top session's in needs and raiser,
// a workspace's root in lineage. Written out, as in `session/${id}`, a key is
// checked by the compiler and tells it which entry comes back.
export type Key =
  | "list"
  | `session/${string}`
  | `talk/${string}`
  | `needs/${string}`
  | `raiser/${string}/${string}`
  | `steps/${string}`
  | `lineage/${string}`;

// Entry is what a key holds.
export type Entry<K extends Key> = K extends "list"
  ? List
  : K extends `session/${string}`
    ? Session
    : K extends `talk/${string}`
      ? Talk
      : K extends `needs/${string}`
        ? Needs
        : K extends `raiser/${string}`
          ? Raiser
          : K extends `steps/${string}`
            ? Steps
            : Lineage;

export interface Line {
  kind: "hello" | "commit" | "beat";
  feed?: string;
  seq?: number;
  whole?: boolean;
  put?: Readonly<Record<string, Entry<Key>>>;
  talks?: Readonly<Record<string, Tail>>;
  drop?: readonly Key[];
}

export interface Tail {
  head: Omit<Talk, "items">;
  keep: number;
  items: TalkItem[];
}

export interface List {
  sessions: string[];
  mode: "listing" | "records";
  problems: Problem[];
  waiting: boolean;
  out_of_date?: OutOfDate;
  stale_workspaces: StaleWorkspace[];
  held_elsewhere?: HeldSession[];
  held_unreadable?: boolean;
  requests_in_terminal?: boolean;
}

export interface HeldSession {
  id: string;
  name: string;
  held?: Held;
  held_beside?: Held;
}

export interface OutOfDate {
  since: string;
  reason: string;
}

export interface StaleWorkspace {
  root: string;
  since: string;
  reason: string;
}

export interface Session {
  id: string;
  name: string;
  created: string | null;
  agent: string;
  workspace_root: string;
  current_name?: string;
  dispatch_role?: DispatchRole;
  mark: Mark;
  wait?: Wait;
  dialog_needs?: string[];
  can_message: boolean;
  message_reason?: string;
  message_sentence?: string;
  held?: Held;
  held_beside?: Held;
  parent?: string;
  wait_answer?: WaitDoc;
  mode_answer?: ModeDoc;
  card?: Card;
  question?: Question;
  notice?: HandOff;
  closing?: Closing;
}

export interface Closing {
  time: string;
  text: string;
}

export interface Question {
  id: string;
  raised_at: string;
  questions: QuestionPart[];
  answer_in_session?: "for_record" | "stood_too_long";
}

export interface QuestionPart {
  header: string;
  text: string;
  multiple: boolean;
  options: QuestionOption[];
}

export interface QuestionOption {
  label: string;
  description: string;
  preview?: string;
}

// Talk is a session's open conversation. The feed leaves out items when there
// are none; here the list is always there.
export interface Talk {
  status: ConversationStatus;
  error?: string;
  record?: string;
  start?: number;
  asked?: number;
  earlier?: boolean;
  unlisted?: boolean;
  sent?: Sent[];
  items: TalkItem[];
}

// TalkItem is a conversation's item with its place in the record.
export interface TalkItem extends Item {
  at?: number;
}

export interface Sent {
  id: string;
  text: string;
  state: "on_its_way" | "taken" | "refused" | "unknown";
  sentence?: string;
  sent_at: string;
}

// Needs are the needs of a session's tree. The status is reading until the
// first read of them has answered. A tree that another's session joined is
// reading too, beside the needs it had. Slow says that these are some time old
// and that the read after them hasn't answered yet.
export interface Needs {
  status: NeedsStatus | "reading";
  unread: boolean;
  family_unread?: boolean;
  read_failed?: boolean;
  slow?: boolean;
  needs: Need[];
}

export interface Need {
  identity: string;
  need_kind: NeedKind;
  text: string;
  shortened: boolean;
  full_text?: string;
  notify_text: string;
  choices: NeedChoice[];
  raised_by: NeedRaiser;
  raised_at: string;
}

export interface NeedRaiser {
  name: string;
  id?: string;
}

export interface Raiser {
  wait: WaitDoc;
}

export interface Steps {
  status: StepsStatus;
  runs?: StepRun[];
}

export interface Lineage {
  status: "read" | "not_read" | "failed";
}

// Get reads an entry, undefined when there's none, or a derived value.
export interface Get {
  <K extends Key>(key: K): Entry<K> | undefined;
  <T>(derived: Derived<T>): T;
}

// Derived is a value worked out from entries and other derived values, all
// read through get and nothing else, a clock included: the store works it out
// again only when something it read this way changed. It gives plain data,
// arrays and objects of strings, numbers and booleans, which is compared by
// content. A Map or a Set is only the same when it's the same object.
//
// The function is the value's name, so it's declared once, outside the parts
// that read it; one for each session needs a useMemo or a map of its own.
export type Derived<T> = (get: Get) => T;

type Source = Key | Derived<unknown>;

interface Subscription {
  told: () => void;
}

// Outcome is what came of working out a derived value. It's the same object
// for as long as the value is equal.
type Outcome = { value: unknown } | { error: unknown };

interface Worked {
  outcome: Outcome;
  // reads are what it read, in order, each with the entry or the outcome it
  // got.
  reads: Map<Source, unknown>;
  // commit is the commit it was last seen to hold at.
  commit: number;
}

export class Store {
  // entries is replaced by a commit and never changed, so whatever reads it
  // sees a commit whole.
  private entries: ReadonlyMap<Key, Entry<Key>> = new Map();
  private commit = 0;
  private readonly worked = new WeakMap<Derived<unknown>, Worked>();
  private readonly subscriptions = new Map<Source, Set<Subscription>>();
  // due are the subscriptions still to be told.
  private readonly due = new Set<Subscription>();

  // apply takes in a line of the feed and tells whoever subscribed to
  // something it changed. It's false when the line keeps more items of a
  // conversation than there are: nothing has changed then, and the caller has
  // to ask for a whole line. A hello or a beat has no entries and changes
  // nothing.
  readonly apply = (line: Line): boolean => {
    const entries = new Map(line.whole === true ? [] : this.entries);
    for (const key of line.drop ?? []) {
      entries.delete(key);
    }
    for (const [key, value] of Object.entries(line.put ?? {}) as [Key, Entry<Key>][]) {
      entries.set(key, share(this.entries.get(key), value));
    }
    for (const [key, tail] of Object.entries(line.talks ?? {}) as [`talk/${string}`, Tail][]) {
      const held = (entries.get(key) as Talk | undefined)?.items ?? [];
      if (tail.keep > held.length) {
        return false;
      }
      const talk: Talk = { ...tail.head, items: [...held.slice(0, tail.keep), ...tail.items] };
      entries.set(key, share(this.entries.get(key), talk));
    }

    // What each source gave before is noted for all of them first: working
    // out one derived value can bring another up to date.
    const before = [...this.subscriptions].map(([source, subscribed]) => ({ source, subscribed, was: this.current(source) }));
    this.entries = entries;
    this.commit++;
    for (const { source, subscribed, was } of before) {
      if (this.current(source) !== was) {
        for (const s of subscribed) {
          this.due.add(s);
        }
      }
    }
    this.tell();
    return true;
  };

  // get reads an entry or a derived value as of the last commit. What it
  // gives is the same object until its content changes, and nobody changes it.
  // It throws what working out a derived value threw.
  readonly get: Get = (source: Source): never => {
    const got = this.current(source);
    if (typeof source === "string") {
      return got as never;
    }
    const outcome = got as Outcome;
    if ("error" in outcome) {
      throw outcome.error;
    }
    return outcome.value as never;
  };

  // subscribe has told called once after each commit that changed any of the
  // sources, until the function it gives is called.
  subscribe(sources: readonly (Key | Derived<unknown>)[], told: () => void): () => void {
    const subscription = { told };
    for (const source of sources) {
      const subscribed = this.subscriptions.get(source) ?? new Set();
      this.subscriptions.set(source, subscribed.add(subscription));
      // A derived value has to be up to date for the next commit to tell
      // whether it changed it.
      this.current(source);
    }
    return () => {
      this.due.delete(subscription);
      for (const source of sources) {
        const subscribed = this.subscriptions.get(source);
        if (subscribed?.delete(subscription) === true && subscribed.size === 0) {
          this.subscriptions.delete(source);
        }
      }
    };
  }

  // tell calls the subscriptions that are due. One of them may unsubscribe
  // another, which then isn't told, or subscribe, and reads what's there now.
  // One that applies a line has everyone still due told of both at once. An
  // error of one is reported without keeping the rest from being told.
  private tell(): void {
    for (const subscription of this.due) {
      this.due.delete(subscription);
      try {
        subscription.told();
      } catch (error) {
        queueMicrotask(() => {
          throw error;
        });
      }
    }
  }

  // current is an entry, or a derived value's outcome.
  private current(source: Source): unknown {
    return typeof source === "string" ? this.entries.get(source) : this.workOut(source);
  }

  // workOut brings a derived value up to date with the last commit when it's
  // asked for, by a render or by a commit someone subscribed for, whichever
  // comes first. It's worked out once for a commit, and not at all when what
  // it read is what it was.
  private workOut(derived: Derived<unknown>): Outcome {
    const last = this.worked.get(derived);
    if (last !== undefined) {
      if (last.commit !== this.commit && [...last.reads].every(([source, got]) => this.current(source) === got)) {
        last.commit = this.commit;
      }
      if (last.commit === this.commit) {
        return last.outcome;
      }
    }
    const reads = new Map<Source, unknown>();
    const get = ((source: Source) => {
      reads.set(source, this.current(source));
      return this.get(source as Key);
    }) as Get;
    let outcome: Outcome;
    try {
      outcome = { value: derived(get) };
    } catch (error) {
      outcome = { error };
    }
    if (last !== undefined && "value" in last.outcome && "value" in outcome) {
      const value = share(last.outcome.value, outcome.value);
      outcome = Object.is(value, last.outcome.value) ? last.outcome : { value };
    }
    this.worked.set(derived, { outcome, reads, commit: this.commit });
    return outcome;
  }
}

// share gives a value equal to next, made of as much of held as is equal: held
// itself when all of it is. So what didn't change stays the same object, down
// to one item of a conversation, and comparing with what's held already costs
// nothing for the parts that are the same object. It changes neither.
export function share<T>(held: unknown, next: T): T {
  if (Object.is(held, next)) {
    return next;
  }
  if (Array.isArray(held) && Array.isArray(next)) {
    return shareList(held, next) as T;
  }
  if (isRecord(held) && isRecord(next)) {
    return shareRecord(held, next) as T;
  }
  return next;
}

function shareRecord(held: Record<string, unknown>, next: Record<string, unknown>): Record<string, unknown> {
  const keys = Object.keys(next);
  let same = keys.length === Object.keys(held).length;
  const shared = { ...next };
  for (const key of keys) {
    shared[key] = share(held[key], next[key]);
    same &&= Object.hasOwn(held, key) && Object.is(shared[key], held[key]);
  }
  return same ? held : shared;
}

// shareList compares an element with the held one of the same name, wherever
// that stands, so items that moved along are still the ones held. One with no
// name is compared with what's at its position.
function shareList(held: readonly unknown[], next: readonly unknown[]): readonly unknown[] {
  let byName: Map<unknown, unknown> | undefined;
  const shared = next.map((part, i) => {
    const name = nameOf(part);
    if (name === undefined || nameOf(held[i]) === name) {
      return share(held[i], part);
    }
    byName ??= new Map(held.map((h) => [nameOf(h), h]));
    return share(byName.get(name), part);
  });
  const same = held.length === next.length && shared.every((part, i) => Object.is(part, held[i]));
  return same ? held : shared;
}

// nameOf is what tells a list's element from the others: an item's, a
// message's or a run's id, a need's identity, or a workspace's root.
function nameOf(part: unknown): unknown {
  return isRecord(part) ? (part.id ?? part.identity ?? part.root) : undefined;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const kind: unknown = Object.getPrototypeOf(value);
  return kind === Object.prototype || kind === null;
}

// StoreContext gives the parts of the page the store they read.
export const StoreContext = createContext<Store | null>(null);

// useEntry reads one entry and redraws the part when its content changes. The
// key may be another at each draw, as in a row that's given another session.
export function useEntry<K extends Key>(key: K): Entry<K> | undefined {
  return useSource((store) => store.get(key), key);
}

// useDerived reads a derived value and redraws the part when its content
// changes. When working it out throws, so does this, in the parts that read
// it only.
export function useDerived<T>(derived: Derived<T>): T {
  return useSource((store) => store.get(derived), derived);
}

function useSource<T>(read: (store: Store) => T, source: Source): T {
  const store = useContext(StoreContext);
  if (store === null) {
    throw new Error("a part that reads the store is drawn outside StoreContext");
  }
  const subscribe = useCallback((told: () => void) => store.subscribe([source], told), [store, source]);
  const snapshot = () => read(store);
  return useSyncExternalStore(subscribe, snapshot, snapshot);
}
