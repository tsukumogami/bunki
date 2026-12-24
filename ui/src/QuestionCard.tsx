import { useId, useRef, useState } from "react";
import type { QuestionPick, QuestionReply, QuestionResult } from "./api";
import type { Question, QuestionPart } from "./types";

// TEXT_LIMIT is how many characters a typed answer may have. The core refuses
// a longer one, counting code points, so the card counts them too.
export const TEXT_LIMIT = 2000;

// The sentences for a question answered in the session's terminal, by why
// (answer_in_session); IN_TERMINAL is for a reason this page doesn't know.
export const FOR_RECORD =
  "This answer goes into a record that only takes it from the session's terminal, so it can't be given here. Answer it there.";
export const STOOD_TOO_LONG =
  "bunki held this question as long as it can and left it to the session, so it can't be answered here any more. Answer it in the session's terminal.";
export const IN_TERMINAL = "This question can't be answered here. Answer it in the session's terminal.";

// What came of a reply.
export const SENT = "Your answer was sent.";
export const DISMISSED = "Question closed. No answer was sent.";
export const NOT_CHOSEN = "Nothing was sent: bunki found no answer in that. The question still waits, so choose again.";
export const OVER = "Nothing was sent this time: this question is already over.";
export const NOT_DELIVERED = "Nothing was sent: bunki couldn't reach the session.";
export const UNLISTED = "Nothing was sent: this session is no longer listed.";
export const UNSURE = "bunki isn't responding, so this page can't tell whether that was sent. Try again if the question still shows.";

// SESSION_WORDS says which words on the card aren't bunki's.
export const SESSION_WORDS = "The shaded words are the session's own.";

export const OWN_ANSWER = "Your own answer";

// answerable says the person can answer the question on the page, rather
// than only read it there and answer in the session's terminal.
export function answerable(question: Question): boolean {
  return question.answer_in_session === undefined;
}

function terminalSentence(why: string | undefined): string {
  switch (why) {
    case "for_record":
      return FOR_RECORD;
    case "stood_too_long":
      return STOOD_TOO_LONG;
    default:
      return IN_TERMINAL;
  }
}

// Draft is what the person has chosen for one question so far: options by
// their places, and own when their typed text is chosen too, or, where only
// one answer is allowed, instead. The text is kept while it isn't chosen.
interface Draft {
  options: number[];
  own: boolean;
  text: string;
}

const NOTHING: Draft = { options: [], own: false, text: "" };

function characters(text: string): number {
  return [...text].length;
}

// pickOf is the draft as the core takes it, or null while it's no answer.
function pickOf(draft: Draft, question: number): QuestionPick | null {
  const text = draft.own && draft.text.trim() !== "" ? draft.text : "";
  return draft.options.length === 0 && text === "" ? null : { question, options: draft.options, text };
}

interface Props {
  question: Question;
  // onAnswer sends the reply for the question id, the one this card shows,
  // so a click can't answer a newer question.
  onAnswer: (id: string, reply: QuestionReply) => Promise<QuestionResult>;
}

// QuestionCard shows what a session asked the person: each question with its
// options, one choice or several, and a text of the person's own. Send answer
// sends the choices by their places and Dismiss closes the question with no
// answer; once either went, nothing on the card can be used again. A question
// that's answered in the session's terminal shows the same words with nothing
// to click. Mount it with the question's id as its key.
//
// The session's words go in as text children, which React escapes, and only
// inside .question-words blocks, which are shaded, so a person can tell them
// from bunki's.
export function QuestionCard({ question, onAnswer }: Props) {
  const id = useId();
  const [drafts, setDrafts] = useState<Record<number, Draft>>({});
  const [busy, setBusy] = useState(false);
  const [closed, setClosed] = useState(false);
  const [note, setNote] = useState("");
  // sending stops a second click made before the first one is drawn.
  const sending = useRef(false);
  const card = useRef<HTMLElement>(null);
  const status = useRef<HTMLParagraphElement>(null);

  const parts = question.questions;
  const open = answerable(question) && !closed;
  const draftOf = (at: number) => drafts[at] ?? NOTHING;
  const change = (at: number, next: Partial<Draft>) => setDrafts((d) => ({ ...d, [at]: { ...(d[at] ?? NOTHING), ...next } }));
  const picks = parts.map((_, at) => pickOf(draftOf(at), at)).filter((p) => p !== null);
  const tooLong = picks.some((p) => characters(p.text) > TEXT_LIMIT);

  const send = async (reply: QuestionReply) => {
    if (sending.current) {
      return;
    }
    sending.current = true;
    setBusy(true);
    setNote("");
    const r = await onAnswer(question.id, reply);
    sending.current = false;
    setBusy(false);
    if (r.ok) {
      setClosed(true);
      setNote(reply === "dismiss" ? DISMISSED : SENT);
    } else {
      switch (r.reason) {
        case "credential":
          return;
        case "not_chosen":
          setNote(NOT_CHOSEN);
          break;
        case "failed":
          setNote(UNSURE);
          break;
        case "ended":
          setClosed(true);
          setNote(OVER);
          break;
        case "not_delivered":
          setClosed(true);
          setNote(NOT_DELIVERED);
          break;
        case "gone":
          setClosed(true);
          setNote(UNLISTED);
          break;
      }
    }
    // The button that had the focus is gone or was off, so the focus goes to
    // the words that say what happened, unless the person moved it off the
    // card meanwhile.
    const at = document.activeElement;
    if (at === null || at === document.body || card.current?.contains(at) === true) {
      status.current?.focus({ preventScroll: true });
    }
  };

  return (
    <section className="question-card" aria-label="Question from the session" ref={card}>
      <p className="question-lead">This session asks you something. {SESSION_WORDS}</p>
      {parts.map((part, at) => (
        <Part
          key={at}
          id={`${id}-${at}`}
          name={parts.length === 1 ? "Question" : `Question ${at + 1} of ${parts.length}`}
          part={part}
          draft={draftOf(at)}
          open={open}
          busy={busy}
          onChange={(next) => change(at, next)}
        />
      ))}
      {!answerable(question) && <p className="question-elsewhere">{terminalSentence(question.answer_in_session)}</p>}
      {open && parts.length > 1 && (
        <p className="question-count" id={`${id}-count`}>
          {answeredLine(picks.length, parts.length)}
        </p>
      )}
      {open && (
        <div className="question-actions">
          <button
            type="button"
            className="question-send"
            disabled={busy || tooLong || picks.length === 0}
            aria-describedby={parts.length > 1 ? `${id}-count` : undefined}
            onClick={() => void send({ picks })}
          >
            Send answer
          </button>
          <button type="button" disabled={busy} title="Closes the question and sends no answer" onClick={() => void send("dismiss")}>
            Dismiss
          </button>
        </div>
      )}
      <p className="question-status" role="status" tabIndex={-1} ref={status}>
        {note}
      </p>
    </section>
  );
}

function answeredLine(answered: number, all: number): string {
  const line = `${answered} of ${all} questions answered.`;
  if (answered === 0 || answered === all) {
    return line;
  }
  return `${line} ${all - answered === 1 ? "The other one goes" : "The others go"} out without an answer.`;
}

interface PartProps {
  id: string;
  name: string;
  part: QuestionPart;
  draft: Draft;
  open: boolean;
  busy: boolean;
  onChange: (next: Partial<Draft>) => void;
}

// Part is one question. Its choices are one group, named by the question, so
// a screen reader says what is being chosen, and the radios of a question that
// takes one answer share a name, so the arrow keys move between them.
function Part({ id, name, part, draft, open, busy, onChange }: PartProps) {
  const type = part.multiple ? "checkbox" : "radio";
  const length = characters(draft.text);
  const over = draft.own && length > TEXT_LIMIT;
  const pick = (at: number, on: boolean) => {
    if (!part.multiple) {
      onChange({ options: [at], own: false });
      return;
    }
    onChange({ options: part.options.map((_, i) => i).filter((i) => (i === at ? on : draft.options.includes(i))) });
  };

  return (
    <div className="question-part" role={part.multiple ? "group" : "radiogroup"} aria-labelledby={`${id}-name ${id}-text`}>
      <p className="question-name" id={`${id}-name`}>
        {name}
        {open && (part.multiple ? ": choose any number" : ": choose one")}
      </p>
      <div className="question-asked" id={`${id}-text`}>
        {part.header !== "" && part.header !== undefined && <p className="question-words question-header">{part.header}</p>}
        <p className="question-words">{part.text}</p>
      </div>
      {part.options.map((option, at) => {
        const described = option.description !== "" && option.description !== undefined;
        const sampled = option.preview !== undefined && option.preview !== "";
        const about = [described ? `${id}-${at}-about` : "", sampled ? `${id}-${at}-sample` : ""].filter((s) => s !== "").join(" ");
        const words = <span className="question-words question-label">{option.label}</span>;
        return (
          <div className="question-option" key={at}>
            {open ? (
              <label>
                <input
                  type={type}
                  name={id}
                  checked={draft.options.includes(at)}
                  disabled={busy}
                  aria-describedby={about === "" ? undefined : about}
                  onChange={(e) => pick(at, e.target.checked)}
                />
                {words}
              </label>
            ) : (
              words
            )}
            {described && (
              <p className="question-words question-about" id={`${id}-${at}-about`}>
                {option.description}
              </p>
            )}
            {sampled && (
              <pre className="question-words question-about" id={`${id}-${at}-sample`}>
                {option.preview}
              </pre>
            )}
          </div>
        );
      })}
      {open && (
        <div className="question-option">
          <label id={`${id}-own`}>
            <input
              type={type}
              name={id}
              checked={draft.own}
              disabled={busy}
              onChange={(e) => onChange(part.multiple ? { own: e.target.checked } : { own: true, options: [] })}
            />
            {OWN_ANSWER}
          </label>
          <textarea
            rows={2}
            value={draft.text}
            disabled={busy}
            aria-labelledby={`${id}-own ${id}-name ${id}-text`}
            aria-invalid={over ? "true" : undefined}
            aria-describedby={over ? `${id}-long` : undefined}
            onChange={(e) => onChange(part.multiple ? { text: e.target.value, own: true } : { text: e.target.value, own: true, options: [] })}
          />
          {over && (
            <p className="question-long" id={`${id}-long`}>
              {length.toLocaleString("en-US")} of {TEXT_LIMIT.toLocaleString("en-US")} characters: shorten it to send it.
            </p>
          )}
        </div>
      )}
      {/* The question can go to the terminal while the person types. */}
      {!open && draft.text.trim() !== "" && (
        <>
          <p className="question-name">What you typed, not sent:</p>
          <p className="question-typed">{draft.text}</p>
        </>
      )}
    </div>
  );
}
