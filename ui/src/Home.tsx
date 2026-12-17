import { useEffect, useRef, useState } from "react";
import { getConversation, type Fetch } from "./api";
import { BAND_EMPTY, BAND_HEADING, BAND_READING, itemKey, SOME_UNREADABLE, treeLines, TURN_ENDED, waitWord } from "./Band";
import { HandOffNotice } from "./HandOffNotice";
import { age, arrange, itemTarget, needsBand, type LineageByRoot, type NeedsBand, type NeedsByTop, type Placed, type WorkspaceNames } from "./lineage";
import { Mark } from "./Mark";
import { lastLineText } from "./markdown";
import { NeedItem } from "./NeedItem";
import { PermissionCard } from "./PermissionCard";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "./types";

// The home view's words.
export const NO_SESSIONS = "No sessions yet.";
export const NEW_SESSION = "New session";
export const OR_PICK = "or pick a session on the left to read its conversation";

// countsLine is the home view's first line. waiting is null until the band
// has read every tree, and the line then gives the working count alone.
// unreadable ends it as the band's count ends while some tree's needs can't
// be read.
export function countsLine(working: number, waiting: number | null, unreadable = false): string {
  if (waiting === null) {
    return `${working} working`;
  }
  return `${working} working · ${waiting} waiting on you${unreadable ? ` · ${SOME_UNREADABLE}` : ""}`;
}

// closingLine is the line the home view shows under a session at its turn:
// the last line with words in it of the conversation's last closing message,
// which is where a session's closing message usually asks its question.
// The line reads as the conversation shows the message, without its Markdown
// marks. Empty when the conversation has no closing message with words.
export function closingLine(conversation: ConversationDoc | undefined): string {
  if (conversation?.status !== "ok") {
    return "";
  }
  for (let i = conversation.items.length - 1; i >= 0; i--) {
    const item = conversation.items[i];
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
// last answer for each and dropping those no longer asked for. A read still
// running for an id isn't started again; a failed one keeps what was read.
function useConversations(fetchFn: Fetch | undefined, ids: string[], tick: number, onRefused?: () => void): Map<string, ConversationDoc> {
  const [read, setRead] = useState<Map<string, ConversationDoc>>(() => new Map());
  const running = useRef(new Set<string>());
  // wantedNow is the ids asked for at the latest draw; an answer for an id
  // no longer asked for is dropped.
  const wantedNow = useRef<string[]>([]);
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
    setRead((prev) => {
      const kept = new Map([...prev].filter(([id]) => wanted.includes(id)));
      return kept.size === prev.size ? prev : kept;
    });
    if (fetchFn === undefined) {
      return;
    }
    for (const id of wanted.filter((id) => !running.current.has(id))) {
      running.current.add(id);
      void getConversation(fetchFn, id).then((r) => {
        running.current.delete(id);
        if (!mounted.current || !wantedNow.current.includes(id)) {
          return;
        }
        if (r.ok) {
          setRead((prev) => new Map(prev).set(id, r.value));
        } else if (r.reason === "refused") {
          onRefused?.();
        }
      });
    }
  }, [fetchFn, key, tick, onRefused]);
  return read;
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  lineage?: LineageByRoot | undefined;
  // needs are each top session's needs read, as the rail's band takes them.
  needs?: NeedsByTop | undefined;
  names?: WorkspaceNames | undefined;
  // lost says the last list read got no answer.
  lost?: boolean | undefined;
  onSelect: (id: string) => void;
  // onNew opens the new-session form.
  onNew: () => void;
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
// notice; a need shows as a NeedItem, with the hand-off notice of the
// question it was merged with. Turn ended follows, each session there with
// its closing message's last line.
//
// Its trees and both counts come from arrange() and needsBand(), the
// functions the rail's band reads, so the two can't disagree about what
// waits on the person. The heading here isn't gold: on this view the gold is
// a mark and a card's edge.
export function Home({ list, lineage, needs, names, lost = false, onSelect, onNew, now, fetchFn, tick = 0, onRefused, onAnswered }: Props) {
  const at = now ?? Date.now();
  const arranged = arrange(list?.tasks ?? [], lineage, names, lost);
  const band = needsBand(arranged, needs);
  const settled = band.state !== "reading";
  const unreadable = band.state === "some_unreadable";
  const listed = list !== null && list.tasks.length > 0;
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
        <div className="home-card">
          <PermissionCard
            key={card.id}
            taskId={wait.task.id}
            card={card}
            fetchFn={fetchFn}
            onRefused={onRefused}
            onAnswered={() => {
              setAnswered((n) => n + 1);
              onAnswered?.();
            }}
          />
        </div>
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
  const entry = ({ task, workspace }: Placed, after: string, afterClass: string) => {
    const ago = age(task.created, at);
    return (
      <button type="button" className="home-entry" onClick={() => onSelect(task.id)}>
        <Mark task={task} /> <span className="home-name">{task.name}</span>{" "}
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
      {list !== null && (
        <p className="home-counts">{listed ? countsLine(arranged.working, settled ? band.count : null, unreadable) : NO_SESSIONS}</p>
      )}
      {listed && (
        <>
          <h2 className="home-heading">{BAND_HEADING}</h2>
          {!settled ? (
            <p className="home-empty">{BAND_READING}</p>
          ) : (
            band.count === 0 && !unreadable && <p className="home-empty">{BAND_EMPTY}</p>
          )}
          {settled && band.trees.length > 0 && (
            <ul className="home-trees">
              {band.trees.map((tree) => (
                <li key={tree.top.task.id} className="home-tree">
                  <button type="button" className="home-tree-heading" onClick={() => onSelect(tree.top.task.id)}>
                    <Mark task={tree.top.task} /> <span className="home-name">{tree.top.task.name}</span>{" "}
                    <span className="home-workspace">{tree.top.workspace}</span> <span className="home-figure">{tree.items.length}</span>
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
                              raiser={item.raiser?.task}
                              onSelect={() => onSelect(target.task.id)}
                              selected={false}
                              now={at}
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
                  <li key={placed.task.id}>{entry(placed, closingLine(conversations.get(placed.task.id)), "home-line")}</li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
      <div className="home-new">
        <button type="button" className="primary" onClick={onNew}>
          {NEW_SESSION}
        </button>{" "}
        <span className="home-or">{OR_PICK}</span>
      </div>
    </section>
  );
}
