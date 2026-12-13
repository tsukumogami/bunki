import { useState } from "react";
import { answerRequest, type Answer, type Fetch } from "./api";
import type { Card } from "./types";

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
// child, which React escapes.
export function PermissionCard({ taskId, card, fetchFn, onRefused, onAnswered }: Props) {
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  const answer = async (a: Answer) => {
    setBusy(true);
    setNote(null);
    const r = await answerRequest(fetchFn, taskId, card.id, a);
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
        setNote("This request has already ended.");
        onAnswered();
        return;
      case "gone":
        setNote("This task is no longer listed.");
        return;
      case "failed":
        setNote("bunki isn't responding. Try again.");
        return;
    }
  };

  return (
    <section className="permission-card" aria-label="Permission request">
      <p className="label">Asks to use {card.tool}</p>
      <pre className="text">{card.text}</pre>
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void answer("allow")}>
          Allow once
        </button>
        <button type="button" disabled={busy} onClick={() => void answer("deny")}>
          Deny
        </button>
      </div>
      {note !== null && <p className="notice">{note}</p>}
    </section>
  );
}
