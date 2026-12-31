import { useEffect, useRef } from "react";
import type { Answering } from "./answering";
import type { Fetch } from "./api";
import type { AllAsks } from "./askStates";
import { BAND_CHOOSE, BAND_EMPTY, BAND_EMPTY_HERE, BAND_HEADING } from "./Band";
import { useCardOrder } from "./cardOrder";
import { Icon } from "./Icon";
import type { BandTree, NeedsBand, Rail } from "./lineage";
import type { MenuItem } from "./Menu";
import { WaitingCards } from "./WaitingCards";
import { cardsOf, countName, howMany, type Waiting } from "./waitingCount";
import { useInPlace } from "./inPlace";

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
      <Icon name="waiting" />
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
    badge: text === "" ? undefined : { text, kind: ids.length > 0 ? "waiting" : "unsure" },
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

interface Props {
  rail: Rail;
  // trees are what waits on the person as drawn (useShownTrees), and asks what
  // they did to each question. App keeps both, so they outlive this screen, and
  // answering with them, which looks at the questions and sends the answers.
  trees: readonly BandTree[];
  asks: AllAsks;
  answering: Answering;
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
export function WaitingScreen({ rail, trees, asks, answering, onSelect, fetchFn, tick, onRefused, onAnswered, now }: Props) {
  const { arranged, band, waits, waiting } = rail;
  const { lost } = arranged;
  const workspaces = new Set([...arranged.placed.values()].map((p) => p.workspace)).size > 1;
  const inPlace = useInPlace(trees, { fetchFn, tick, lost, onRefused, onAnswered });
  const screen = useRef<HTMLElement | null>(null);
  const { leave } = asks;
  const { see, left } = answering;
  useEffect(() => leave, [leave]);
  useEffect(() => left, [left]);
  useEffect(() => see(trees), [see, trees, lost]);
  const at = now ?? Date.now();
  const cards = useCardOrder(cardsOf(trees), { conversations: inPlace.conversations, asks, lost, reading: band.state === "reading" || band.state === "some_reading", now: at, screen });
  return (
    <section ref={screen} className="home waiting-screen" aria-label={BAND_HEADING}>
      <h2 className="waiting-title">{BAND_HEADING}</h2>
      <WaitingWords band={band} waiting={waiting} className="home-empty" />
      <WaitingCards
        cards={cards}
        sessions={arranged.placed}
        asks={asks}
        answering={answering}
        waits={waits}
        lost={lost}
        workspaces={workspaces}
        inPlace={inPlace}
        fetchFn={fetchFn}
        onRefused={onRefused}
        onSelect={onSelect}
        now={at}
      />
    </section>
  );
}
