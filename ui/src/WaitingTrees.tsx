import { useState } from "react";
import type { Fetch } from "./api";
import { notChecked, type AskStates } from "./askStates";
import { itemKey, treeLines, waitWord } from "./Band";
import { CardPlace } from "./cardPlace";
import { useConversations } from "./conversations";
import { HandOffNotice } from "./HandOffNotice";
import { age, itemTarget, type BandItem, type BandTree, type Placed } from "./lineage";
import { Mark, type WaitMarkValue } from "./Mark";
import { NeedItem } from "./NeedItem";
import { PermissionCard } from "./PermissionCard";
import { settles } from "./settle";
import type { Conversation as ConversationDoc } from "./types";
import type { SessionWaits } from "./waits";

// waitOf is the session whose harness wait item shows: its own, or the one
// merged into a question, if any.
export function waitOf(item: BandItem): Placed | undefined {
  return item.kind === "wait" ? item.entry : item.wait;
}

// waitsIn says which sessions of trees have a card or a hand-off notice to
// show in place: each harness wait, and each one merged into a question.
function waitsIn(trees: readonly BandTree[]): string[] {
  const ids = new Set<string>();
  for (const tree of trees) {
    for (const item of tree.items) {
      const wait = waitOf(item);
      if (wait !== undefined) {
        ids.add(wait.task.id);
      }
    }
  }
  return [...ids];
}

// InPlace is what the entries' cards need: each session's conversation as last
// read, and what to tell once a card is answered.
export interface InPlace {
  conversations: ReadonlyMap<string, ConversationDoc>;
  answered: () => void;
}

// useInPlace reads the conversations of the sessions trees shows in place, and
// of the ids in also. An answer is a tick of its own, so an answered card goes
// without waiting for the timer. While the connection is lost it reads nothing.
export function useInPlace(
  trees: readonly BandTree[],
  also: readonly string[],
  { fetchFn, tick = 0, lost, onRefused, onAnswered }: { fetchFn?: Fetch | undefined; tick?: number | undefined; lost: boolean; onRefused?: (() => void) | undefined; onAnswered?: (() => void) | undefined },
): InPlace {
  const [answers, setAnswers] = useState(0);
  const ids = lost ? [] : [...new Set([...waitsIn(trees), ...also])];
  const conversations = useConversations(lost ? undefined : fetchFn, ids, tick + answers, onRefused);
  return {
    conversations,
    answered: () => {
      setAnswers((n) => n + 1);
      onAnswered?.();
    },
  };
}

// SessionEntry draws a session as a button: its mark, name, workspace and age,
// then what follows them (the wait's word, or a closing message's line). wait
// is the mark its wait draws in place of its harness mark. name is its name to
// the guard for buttons that move (settle.tsx).
export function SessionEntry({ placed: { task, workspace }, after, afterClass, wait, name, now, onSelect }: { placed: Placed; after: string; afterClass: string; wait?: WaitMarkValue | undefined; name: string; now: number; onSelect: (id: string) => void }) {
  const ago = age(task.created, now);
  return (
    <button type="button" className="home-entry" onClick={() => onSelect(task.id)} {...settles(name)}>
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
}

// WaitedOn is what shows under a harness wait: its permission card, else its
// hand-off notice, as its conversation's last read has them.
export function WaitedOn({ placed: { task }, inPlace: { conversations, answered }, fetchFn, onRefused }: { placed: Placed; inPlace: InPlace; fetchFn?: Fetch | undefined; onRefused?: (() => void) | undefined }) {
  const conversation = conversations.get(task.id);
  if (task.mark !== "waiting" || conversation === undefined) {
    return null;
  }
  const card = conversation.card;
  if (card !== undefined && fetchFn !== undefined) {
    return (
      <CardPlace key={card.id} className="home-card">
        <PermissionCard taskId={task.id} card={card} fetchFn={fetchFn} onRefused={onRefused} onAnswered={answered} />
      </CardPlace>
    );
  }
  return conversation.notice === undefined ? null : (
    <div className="home-card">
      <HandOffNotice notice={conversation.notice} name={`copy:${task.id}`} />
    </div>
  );
}

interface Props {
  trees: readonly BandTree[];
  // asks is what the person did to each question: App keeps it, so it outlives
  // the screen.
  asks: AskStates;
  waits?: SessionWaits | undefined;
  lost: boolean;
  // figures says each heading shows its number of items: not before every read
  // has answered, nor while the connection is lost.
  figures: boolean;
  inPlace: InPlace;
  fetchFn?: Fetch | undefined;
  onRefused?: (() => void) | undefined;
  onSelect: (id: string) => void;
  now: number;
}

// WaitingTrees draws everything that waits on the person, for the home view: a
// heading per tree, naming its top session and its
// number of items, the lines saying its needs can't be read, then its items. A
// harness wait shows its permission card in place, answerable here, or else
// its hand-off notice; a question shows as a NeedItem with its stop mark, with
// the hand-off notice of the wait it was merged with.
export function WaitingTrees({ trees, asks, waits, lost, figures, inPlace, fetchFn, onRefused, onSelect, now }: Props) {
  if (trees.length === 0) {
    return null;
  }
  return (
    <ul className="home-trees">
      {trees.map((tree) => (
        <li key={tree.top.task.id} className="home-tree">
          <button type="button" className="home-tree-heading" onClick={() => onSelect(tree.top.task.id)} {...settles(`tree:${tree.top.task.id}`)}>
            <Mark task={tree.top.task} lost={lost} wait={waits?.get(tree.top.task.id)?.mark} />{" "}
            <span className="home-name" title={tree.top.task.name}>
              {tree.top.task.name}
            </span>{" "}
            <span className="home-workspace">{tree.top.workspace}</span>
            {figures && (
              <>
                {" "}
                <span className="home-figure">{tree.items.length}</span>
              </>
            )}
          </button>
          {treeLines(tree).map((line) => (
            <p key={line} className="home-note">
              {line}
            </p>
          ))}
          <ul className="home-items">
            {tree.items.map((item) => {
              if (item.kind === "wait") {
                return (
                  <li key={itemKey(item)}>
                    <SessionEntry placed={item.entry} after={waitWord(item.entry.task)} afterClass="home-wait" name={itemKey(item)} now={now} onSelect={onSelect} />
                    <WaitedOn placed={item.entry} inPlace={inPlace} fetchFn={fetchFn} onRefused={onRefused} />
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
                    wait={item.raiser === undefined ? undefined : waits?.get(item.raiser.task.id)?.mark}
                    target={target.task.id}
                    onSelect={onSelect}
                    className="home-need"
                  />
                  {item.wait !== undefined && <WaitedOn placed={item.wait} inPlace={inPlace} fetchFn={fetchFn} onRefused={onRefused} />}
                </li>
              );
            })}
          </ul>
        </li>
      ))}
    </ul>
  );
}
