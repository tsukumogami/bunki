import { useEffect, useRef, useState, type RefObject } from "react";
import type { AskStates } from "./askStates";
import { itemKey } from "./Band";
import type { Conversation } from "./types";
import type { WaitingCard } from "./waitingCount";
import { waitOf } from "./WaitingTrees";

// The order of the Waiting screen's cards. It's set when the screen opens and
// kept until it's opened again, so no card moves while the person reads.

// ORDER_WAIT_MS is how long after the screen opens the order may still be
// settled. The list says who has a permission request, and only that session's
// conversation says since when, which the page reads once the screen is open.
export const ORDER_WAIT_MS = 1000;

type Conversations = ReadonlyMap<string, Conversation>;

const idOf = (card: WaitingCard) => card.session.task.id;

// waitedFor is how many seconds a card's session has waited: since the oldest
// of its questions, or since its permission request was raised. It's NaN when
// that can't be told: the conversation isn't read yet, or the session is stopped
// on something else.
export function waitedFor({ session, items }: WaitingCard, conversations: Conversations, now: number): number {
  const spans = items.map(({ item }) => {
    const raised = conversations.get(session.task.id)?.card?.raised_at;
    return item.kind === "need" ? item.need.age_seconds : raised === undefined ? NaN : (now - Date.parse(raised)) / 1000;
  });
  const known = spans.filter((s) => Number.isFinite(s));
  return known.length === 0 ? NaN : Math.max(...known);
}

// answeredHere says a card holds a permission request, which is answered on
// the screen itself, as the list says it before any conversation is read.
function answeredHere({ items }: WaitingCard): boolean {
  return items.some(({ item }) => waitOf(item)?.task.wait?.card === true);
}

// sorted puts the cards answered on the screen first, then the others, and in
// both parts the longest wait first. A wait that isn't known goes to the end of
// its part, and equal ones stay as they were.
function sorted(cards: readonly WaitingCard[], conversations: Conversations, now: number): WaitingCard[] {
  const keyed = cards.map((card) => {
    const waited = waitedFor(card, conversations, now);
    return { card, part: answeredHere(card) ? 0 : 1, waited: Number.isNaN(waited) ? -Infinity : waited };
  });
  keyed.sort((a, b) => a.part - b.part || (a.waited === b.waited ? 0 : b.waited - a.waited));
  return keyed.map((k) => k.card);
}

// inOrder is now's keys with those order holds first, as it has them, and new
// ones after them.
function inOrder(order: readonly string[], now: readonly string[]): string[] {
  return [...order.filter((k) => now.includes(k)), ...now.filter((k) => !order.includes(k))];
}

interface Kept {
  sessions: string[];
  items: ReadonlyMap<string, string[]>;
  // unsettled are the sessions whose order is still to be settled: those whose
  // permission requests were there with the first cards, or "all" when what the
  // sessions ask was still being read then. It's undefined before the screen has
  // had a card.
  unsettled?: readonly string[] | "all";
  // open are the questions that were open already as the screen opened.
  open?: ReadonlySet<string>;
}

// useCardOrder draws the cards in the order they had when the screen opened,
// and each card's items too: one that's gone is dropped, a new card goes to the
// end of the screen and a new item to the end of its card. While the connection
// is lost most cards are away, and their places are kept for when they come back.
//
// The cards with a permission request move once more, among themselves: when
// their conversations are read, or ORDER_WAIT_MS after the first cards came with
// what's known by then. A screen opened while what the sessions ask is still
// being read (reading) puts all its cards in order at that point. A connection lost
// before then starts the wait again once it's back. A later answer fills its card
// and moves none. Nothing moves either once the person has opened a question, put the focus in a card
// or scrolled. The guards take the move for any other: its buttons take no press
// for SETTLE_MS (cardPlace.tsx, settle.tsx).
export function useCardOrder(cards: readonly WaitingCard[], { conversations, asks, lost, reading, now, screen }: { conversations: Conversations; asks: AskStates; lost: boolean; reading: boolean; now: number; screen: RefObject<HTMLElement | null> }): WaitingCard[] {
  const kept = useRef<Kept>({ sessions: [], items: new Map() });
  const [late, setLate] = useState(false);
  const touched = useRef(false);
  const bySession = new Map(cards.map((c) => [idOf(c), c]));
  const inTurn = sorted(cards, conversations, now);
  let sessions = inOrder(kept.current.sessions, inTurn.map(idOf));
  const requests = inTurn.filter(answeredHere).map(idOf);
  let unsettled = kept.current.unsettled ?? (cards.length === 0 ? undefined : reading ? "all" : requests);
  const open = cards.flatMap((c) => c.items.flatMap(({ item }) => (item.kind === "need" && asks.of(item.need.identity).open ? [item.need.identity] : [])));
  const openBefore = kept.current.open ?? new Set(open);
  if (!lost && unsettled !== undefined && unsettled.length > 0) {
    if (touched.current || open.some((identity) => !openBefore.has(identity))) {
      unsettled = [];
    } else if (late || (unsettled === "all" ? !reading && requests.every((id) => conversations.has(id)) : unsettled.every((id) => !bySession.has(id) || conversations.has(id)))) {
      const those = unsettled;
      const turn = inTurn.map(idOf).filter((id) => those === "all" || those.includes(id));
      const moving = new Set(turn);
      sessions = sessions.map((id) => (moving.has(id) ? (turn.shift() ?? id) : id));
      unsettled = [];
    }
  }
  const items = new Map<string, string[]>();
  const drawn = sessions.flatMap((id) => {
    const card = bySession.get(id);
    if (card === undefined) {
      return [];
    }
    const byKey = new Map(card.items.map((i) => [itemKey(i.item), i]));
    const keys = inOrder(kept.current.items.get(id) ?? [], [...byKey.keys()]);
    items.set(id, keys);
    return [{ ...card, items: keys.flatMap((k) => byKey.get(k) ?? []) }];
  });
  if (!lost) {
    kept.current = { sessions, items, ...(unsettled === undefined ? {} : { unsettled, open: openBefore }) };
  } else {
    // What's drawn meanwhile has a place too, after those that are away.
    const both = (before: readonly string[], drawn: readonly string[]) => [...before, ...drawn.filter((k) => !before.includes(k))];
    const all = new Map(kept.current.items);
    for (const [id, keys] of items) {
      all.set(id, both(all.get(id) ?? [], keys));
    }
    kept.current = { ...kept.current, sessions: both(kept.current.sessions, sessions), items: all };
  }

  const ordered = kept.current.unsettled !== undefined;
  useEffect(() => {
    if (!ordered || lost) {
      setLate(false);
      return;
    }
    const timer = setTimeout(() => setLate(true), ORDER_WAIT_MS);
    return () => clearTimeout(timer);
  }, [ordered, lost]);

  useEffect(() => {
    const focused = (e: Event) => {
      if (screen.current?.contains(e.target as Node) === true) {
        touched.current = true;
      }
    };
    // A screen opens at its top, and the scroll back to there isn't the person's.
    const scrolled = (e: Event) => {
      const region = e.target as HTMLElement;
      if (region.scrollTop > 0 && region.contains(screen.current)) {
        touched.current = true;
      }
    };
    document.addEventListener("focusin", focused, true);
    document.addEventListener("scroll", scrolled, true);
    return () => {
      document.removeEventListener("focusin", focused, true);
      document.removeEventListener("scroll", scrolled, true);
    };
  }, [screen]);
  return drawn;
}
