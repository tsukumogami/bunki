import type { Fetch } from "./api";
import { notChecked, type AskStates } from "./askStates";
import { itemKey, waitWord } from "./Band";
import { ageSeconds } from "./lineage";
import { Mark, markWord } from "./Mark";
import { NeedItem } from "./NeedItem";
import { settles } from "./settle";
import type { Conversation } from "./types";
import type { WaitingCard } from "./waitingCount";
import { WaitedOn, waitOf, type InPlace } from "./WaitingTrees";
import { WAITING_ON_YOU, type SessionWaits } from "./waits";

export const OPEN_SESSION = "Open the session";

// waitedFor is how many seconds a card's session has waited: since the oldest
// of its questions, or since its permission request was raised. A session
// stopped on something else has no time that can be read, so it has none.
function waitedFor({ session, items }: WaitingCard, conversations: ReadonlyMap<string, Conversation>, now: number): number {
  const spans = items.map(({ item }) => {
    const raised = conversations.get(session.task.id)?.card?.raised_at;
    return item.kind === "need" ? item.need.age_seconds : raised === undefined ? NaN : (now - Date.parse(raised)) / 1000;
  });
  const known = spans.filter((s) => Number.isFinite(s));
  return known.length === 0 ? NaN : Math.max(...known);
}

interface Props {
  cards: readonly WaitingCard[];
  // asks is what the person did to each question: App keeps it, so it outlives
  // the screen.
  asks: AskStates;
  waits?: SessionWaits | undefined;
  lost: boolean;
  // workspaces says the list holds sessions of several workspaces, so each card
  // names its own.
  workspaces: boolean;
  inPlace: InPlace;
  fetchFn?: Fetch | undefined;
  onRefused?: (() => void) | undefined;
  onSelect: (id: string) => void;
  now: number;
}

// WaitingCards draws the Waiting screen's cards, one for each session that
// waits on the person: its name and how long it has waited, the session it's
// under, then all it asks. A permission request is answered in the card itself.
// A question is answered in the session, so a card with anything but a
// permission request ends with a button that opens it.
export function WaitingCards({ cards, asks, waits, lost, workspaces, inPlace, fetchFn, onRefused, onSelect, now }: Props) {
  if (cards.length === 0) {
    return null;
  }
  return (
    <ul className="waiting-cards">
      {cards.map((card) => {
        const { session, top, items } = card;
        const { id, name } = session.task;
        const wait = waits?.get(id)?.mark;
        const word = markWord(session.task, lost, wait);
        const ago = ageSeconds(waitedFor(card, inPlace.conversations, now));
        const where = [workspaces ? session.workspace : "", top.task.id === id ? "" : `under ${top.task.name}`].filter((s) => s !== "").join(" · ");
        const answerable = ({ item }: WaitingCard["items"][number]) => item.kind === "wait" && fetchFn !== undefined && inPlace.conversations.get(id)?.card !== undefined;
        return (
          <li key={id} className="waiting-card">
            <button type="button" className="waiting-card-heading" onClick={() => onSelect(id)} {...settles(`card:${id}`)}>
              <Mark task={session.task} lost={lost} wait={wait} wordless />{" "}
              <span className={word === WAITING_ON_YOU ? "waiting-word only-heard" : "waiting-word"}>{word}</span>{" "}
              <span className="home-name" title={name}>
                {name}
              </span>
              {ago !== "" && (
                <>
                  {" "}
                  <span className="home-age">{ago}</span>
                </>
              )}
            </button>
            {where !== "" && <p className="waiting-under">{where}</p>}
            <ul className="home-items">
              {items.map(({ item, tree }, i) => {
                const placed = waitOf(item);
                const below = placed !== undefined && <WaitedOn placed={placed} inPlace={inPlace} fetchFn={fetchFn} onRefused={onRefused} />;
                if (item.kind === "wait") {
                  return (
                    <li key={itemKey(item)} className={i === 0 ? "waiting-item" : "waiting-item after"}>
                      {!answerable({ item, tree }) && <p className="home-wait">{waitWord(item.entry.task)}</p>}
                      {below}
                    </li>
                  );
                }
                const { raiser } = item;
                return (
                  <li key={itemKey(item)} className={i === 0 ? "waiting-item" : "waiting-item after"}>
                    <NeedItem
                      need={item.need}
                      unchecked={notChecked(tree, item.need)}
                      lost={lost}
                      states={asks}
                      stop={item.stop}
                      raiser={raiser?.task}
                      wait={raiser === undefined ? undefined : waits?.get(raiser.task.id)?.mark}
                      named={raiser?.task.id === id ? { aged: items.length > 1 } : undefined}
                      target={raiser?.task.id ?? id}
                      onSelect={onSelect}
                      className="home-need"
                    />
                    {below}
                  </li>
                );
              })}
            </ul>
            {!items.every(answerable) && (
              <button type="button" className="waiting-open" aria-label={`${OPEN_SESSION} ${name}`} onClick={() => onSelect(id)} {...settles(`open:${id}`)}>
                {OPEN_SESSION}
              </button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
