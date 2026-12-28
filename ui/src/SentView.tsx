import { useEffect, useSyncExternalStore } from "react";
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
      return SENT_HELD;
    case "taken":
    case "unknown":
      return SENT_WAITING;
  }
}

// SentView draws a sent message as the conversation draws a prompt. Its text
// is a text child, which React escapes.
export function SentView({ message }: { message: SentMessage }) {
  return (
    <li className={message.state === "sending" ? "prompt sent-message sending" : "prompt sent-message"}>
      <p className="label" role="status">
        {sentLine(message)}
      </p>
      <p className="text">{message.text}</p>
    </li>
  );
}

interface Props {
  sent: SentMessages;
  session: string;
  shown: Shown;
}

// SentList draws the session's sent messages that nothing else on the page
// shows, the oldest first. It works them out from what this draw shows, so
// one goes in the draw its item or the held strip comes in, and keeps that
// afterwards.
export function SentList({ sent, session, shown }: Props) {
  const of = () => sent.of(session);
  const kept = useSyncExternalStore(sent.subscribe, of, of);
  const settled = settle(kept, shown);
  useEffect(() => {
    if (settled !== kept) {
      sent.take(session, shown);
    }
  });
  return (
    <>
      {standing(settled).map((m) => (
        <SentView key={m.id} message={m} />
      ))}
    </>
  );
}
