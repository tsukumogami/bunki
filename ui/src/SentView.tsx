import { useLayoutEffect, useSyncExternalStore } from "react";
import { ITEM_ATTRIBUTE } from "./conversationOrder";
import { settle, standing, type SentMessage, type SentMessages, type Shown } from "./sent";

// What a sent message says of itself until the record has it. Neither claims
// that the session has read it: a busy one takes it up only later.
export const SENDING = "Sending";
export const SENT_WAITING = "Sent, waiting for the session";
export const SENT_HELD = "Waiting to be sent when the turn ends";

// sentLine is a message's label for what the page knows of it.
export function sentLine(m: SentMessage): string {
  switch (m.state) {
    case "sending":
      return SENDING;
    case "held":
      return m.out === undefined ? SENT_HELD : SENT_WAITING;
    case "taken":
    case "unknown":
      return SENT_WAITING;
  }
}

// SentView draws a sent message as the conversation draws a prompt. Its text
// is a text child, which React escapes. The reading place finds it by a name no
// item of the record has, since those hold no space.
export function SentView({ message }: { message: SentMessage }) {
  return (
    <li {...{ [ITEM_ATTRIBUTE]: `sent ${message.id}` }} className="prompt sent-message">
      <p className="label" role="status">
        {sentLine(message)}
      </p>
      <p className="text">{message.text}</p>
    </li>
  );
}

// useStanding gives the session's sent messages that nothing else on the page
// shows, the oldest first. It works them out from what this draw shows, so one
// goes in the draw its item or the held strip comes in, and keeps that
// afterwards, before the draw is painted, so the box can say in time that a
// message was sent.
export function useStanding(sent: SentMessages, session: string, shown: Shown): readonly SentMessage[] {
  const of = () => sent.of(session);
  const kept = useSyncExternalStore(sent.subscribe, of, of);
  const settled = settle(kept, shown);
  useLayoutEffect(() => {
    if (settled !== kept) {
      sent.take(session, shown);
    }
  });
  return standing(settled);
}
