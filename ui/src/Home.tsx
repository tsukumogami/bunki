import type { Fetch } from "./api";
import type { AskStates } from "./askStates";
import { BAND_HEADING, TURN_ENDED } from "./Band";
import type { BandTree, Rail } from "./lineage";
import { lastLineText } from "./markdown";
import { markWord } from "./Mark";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "./types";
import { WaitingWords } from "./WaitingScreen";
import { SessionEntry, useInPlace, WaitingTrees } from "./WaitingTrees";

// The home view's words.
export const NO_SESSIONS = "No sessions yet.";
export const NEW_SESSION = "New session";
export const OR_PICK = "or pick a session on the left to read its conversation";

// countsLine is the home view's first line: how many sessions work, and how
// many wait on the person, in the count's own text (waitingCount.ts). waiting is
// null while the connection is lost, and the line then gives the working count
// alone.
export function countsLine(working: number, waiting: string | null): string {
  return `${working} working${waiting === null ? "" : ` · ${waiting === "" ? "0" : waiting} waiting on you`}`;
}

// closingLine is the line the home view shows under a session at its turn:
// the last line with words in it of the conversation's last closing message,
// which is where a session's closing message usually asks its question.
// The line reads as the conversation shows the message, without its Markdown
// marks. Empty when the conversation has no closing message with words, or
// when a part of the record left out as too long comes after it, since that
// part may be a later one.
export function closingLine(conversation: ConversationDoc | undefined): string {
  if (conversation?.status !== "ok") {
    return "";
  }
  for (let i = conversation.items.length - 1; i >= 0; i--) {
    const item = conversation.items[i];
    if (item?.kind === "omitted") {
      return "";
    }
    if (item?.kind !== "closing") {
      continue;
    }
    const last = lastLineText(item.text ?? "");
    if (last !== "") {
      return last;
    }
  }
  return "";
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  // rail is the list arranged and what waits on the person, the one Rail
  // App works out for the rail's band too.
  rail: Rail;
  // trees are what waits on the person as drawn (useShownTrees), and asks what
  // they did to each question. App keeps both, for this view and the Waiting
  // screen alike.
  trees: readonly BandTree[];
  asks: AskStates;
  onSelect: (id: string) => void;
  // onNew opens the new-session form. Without it the view offers no way to
  // start a session, as while a setup item is failing.
  onNew?: (() => void) | undefined;
  // now is the time ages are counted from, in milliseconds; the time of the
  // draw when it isn't given.
  now?: number | undefined;
  // fetchFn reads the entries' conversations and answers their cards. With
  // none, the view reads nothing and shows only the list's entries.
  fetchFn?: Fetch | undefined;
  // tick is the page's refresh count; each one reads the conversations
  // again.
  tick?: number | undefined;
  onRefused?: (() => void) | undefined;
  // onAnswered is told a card was answered, so the list is read again.
  onAnswered?: (() => void) | undefined;
}

// Home is what the main area shows while no session is selected and no other
// screen is asked for: how many sessions are working and how many wait on the
// person, what they wait for (WaitingTrees, as on the Waiting screen), and the
// way to start a session. Turn ended comes between, the top sessions needsBand
// lists there, each with its closing message's last line and, as in the session
// list, the mark its wait draws.
//
// Its count and entries come from the one Rail App works out, so it can't
// disagree with the count over the list about who waits. The heading here isn't
// gold: on this view the gold is a mark and a card's edge.
//
// While the connection is lost there's no counts line, and the heading and its
// sentence show whether or not the last list held a session, or with no list
// read at all. A list that may be short is never said to have no sessions.
export function Home({ list, rail, trees, asks, onSelect, onNew, now, fetchFn, tick, onRefused, onAnswered }: Props) {
  const at = now ?? Date.now();
  const { arranged, band, waits, waiting } = rail;
  const { lost } = arranged;
  const settled = band.state !== "reading";
  // Counted as the rows read: a session that works and asked something reads
  // Waiting on you, and is in that number alone.
  const working = arranged.working === null ? null : [...arranged.placed.values()].filter(({ task }) => task.mark === "working" && markWord(task, false, waits?.get(task.id)?.mark) === markWord({ mark: "working" })).length;
  const listed = lost || (list !== null && (list.tasks.length > 0 || band.listShort));
  const ended = settled ? band.turnEnded : [];
  const inPlace = useInPlace(trees, ended.map((p) => p.task.id), { fetchFn, tick, lost, onRefused, onAnswered });
  return (
    <section className="home" aria-label="Home">
      {list !== null && working !== null && (
        <p className="home-counts" title={waiting.why.join(" ") || undefined}>
          {listed ? countsLine(working, lost ? null : waiting.text) : NO_SESSIONS}
        </p>
      )}
      {listed && (
        <>
          <h2 className="home-heading">{BAND_HEADING}</h2>
          <WaitingWords band={band} waiting={waiting} className="home-empty" />
          <WaitingTrees trees={trees} asks={asks} waits={waits} lost={lost} figures={settled && !lost} inPlace={inPlace} fetchFn={fetchFn} onRefused={onRefused} onSelect={onSelect} now={at} />
          {ended.length > 0 && (
            <>
              <h3 className="home-turn-heading">{TURN_ENDED}</h3>
              <ul className="home-turn-entries">
                {ended.map((placed) => (
                  <li key={placed.task.id}>
                    <SessionEntry
                      placed={placed}
                      after={closingLine(inPlace.conversations.get(placed.task.id))}
                      afterClass="home-line"
                      wait={waits?.get(placed.task.id)?.mark}
                      name={`ended:${placed.task.id}`}
                      now={at}
                      onSelect={onSelect}
                    />
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
      {onNew !== undefined && (
        <div className="home-new">
          <button type="button" className="primary" onClick={onNew}>
            {NEW_SESSION}
          </button>{" "}
          <span className="home-or">{OR_PICK}</span>
        </div>
      )}
    </section>
  );
}
