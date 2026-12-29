import { useRef } from "react";
import type { Fetch } from "./api";
import type { AskStates } from "./askStates";
import { BAND_CHOOSE, BAND_EMPTY, BAND_EMPTY_HERE, BAND_HEADING, itemKey } from "./Band";
import type { BandTree, NeedsBand, Rail } from "./lineage";
import type { MenuItem } from "./Menu";
import { WaitingCards } from "./WaitingCards";
import { cardsOf, countName, howMany, type Waiting, type WaitingCard } from "./waitingCount";
import { useInPlace } from "./WaitingTrees";

// WaitingCount is the one button over the session list that says how many
// sessions wait on the person and opens the Waiting screen. It's always there
// and always one line high, so no question that opens or closes moves a row. Its
// name says in words what a plus sign beside the number stands for.
export function WaitingCount({ waiting, lost, current, onOpen }: { waiting: Waiting; lost: boolean; current: boolean; onOpen: () => void }) {
  return (
    <button
      type="button"
      className={current ? "rail-waiting selected" : "rail-waiting"}
      aria-current={current ? "page" : undefined}
      aria-label={countName(waiting, lost)}
      title={waiting.why.join(" ") || undefined}
      onClick={onOpen}
    >
      <svg className="rail-waiting-shape" width="16" height="16" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        <path d="M8 1.6 14.4 8 8 14.4 1.6 8Z" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round" />
        <path d="M8 5v3.4" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
        <circle cx="8" cy="10.8" r="0.9" fill="currentColor" />
      </svg>
      <span className="rail-waiting-label">{BAND_HEADING}</span>
      {waiting.text !== "" && <span className={waiting.ids.length > 0 ? "rail-count someone" : "rail-count"}>{waiting.text}</span>}
    </button>
  );
}

// waitingItem is the count's place in the menu: that button in the open list,
// and an icon with the same number and name on the bar the list folds into.
export function waitingItem(waiting: Waiting, lost: boolean, current: boolean, onOpen: () => void): MenuItem {
  const { ids, text, why } = waiting;
  return {
    name: "waiting",
    label: BAND_HEADING,
    short: "Waiting",
    tip: why.length === 0 ? BAND_HEADING : `${BAND_HEADING}. ${why.join(" ")}`,
    spoken: countName(waiting, lost),
    onSelect: onOpen,
    current,
    badge: text === "" ? undefined : { text, says: howMany(waiting), kind: ids.length > 0 ? "waiting" : "unsure" },
    row: (onSelect) => <WaitingCount waiting={waiting} lost={lost} current={current} onOpen={onSelect} />,
  };
}

// WaitingWords says in sentences how many sessions wait, or that nobody does,
// and what may be missing from that. It never says nobody waits while something
// couldn't be read.
export function WaitingWords({ band, waiting, className }: { band: NeedsBand; waiting: Waiting; className: string }) {
  const { ids, why } = waiting;
  const lead =
    band.choosing === true
      ? BAND_CHOOSE
      : band.state === "lost"
        ? ""
        : ids.length > 0
          ? `${howMany(waiting)} ${ids.length === 1 ? "waits" : "wait"} on you.`
          : why.length === 0
            ? band.inWorkspace === true
              ? BAND_EMPTY_HERE
              : BAND_EMPTY
            : "";
  return <p className={className}>{[lead, ...why].filter((s) => s !== "").join(" ")}</p>;
}

// inOrder is now's keys with those order holds first, as it has them, and new
// ones after them.
function inOrder(order: readonly string[], now: readonly string[]): string[] {
  return [...order.filter((k) => now.includes(k)), ...now.filter((k) => !order.includes(k))];
}

// useKeptOrder draws the cards and their items in the order they had when the
// screen opened: one that's gone is dropped, a new card goes to the end of the
// screen and a new item to the end of its card. While the connection is lost
// most cards are away, and their places are kept for when they come back.
function useKeptOrder(cards: readonly WaitingCard[], lost: boolean): WaitingCard[] {
  const kept = useRef<{ sessions: string[]; items: ReadonlyMap<string, string[]> }>({ sessions: [], items: new Map() });
  const bySession = new Map(cards.map((c) => [c.session.task.id, c]));
  const sessions = inOrder(kept.current.sessions, [...bySession.keys()]);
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
    kept.current = { sessions, items };
  }
  return drawn;
}

interface Props {
  rail: Rail;
  // trees and asks are App's, as for the home view.
  trees: readonly BandTree[];
  asks: AskStates;
  onSelect: (id: string) => void;
  fetchFn?: Fetch | undefined;
  tick?: number | undefined;
  onRefused?: (() => void) | undefined;
  // onAnswered is told a card was answered, so the list is read again.
  onAnswered?: (() => void) | undefined;
  // now is the time ages are counted from, in milliseconds; the time of the
  // draw when it isn't given.
  now?: number | undefined;
}

// WaitingScreen is the screen the count opens: a card for each session that waits on
// the person, with every question and permission request of its own, answerable
// here where it is in the conversation. During the first reads it shows what's
// been read so far, and its first lines say whose questions are still to come.
export function WaitingScreen({ rail, trees, asks, onSelect, fetchFn, tick, onRefused, onAnswered, now }: Props) {
  const { arranged, band, waits, waiting } = rail;
  const { lost } = arranged;
  const cards = useKeptOrder(cardsOf(trees), lost);
  const workspaces = new Set([...arranged.placed.values()].map((p) => p.workspace)).size > 1;
  const inPlace = useInPlace(trees, [], { fetchFn, tick, lost, onRefused, onAnswered });
  return (
    <section className="home waiting-screen" aria-label={BAND_HEADING}>
      <h2 className="waiting-title">{BAND_HEADING}</h2>
      <WaitingWords band={band} waiting={waiting} className="home-empty" />
      <WaitingCards
        cards={cards}
        asks={asks}
        waits={waits}
        lost={lost}
        workspaces={workspaces}
        inPlace={inPlace}
        fetchFn={fetchFn}
        onRefused={onRefused}
        onSelect={onSelect}
        now={now ?? Date.now()}
      />
    </section>
  );
}
