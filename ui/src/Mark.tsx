import type { ReactNode } from "react";
import type { Mark as MarkValue, TaskEntry } from "./types";

// A session's state is drawn as a shape followed by its word, so no state is
// told apart by colour alone. The shapes are the visual design's
// (docs/wireframes/visual-design/index.html), drawn on its 16 unit grid.
// Every stroke and fill is currentColor: the page's content policy allows no
// inline style, so the colour comes from the state's class and a token in
// styles.css, with the rail's variants under the rail's own selector.

// Row is how one state is drawn: its shape's elements, its word, and the
// class the stylesheet colours it by.
interface Row {
  word: string;
  className: string;
  shape: ReactNode;
}

// goneShape is the design's m-gone: a dashed circle with a slash. A session
// niwa says is gone and one niwa refused a message to because it can't take
// any are drawn with it, since both say the session can't be resumed.
const goneShape = (
  <>
    <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.6" strokeDasharray="3 2" />
    <path d="M4 12 12 4" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
  </>
);

// marks is the one lookup from a mark value to its shape, word and class. A
// mark value added later is one row here and one colour rule in styles.css.
const marks: Record<MarkValue, Row> = {
  // A ring with an arc. The arc sits in a group of its own, which the
  // stylesheet turns; the ring stays outside it and keeps still. Under
  // reduced motion the arc is still drawn and doesn't turn.
  working: {
    word: "Working",
    className: "mark-working",
    shape: (
      <>
        <circle className="mark-ring" cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeWidth="2" opacity="0.35" />
        <g className="mark-arc">
          <path d="M8 2a6 6 0 0 1 6 6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        </g>
      </>
    ),
  },
  // A filled gold diamond: the next message is the person's.
  your_turn: {
    word: "Your turn",
    className: "mark-your-turn",
    shape: <path d="M8 1.5 14.5 8 8 14.5 1.5 8Z" fill="currentColor" />,
  },
  // The same gold diamond with an exclamation mark knocked out of it: the
  // session is stopped on something the person has to answer, a permission
  // request, a question or a dialog. It's the design's symbol for a session
  // asking permission, and the stylesheet fills the knocked-out parts with
  // the surface the mark sits on.
  waiting: {
    word: "Waiting on you",
    className: "mark-asks",
    shape: (
      <>
        <path d="M8 1.5 14.5 8 8 14.5 1.5 8Z" fill="currentColor" />
        <rect className="mark-knock" x="7" y="4.6" width="2" height="4.6" rx="1" />
        <circle className="mark-knock" cx="8" cy="11" r="1.1" />
      </>
    ),
  },
  // A hollow circle.
  not_running: {
    word: "Not running",
    className: "mark-not-running",
    shape: <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.8" />,
  },
  // A dotted circle around a dot.
  unknown: {
    word: "Unknown",
    className: "mark-unknown",
    shape: (
      <>
        <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.8" strokeDasharray="1.2 2.4" strokeLinecap="round" />
        <circle cx="8" cy="8" r="1.4" fill="currentColor" />
      </>
    ),
  },
  // The design's m-gone: niwa says the session's job no longer exists.
  gone: {
    word: "Session gone",
    className: "mark-gone",
    shape: goneShape,
  },
};

// waitRow is the new Waiting mark: a ring with a clock hand, in the idle
// colour. It isn't gold: a session drawn with it waits on checks, another
// session, a time or something else, not on the person.
const waitRow: Row = {
  word: "Waiting",
  className: "mark-wait",
  shape: (
    <>
      <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="M8 4.6V8l2.6 1.6" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
    </>
  ),
};

// UnarmedShape is the Unarmed fault's shape: an outlined triangle with a bar
// and a dot inside, drawn in the danger colour. It's the only triangle among
// the marks, so a fault reads as a family of its own: the session isn't
// interactive and stopped with nothing that will wake it. A collapsed tree
// node draws it too, beside its count.
export function UnarmedShape() {
  return (
    <>
      <path d="M8 1.8 14.6 13.6H1.4Z" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" />
      <path d="M8 6v3.6" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
      <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
    </>
  );
}

const unarmedRow: Row = { word: "Unarmed", className: "mark-unarmed", shape: <UnarmedShape /> };

// WaitMarkValue is the mark a session's wait draws in place of its harness
// mark (waits.ts): Waiting on you, Your turn, Waiting or Unarmed.
export type WaitMarkValue = "waiting" | "your_turn" | "wait" | "unarmed";

// goneLabels are the words a session shows in place of its mark once niwa
// refused a message to it with a reason saying it can't take messages any
// more. The harness process may still be idle then, so the mark alone would
// read Your turn for a session nobody can answer.
export const goneLabels: Record<string, string> = {
  "instance-gone": "Instance gone",
  "job-entry-gone": "Session gone",
  "transcript-gone": "Record gone",
  "unknown-target": "Unknown to niwa",
};

// GONE_FALLBACK is shown for a reason goneLabels doesn't hold.
export const GONE_FALLBACK = "Can't take messages";

// refused is how a session that can't take messages is drawn, whatever its
// mark value. It isn't a mark value, so it has no row in marks, and its word
// is the reason's.
const refused: Row = { word: GONE_FALLBACK, className: "mark-refused", shape: goneShape };

// Marked is the part of a session entry a mark is drawn from.
export type Marked = Pick<TaskEntry, "mark" | "can_message" | "message_reason">;

// goneReason is the reason a session can't take messages, or undefined when
// it can. Only an explicit can_message false counts, as for the message box.
export function goneReason(t: Marked | undefined): string | undefined {
  return t?.can_message === false ? (t.message_reason ?? "") : undefined;
}

// rowFor picks the state an entry is drawn in. While the connection is lost
// nothing the page holds can be trusted, so every entry reads Unknown, one
// that can't take messages included. A gone mark comes next, then a refusal,
// then the mark the session's wait draws, then the mark value, and a value
// the page doesn't know reads Unknown.
function rowFor(task: Marked, lost: boolean, wait?: WaitMarkValue): Row {
  if (lost) {
    return marks.unknown;
  }
  if (task.mark === "gone") {
    return marks.gone;
  }
  const reason = goneReason(task);
  if (reason !== undefined) {
    return Object.hasOwn(goneLabels, reason) ? { ...refused, word: goneLabels[reason] ?? GONE_FALLBACK } : refused;
  }
  if (wait === "wait") {
    return waitRow;
  }
  if (wait === "unarmed") {
    return unarmedRow;
  }
  if (wait !== undefined) {
    return marks[wait];
  }
  return Object.hasOwn(marks, task.mark) ? marks[task.mark] : marks.unknown;
}

// markWord is the word Mark gives task's state, for a line that names the
// state in words beside a compact mark.
export function markWord(task: Marked, lost = false, wait?: WaitMarkValue): string {
  return rowFor(task, lost, wait).word;
}

// Mark draws a session's state: its shape, then its word. The shape is
// hidden from assistive technology, which hears the word once. lost says the
// last read of the session list got no answer. compact draws the shape
// alone, as the design's rail rows do: the word stays in the text, hidden
// from sight but heard by assistive technology. wordless leaves the word out
// altogether, for a place whose own text already says it (a band entry's
// second line), so it's heard once there too. wait is the mark the
// session's wait draws in place of its harness mark, and wordId names the
// word for a label that points at it.
export function Mark({
  task,
  lost = false,
  compact = false,
  wordless = false,
  wait,
  wordId,
}: {
  task: Marked;
  lost?: boolean;
  compact?: boolean;
  wordless?: boolean;
  wait?: WaitMarkValue | undefined;
  wordId?: string | undefined;
}) {
  const row = rowFor(task, lost, wait);
  return (
    <span className={compact ? `mark compact ${row.className}` : `mark ${row.className}`}>
      <svg className="mark-shape" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        {row.shape}
      </svg>
      {!wordless && (
        <span className="mark-word" id={wordId}>
          {row.word}
        </span>
      )}
    </span>
  );
}

// StopValue is a need's stop mark: whether its raiser is stopped on it. A
// need whose raiser read can't tell (none) draws no stop mark; NeedItem says
// so in words on its raiser line instead.
export type StopValue = "holding" | "not_holding";

// stopMarks is the second table, the need marks. Both are gold, since both
// sit on something waiting on the person, and both are diamonds, the
// family that means a turn waits on someone; each has a shape of its own so
// neither is told apart by colour alone.
export const stopMarks: Record<StopValue, Row> = {
  // The filled gold diamond with two bars knocked out, a pause: the raiser
  // is stopped on this need, and the need is holding it up. The knocked-out
  // bars take the surface under the mark, as the Waiting on you mark's do.
  holding: {
    word: "Session is stopped on this",
    className: "mark-holding",
    shape: (
      <>
        <path d="M8 1.5 14.5 8 8 14.5 1.5 8Z" fill="currentColor" />
        <rect className="mark-knock" x="5.7" y="5.2" width="1.6" height="5.6" rx="0.8" />
        <rect className="mark-knock" x="8.7" y="5.2" width="1.6" height="5.6" rx="0.8" />
      </>
    ),
  },
  // An outlined gold diamond with a small chevron pointing on: the raiser
  // has moved past this need. Its outline is wider and thinner than the
  // design's reserved idle diamond (m-idle), so the two never read alike.
  not_holding: {
    word: "Session isn't stopped on this",
    className: "mark-not-holding",
    shape: (
      <>
        <path d="M8 1.8 14.2 8 8 14.2 1.8 8Z" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round" />
        <path d="M7.1 6.2 8.9 8 7.1 9.8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
      </>
    ),
  },
};

// stopWord is a stop mark's word, or "" for none.
export function stopWord(stop: StopValue | "none"): string {
  return stop === "none" ? "" : stopMarks[stop].word;
}

// StopMark draws a need's stop mark with the same markup as Mark: the
// shape, hidden from assistive technology, then the word, which wordId
// names for a label that points at it. none draws nothing.
export function StopMark({ stop, wordId }: { stop: StopValue | "none"; wordId?: string | undefined }) {
  if (stop === "none") {
    return null;
  }
  const row = stopMarks[stop];
  return (
    <span className={`mark ${row.className}`}>
      <svg className="mark-shape" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        {row.shape}
      </svg>
      <span className="mark-word" id={wordId}>
        {row.word}
      </span>
    </span>
  );
}
