import { useState } from "react";
import { answerRequest, type Answer, type Fetch } from "./api";
import type { Card } from "./types";

// ENDED says an answer came too late: the request had already ended.
export const ENDED = "This request has already ended.";

// NOT_DELIVERED says the answer didn't reach the session, where the request
// still stands.
export const NOT_DELIVERED = "Your answer didn't reach the session. Answer it in a terminal attached to the session.";

// NOT_SHOWN says bunki refused an allow because the whole text hadn't been
// shown; the request still waits.
export const NOT_SHOWN = "Nothing was allowed: bunki needs the whole text shown first. Show all, then allow it again.";

// SHOWN_ALL stands where Show all was, once the whole text has been shown.
// That line keeps its room, and a bare gap wouldn't say that the press worked
// when it brought out only a little text.
export const SHOWN_ALL = "All of the text is shown.";

interface Props {
  taskId: string;
  card: Card;
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
  // onAnswered reads the conversation again, so the card goes once the
  // request has ended.
  onAnswered: () => void;
}

// PermissionCard shows a permission request the task's session is waiting
// on, with Allow once and Deny. The command or input goes in as a text
// child, which React escapes. A shortened card offers Show all, and Allow
// once stays off until the whole text has been shown; Deny never waits on
// that. An allow for a shortened card sends the digest of the text the card
// shows, and bunki-core refuses it unless that is the whole text, so the
// rule holds even if this page lets the click through. A card whose text
// names bunki's own data directory says so above it.
export function PermissionCard({ taskId, card, fetchFn, onRefused, onAnswered }: Props) {
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  // shownFor is the id of the request whose whole text has been shown, so a
  // new request starts shortened again.
  const [shownFor, setShownFor] = useState<string | null>(null);
  // A shortened card without its whole text can't show it, so Allow once
  // stays off for it.
  const shownAll = !card.shortened || (shownFor === card.id && card.full_text !== undefined);
  const text = card.shortened && shownAll && card.full_text !== undefined ? card.full_text : card.text;

  const answer = async (a: Answer) => {
    setBusy(true);
    setNote(null);
    const r = await answerRequest(fetchFn, taskId, card.id, a, card.shortened ? text : undefined);
    setBusy(false);
    if (r.ok) {
      onAnswered();
      return;
    }
    switch (r.reason) {
      case "credential":
        onRefused?.();
        return;
      case "ended":
        setNote(ENDED);
        onAnswered();
        return;
      case "not_delivered":
        setNote(NOT_DELIVERED);
        onAnswered();
        return;
      case "not_shown":
        // The request still waits, so the card stays and starts shortened
        // again.
        setShownFor(null);
        setNote(NOT_SHOWN);
        return;
      case "gone":
        setNote("This session is no longer listed.");
        return;
      case "failed":
        setNote("bunki isn't responding. Try again.");
        return;
    }
  };

  return (
    <section className="permission-card" aria-label="Permission request">
      <p className="label">Asks to use {card.tool}</p>
      {card.touches_bunki && <p className="warning">This touches bunki's own files.</p>}
      <pre className="text">{text}</pre>
      {/* The line stays once all is shown, unseen but taking the room it
          took, with SHOWN_ALL over it: without it the buttons would move up
          to where Show all stood, and a second click there would answer the
          request. This covers Show all only: a card that arrives or moves
          under the pointer as a whole can still take a click (bunki#283). */}
      {card.shortened && (
        <p className="shortened">
          <span className={shownAll ? "offer spent" : "offer"} aria-hidden={shownAll}>
            (shortened){" "}
            <button type="button" disabled={shownAll} onClick={() => setShownFor(card.id)}>
              Show all
            </button>
          </span>
          {shownAll && <span>{SHOWN_ALL}</span>}
        </p>
      )}
      <div className="actions">
        <button
          type="button"
          className="permission-allow"
          disabled={busy || !shownAll}
          title={shownAll ? undefined : "Show all of the text first"}
          onClick={() => void answer("allow")}
        >
          Allow once
        </button>
        <button type="button" className="permission-deny" disabled={busy} onClick={() => void answer("deny")}>
          Deny
        </button>
      </div>
      {note !== null && <p className="notice">{note}</p>}
    </section>
  );
}
