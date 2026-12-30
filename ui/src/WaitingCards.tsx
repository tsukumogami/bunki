import { resultRow, withdrawn } from "./AskAnswer";
import type { Answering } from "./answering";
import type { Fetch } from "./api";
import { notChecked, type AskState, type AskStates } from "./askStates";
import { itemKey, waitSentence } from "./Band";
import { waitedFor } from "./cardOrder";
import type { Placed } from "./lineage";
import { Mark, markWord } from "./Mark";
import { NeedItem } from "./NeedItem";
import { askedOf, optionsOf } from "./OpenAsk";
import { settles } from "./settle";
import type { WaitingCard } from "./waitingCount";
import { showsWaitedOn, WaitedOn, waitOf, type InPlace } from "./inPlace";
import { dayWords } from "./times";
import type { Need, TaskEntry } from "./types";
import { WaitedAge } from "./WaitedAge";
import { WAITING_ON_YOU, waitedWords, type SessionWait, type SessionWaits } from "./waits";

export const OPEN_SESSION = "Open the session";
// STOPPED_ON_QUESTION is true whether that question is the recorded one or not,
// and STOPPED_ON_SOMETHING when nobody knows what the session is stopped on.
export const STOPPED_ON_QUESTION = "The session is stopped on a question in its conversation. It may be another one.";
export const STOPPED_ON_SOMETHING = "The session is stopped on something in its conversation.";

interface Props {
  cards: readonly WaitingCard[];
  // sessions are the listed sessions as the list has them now, by their ids. The card of a
  // question that left koto's list holds its session as it was then.
  sessions: ReadonlyMap<string, Placed>;
  // asks is what the person did to each question: App keeps it, so it outlives
  // the screen.
  asks: AskStates;
  // answering sends the answer to a question.
  answering: Answering;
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

const wasRecorded = ({ answer }: AskState) => answer?.step === "done" && answer.pressed.result === "recorded";

// mayHaveStopped says that a session takes a message, and that it's Stuck or that nobody can
// tell what it does, as in the first moments after its turn ended. One that works or resumes by
// itself needs no message, one that replied or isn't running may be done, and one stopped on
// something in its conversation needs that answered. While the connection is lost no message
// gets through.
function mayHaveStopped(task: TaskEntry | undefined, wait: SessionWait | undefined, lost: boolean): boolean {
  if (task === undefined || lost || task.can_message === false) {
    return false;
  }
  return task.mark === "unknown" || (task.mark === "your_turn" && (wait?.kind === "unarmed" || wait?.kind === "cant_tell" || wait?.kind === "pending"));
}

// WaitingCards draws the Waiting screen's cards, one for each session that
// waits on the person: its name and how long it has waited, the session it's
// under where another card has the same name, then all it asks. A permission
// request is answered in the card itself, and so is a question whose every option
// has a button. A card with anything else, or with the result of an answer, ends
// with a button that opens the session. So does one whose question stands for the
// session's own stop as well (item.wait): the session may have a dialog of its own
// open, which only the conversation shows.
//
// A session's state goes with its name only where the card doesn't say what came of an
// answer, or still waits on the person. Over "You answered ..." a "Can't tell" would read
// as if bunki couldn't tell whether the answer arrived, and any other state, such as
// Working or Session gone, as if it were what became of the answer.
//
// koto has a recorded answer, but a session that ended its turn may not hear of it. So the
// card says once to write to it, where that can be done and may help (mayHaveStopped).
export function WaitingCards({ cards, sessions, asks, answering, waits, lost, workspaces, inPlace, fetchFn, onRefused, onSelect, now }: Props) {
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
        const seconds = waitedFor(card, inPlace.conversations, now);
        const waited = waitedWords(seconds);
        const named = cards.filter((c) => c.session.task.name === name).length;
        const where = [workspaces ? session.workspace : "", named === 1 || top.task.id === id ? "" : `under ${top.task.name}`].filter((s) => s !== "").join(" · ");
        const offers = ({ look, answer }: AskState) => look === "yes" && (answer?.step !== "done" || answer.reread === true);
        const buttons = (need: Need) => offers(asks.of(need.identity)) && optionsOf(need).every((o) => o.key !== undefined);
        const answerable = ({ item }: WaitingCard["items"][number]) => item.kind === "need" ? item.wait === undefined && item.gone !== true && buttons(item.need) : fetchFn !== undefined && inPlace.conversations.get(id)?.card !== undefined;
        // A session stopped on a question, or on nobody knows what, that also
        // recorded one may be stopped on that one or on another: a dialog that names
        // an open question of its own session isn't here as a wait. So until the
        // conversation is read, a sentence under what the session recorded says
        // that it's stopped, and nothing stands over the question.
        const asked = items.some(({ item }) => item.kind === "need" && item.raiser?.task.id === id);
        const besides = ({ item }: WaitingCard["items"][number]) => asked && item.kind === "wait" && (item.entry.task.wait?.kind ?? "question") === "question" && !showsWaitedOn(item.entry, inPlace, fetchFn);
        const first = items.filter((i) => !besides(i));
        const shown = [...first, ...items.filter(besides)];
        // Nothing in the card waits on the person any more: it's there for what came
        // of their answer.
        const over = items.every(({ item }) => item.kind === "need" && item.gone === true && asks.of(item.need.identity).answer?.step !== "sending");
        // An answer that was picked and withdrawn before it was sent has its sentence too.
        const told = (need: Need, gone: boolean) => asks.of(need.identity).answer?.step === "done" || withdrawn(asks.of(need.identity), optionsOf(need), askedOf(need), gone) !== undefined;
        const result = items.some(({ item }) => item.kind === "need" && told(item.need, item.gone === true));
        const nameOnly = over || (result && word !== WAITING_ON_YOU);
        // The last question of the session's own whose answer was recorded, once nothing is
        // open here.
        const recorded = over && mayHaveStopped(sessions.get(id)?.task, waits?.get(id), lost) ? shown.filter(({ item }) => item.kind === "need" && item.raiser?.task.id === id && wasRecorded(asks.of(item.need.identity))).at(-1)?.item : undefined;
        // The button that opens the session. Under the one question a card holds it stands
        // beside the buttons of its answer's result, as the design sets buttons side by side.
        const open = !items.every(answerable) && (
          <button type="button" className="waiting-open" aria-label={`${OPEN_SESSION} ${name}`} onClick={() => onSelect(id)} {...settles(`open:${id}`)}>
            {OPEN_SESSION}
          </button>
        );
        const only = items.length === 1 ? items[0]?.item : undefined;
        const inRow = only?.kind === "need" && resultRow(asks.of(only.need.identity), only.gone === true);
        return (
          <li key={id} className={over ? "answered-card" : "waiting-card"}>
            <button type="button" className="waiting-card-heading" onClick={() => onSelect(id)} {...settles(`card:${id}`)}>
              {!nameOnly && (
                <>
                  <Mark task={session.task} lost={lost} wait={wait} wordless />{" "}
                  <span className={word === WAITING_ON_YOU ? "waiting-word only-heard" : "waiting-word"}>{word}</span>{" "}
                </>
              )}
              <span className="home-name" title={name}>
                {name}
              </span>
              {waited !== undefined && !over && (
                <>
                  {" "}
                  <WaitedAge waited={waited} className="home-age" title={dayWords(now - seconds * 1000, now)} />
                </>
              )}
            </button>
            {where !== "" && <p className="waiting-under">{where}</p>}
            <ul className="home-items">
              {shown.map(({ item, tree }, i) => {
                const placed = waitOf(item);
                const below = placed !== undefined && <WaitedOn placed={placed} inPlace={inPlace} fetchFn={fetchFn} onRefused={onRefused} />;
                if (item.kind === "wait") {
                  return (
                    <li key={itemKey(item)} className={i === 0 ? "waiting-item" : "waiting-item after"}>
                      {showsWaitedOn(item.entry, inPlace, fetchFn) ? below : <p className="home-wait">{!besides({ item, tree }) ? waitSentence(item.entry.task) : item.entry.task.wait?.kind === undefined ? STOPPED_ON_SOMETHING : STOPPED_ON_QUESTION}</p>}
                    </li>
                  );
                }
                const { raiser } = item;
                return (
                  <li key={itemKey(item)} className={i === 0 ? "waiting-item" : "waiting-item after"}>
                    <NeedItem
                      need={item.need}
                      unchecked={item.gone !== true && notChecked(tree, item.need)}
                      lost={lost}
                      states={asks}
                      onAnswer={(identity, key, label) => answering.send(tree.top.task.id, identity, key, label)}
                      gone={item.gone}
                      beside={inRow && open}
                      writeToIt={item === recorded}
                      stop={item.stop}
                      raiser={raiser?.task}
                      wait={raiser === undefined ? undefined : waits?.get(raiser.task.id)?.mark}
                      named={raiser?.task.id === id ? { aged: first.length > 1 } : undefined}
                      target={raiser?.task.id ?? id}
                      onSelect={onSelect}
                      now={now}
                      className="home-need"
                    />
                    {below}
                  </li>
                );
              })}
            </ul>
            {!inRow && open}
          </li>
        );
      })}
    </ul>
  );
}
