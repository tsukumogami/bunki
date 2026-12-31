import { useState } from "react";
import type { Fetch } from "./api";
import { CardPlace } from "./cardPlace";
import { useConversations } from "./conversations";
import { HandOffNotice } from "./HandOffNotice";
import type { BandItem, BandTree, Placed } from "./lineage";
import { PermissionCard } from "./PermissionCard";
import type { Conversation as ConversationDoc } from "./types";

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

// useInPlace reads the conversations of the sessions trees shows in place. An
// answer is a tick of its own, so an answered card goes without waiting for the
// timer. While the connection is lost it reads nothing.
export function useInPlace(
  trees: readonly BandTree[],
  { fetchFn, tick = 0, lost, onRefused, onAnswered }: { fetchFn?: Fetch | undefined; tick?: number | undefined; lost: boolean; onRefused?: (() => void) | undefined; onAnswered?: (() => void) | undefined },
): InPlace {
  const [answers, setAnswers] = useState(0);
  const ids = lost ? [] : waitsIn(trees);
  const conversations = useConversations(lost ? undefined : fetchFn, ids, tick + answers, onRefused);
  return {
    conversations,
    answered: () => {
      setAnswers((n) => n + 1);
      onAnswered?.();
    },
  };
}

// showsWaitedOn says WaitedOn draws something for a session, which then says
// what the session waits for.
export function showsWaitedOn({ task }: Placed, { conversations }: InPlace, fetchFn: Fetch | undefined): boolean {
  const conversation = conversations.get(task.id);
  return task.mark === "waiting" && conversation !== undefined && ((conversation.card !== undefined && fetchFn !== undefined) || conversation.notice !== undefined);
}

// WaitedOn is what shows for a harness wait: its permission card, else its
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
