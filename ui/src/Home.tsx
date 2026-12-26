import { useEffect, useRef, useState } from "react";
import { getConversation, type Fetch } from "./api";
import { BAND_HEADING, bandSentence, countEnding, headingName, itemKey, treeLines, TURN_ENDED, waitWord } from "./Band";
import { HandOffNotice } from "./HandOffNotice";
import { age, itemTarget, type NeedsBand, type Placed, type Rail } from "./lineage";
import { Mark, type WaitMarkValue } from "./Mark";
import { lastLineText } from "./markdown";
import { NeedItem } from "./NeedItem";
import { notChecked, useAskStates, useShownTrees } from "./askStates";
import { CardPlace } from "./cardPlace";
import { PermissionCard } from "./PermissionCard";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "./types";

// The home view's words.
export const NO_SESSIONS = "No sessions yet.";
export const NEW_SESSION = "New session";
export const OR_PICK = "or pick a session on the left to read its conversation";

// countsLine is the home view's first line. waiting is null until the band
// has read every tree, or while it found nothing and something isn't read, and
// the line then gives the working count alone. ending ends it as it ends the
// band's count (countEnding).
export function countsLine(working: number, waiting: number | null, ending = ""): string {
  return `${working} working${waiting === null ? "" : ` · ${waiting} waiting on you`}${ending}`;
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

// readsFor says which sessions the home view reads a conversation for: each
// harness wait, whose card or hand-off notice shows in place, a wait merged
// into a need, whose notice shows under the need, and each Turn ended
// session, whose closing message's line shows under its name.
function readsFor(band: NeedsBand): string[] {
  const ids = new Set<string>();
  for (const tree of band.trees) {
    for (const item of tree.items) {
      const wait = item.kind === "wait" ? item.entry : item.wait;
      if (wait !== undefined) {
        ids.add(wait.task.id);
      }
    }
  }
  for (const entry of band.turnEnded) {
    ids.add(entry.task.id);
  }
  return [...ids];
}

// useConversations reads the conversation of each id when the ids change
// and again on each tick, as the open conversation is read, keeping the
// last answer for each and dropping those no longer asked for. A failed
// read keeps what was read.
//
// The reads go one at a time, those with no answer yet first: bunki-core
// takes two conversation reads at once and answers 503 to the rest, and the
// open conversation's poll may hold the other slot. A tick that comes while
// the reads are going makes one more pass once they end rather than
// starting a second run beside them.
function useConversations(fetchFn: Fetch | undefined, ids: string[], tick: number, onRefused?: () => void): Map<string, ConversationDoc> {
  const [read, setRead] = useState<Map<string, ConversationDoc>>(() => new Map());
  // wantedNow is the ids asked for at the latest draw; an answer for an id
  // no longer asked for is dropped. answered is those of them read at least
  // once.
  const wantedNow = useRef<string[]>([]);
  const answered = useRef(new Set<string>());
  // fetchNow and refusedNow are the latest draw's, so a run of reads stops
  // when the list read is lost and tells the latest handler of a refusal.
  // Both stay in the effect's dependencies: a new fetchFn or handler is a
  // reason to read again, as before the reads went one at a time.
  const fetchNow = useRef<Fetch | undefined>(undefined);
  const refusedNow = useRef<(() => void) | undefined>(undefined);
  const busy = useRef(false);
  const again = useRef(false);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const key = ids.join("\n");
  useEffect(() => {
    const wanted = key === "" ? [] : key.split("\n");
    wantedNow.current = wanted;
    fetchNow.current = fetchFn;
    refusedNow.current = onRefused;
    for (const id of answered.current) {
      if (!wanted.includes(id)) {
        answered.current.delete(id);
      }
    }
    setRead((prev) => {
      const kept = new Map([...prev].filter(([id]) => wanted.includes(id)));
      return kept.size === prev.size ? prev : kept;
    });
    if (fetchFn === undefined) {
      return;
    }
    if (busy.current) {
      again.current = true;
      return;
    }
    busy.current = true;
    void (async () => {
      try {
        do {
          again.current = false;
          const now = wantedNow.current;
          const order = [...now.filter((id) => !answered.current.has(id)), ...now.filter((id) => answered.current.has(id))];
          for (const id of order) {
            const f = fetchNow.current;
            if (!mounted.current || f === undefined) {
              break;
            }
            if (!wantedNow.current.includes(id)) {
              continue;
            }
            const r = await getConversation(f, id);
            if (!mounted.current || !wantedNow.current.includes(id)) {
              continue;
            }
            if (r.ok) {
              answered.current.add(id);
              setRead((prev) => new Map(prev).set(id, r.value));
            } else if (r.reason === "refused") {
              refusedNow.current?.();
            }
          }
        } while (again.current && mounted.current && fetchNow.current !== undefined);
      } finally {
        // A throw would otherwise leave busy set, and no later tick would
        // read again.
        busy.current = false;
      }
    })();
  }, [fetchFn, key, tick, onRefused]);
  return read;
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  // rail is the list arranged and what waits on the person, the one Rail
  // App works out for the rail's band too.
  rail: Rail;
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

// Home is what the main area shows while no session is selected and the
// new-session form is closed: how many sessions are working and how many
// things wait on the person, those things, and the way to start a session.
// It draws needsBand's trees as the rail's band does, in the same order: a
// heading per tree naming its top session and its number of items, the
// lines saying its needs can't be read, then its items. A harness wait shows
// its permission card in place, answerable here, or else its hand-off
// notice; a need shows as a NeedItem with its stop mark, with the hand-off
// notice of the question it was merged with. Turn ended follows, the top
// sessions needsBand lists there, each with its closing message's last line
// and, as in the session list, the mark its wait draws.
//
// Its trees and both counts come from the one Rail App works out for the
// rail's band too, so the two can't disagree about what waits on the
// person. While that Rail holds no tree, each keeps the asks that were open in
// it (useShownTrees). The heading here isn't gold: on this view the gold is a mark and a
// card's edge.
//
// While the connection is lost there's no counts line, and the heading and its
// sentence show whether or not the last list held a session, or with no list
// read at all. A list that may be short is never said to have no sessions.
export function Home({ list, rail, onSelect, onNew, now, fetchFn, tick = 0, onRefused, onAnswered }: Props) {
  const at = now ?? Date.now();
  const { arranged, band, waits } = rail;
  const { lost } = arranged;
  const asks = useAskStates();
  const trees = useShownTrees(band, asks);
  const settled = band.state !== "reading";
  const { ending, why } = countEnding(band);
  const listed = lost || (list !== null && (list.tasks.length > 0 || band.listShort));
  // A read answered is a tick of its own, so the card goes once it's
  // answered without waiting on the timer.
  const [answered, setAnswered] = useState(0);
  const conversations = useConversations(lost ? undefined : fetchFn, lost || !settled ? [] : readsFor(band), tick + answered, onRefused);

  // inPlace is what shows under a harness wait: its permission card, else
  // its hand-off notice, as its conversation's last read has them.
  const inPlace = (wait: Placed) => {
    const conversation = conversations.get(wait.task.id);
    if (wait.task.mark !== "waiting" || conversation === undefined) {
      return null;
    }
    const card = conversation.card;
    if (card !== undefined && fetchFn !== undefined) {
      return (
        <CardPlace key={card.id} className="home-card">
          <PermissionCard
            taskId={wait.task.id}
            card={card}
            fetchFn={fetchFn}
            onRefused={onRefused}
            onAnswered={() => {
              setAnswered((n) => n + 1);
              onAnswered?.();
            }}
          />
        </CardPlace>
      );
    }
    return conversation.notice === undefined ? null : (
      <div className="home-card">
        <HandOffNotice notice={conversation.notice} />
      </div>
    );
  };

  // entry draws a session as a button: its mark, name, workspace and age,
  // then what follows them (the wait's word, or a closing message's line).
  // wait is the mark its wait draws in place of its harness mark.
  const entry = ({ task, workspace }: Placed, after: string, afterClass: string, wait?: WaitMarkValue) => {
    const ago = age(task.created, at);
    return (
      <button type="button" className="home-entry" onClick={() => onSelect(task.id)}>
        <Mark task={task} wait={wait} />{" "}
        <span className="home-name" title={task.name}>
          {task.name}
        </span>{" "}
        <span className="home-workspace">{workspace}</span>
        {ago !== "" && (
          <>
            {" "}
            <span className="home-age">{ago}</span>
          </>
        )}
        {after !== "" && (
          <>
            {" "}
            <span className={afterClass}>{after}</span>
          </>
        )}
      </button>
    );
  };

  return (
    <section className="home" aria-label="Home">
      {list !== null && arranged.working !== null && (
        <p className="home-counts" title={why}>
          {listed ? countsLine(arranged.working, band.counted || band.empty ? band.count : null, ending) : NO_SESSIONS}
        </p>
      )}
      {listed && (
        <>
          <h2 className="home-heading" aria-label={headingName(band)}>{BAND_HEADING}</h2>
          {!band.counted && <p className="home-empty">{bandSentence(band)}</p>}
          {trees.length > 0 && (
            <ul className="home-trees">
              {trees.map((tree) => (
                <li key={tree.top.task.id} className="home-tree">
                  <button type="button" className="home-tree-heading" onClick={() => onSelect(tree.top.task.id)}>
                    <Mark task={tree.top.task} lost={lost} wait={waits?.get(tree.top.task.id)?.mark} />{" "}
                    <span className="home-name" title={tree.top.task.name}>
                      {tree.top.task.name}
                    </span>{" "}
                    <span className="home-workspace">{tree.top.workspace}</span>{settled && !lost && <> <span className="home-figure">{tree.items.length}</span></>}
                  </button>
                  {treeLines(tree).map((line) => (
                    <p key={line} className="home-note">
                      {line}
                    </p>
                  ))}
                  {tree.items.length > 0 && (
                    <ul className="home-items">
                      {tree.items.map((item) => {
                        if (item.kind === "wait") {
                          return (
                            <li key={itemKey(item)}>
                              {entry(item.entry, waitWord(item.entry.task), "home-wait")}
                              {inPlace(item.entry)}
                            </li>
                          );
                        }
                        const target = itemTarget(tree, item);
                        return (
                          <li key={itemKey(item)}>
                            <NeedItem
                              need={item.need}
                              unchecked={notChecked(tree, item.need)}
                              lost={lost}
                              states={asks}
                              stop={item.stop}
                              raiser={item.raiser?.task}
                              onSelect={() => onSelect(target.task.id)}
                              selected={false}
                              className="home-need"
                            />
                            {item.wait !== undefined && inPlace(item.wait)}
                          </li>
                        );
                      })}
                    </ul>
                  )}
                </li>
              ))}
            </ul>
          )}
          {settled && band.turnEnded.length > 0 && (
            <>
              <h3 className="home-turn-heading">{TURN_ENDED}</h3>
              <ul className="home-turn-entries">
                {band.turnEnded.map((placed) => (
                  <li key={placed.task.id}>{entry(placed, closingLine(conversations.get(placed.task.id)), "home-line", waits?.get(placed.task.id)?.mark)}</li>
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
