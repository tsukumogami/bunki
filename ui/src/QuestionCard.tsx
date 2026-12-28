import { useEffect, useId, useRef, useState } from "react";
import type { QuestionPick, QuestionReply, QuestionResult } from "./api";
import { CardPlace } from "./cardPlace";
import type { Item, PermissionOutcome, Question, QuestionPart } from "./types";

// TEXT_LIMIT is how many characters a typed answer may have. The core refuses
// a longer one, counting code points, so the card counts them too.
export const TEXT_LIMIT = 2000;

// The sentences for a question answered in the session's terminal, by why
// (answer_in_session); IN_TERMINAL is for a reason this page doesn't know. A
// session bunki runs itself has no terminal, and no question of it has a reason;
// the sentences further down can be said of one, so they promise no terminal.
export const FOR_RECORD =
  "This answer goes into a record that only takes it from the session's terminal, so it can't be given here. Answer it there.";
export const STOOD_TOO_LONG =
  "bunki held this question as long as it can and left it to the session, so it can't be answered here any more. Answer it in the session's terminal.";
export const IN_TERMINAL = "This question can't be answered here. Answer it in the session's terminal.";

// What came of a reply.
export const SENT = "Your answer was sent.";
export const DISMISSED = "Question closed here with no answer sent. If the session has a terminal, the question still waits there.";
export const NOT_CHOSEN = "Nothing was sent: bunki found no answer in that. The question still waits, so choose again.";
// ENDED is for a reply bunki-core refused as ended. The question may be over or
// left to the session, but one reading of the session that shows no wait is
// enough for the refusal, and the next that shows one makes the same question
// answerable again. The page isn't told which, so this doesn't say it's over, and
// TRY_AGAIN follows it while the card can still be used.
export const ENDED = "Nothing was sent this time: the question couldn't be answered just then.";
export const TRY_AGAIN = "If the question is still shown, you can try again.";
export const NOT_DELIVERED = "Nothing was sent: bunki couldn't reach the session.";
// TAKEN_BACK is for a reply dropped because the session had withdrawn its question.
export const TAKEN_BACK = "Nothing was sent: the session took its question back first.";
// NOT_KNOWN is for a reply bunki-core has without knowing yet whether it went.
// The reply counts, so nothing offers another. The question's line in the
// conversation says how it ended, and then replaces this on the card.
export const NOT_KNOWN =
  "bunki has your reply, but can't tell yet whether it went to the session. The conversation will say once it's known.";
export const UNLISTED = "Nothing was sent: this session is no longer listed.";
// EARLIER follows a refusal when nobody can tell what became of a try before it.
export const EARLIER = "An answer you sent before may have reached the session.";
export const UNSURE = "bunki isn't responding, so this page can't tell whether that was sent. Try again if the question still shows.";

// NOT_OPEN is for a question that went away while the person was typing. The
// page isn't told why: it may have ended in the session, or been left to it.
export const NOT_OPEN = "The question is no longer open here.";

// HELD_BRIEFLY says the card won't wait for long. The core sets how long.
export const HELD_BRIEFLY = "If it isn't answered here soon, the question goes back to the session without an answer.";

// SESSION_REGION names a shaded block to a screen reader, which can't tell
// that it's shaded.
export const SESSION_REGION = "The session's own words";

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

interface SlotProps {
  question: Question | undefined;
  // items is the conversation, which has a line for each question that ended.
  items?: Item[] | undefined;
  onAnswer: (id: string, reply: QuestionReply) => Promise<QuestionResult>;
}

// QuestionSlot is the one place a conversation shows its questions: the card
// of the one it has now and, under it, for one that went away, a reply that
// failed and the text the person typed and didn't send. Mount it anew for each
// conversation shown: what it keeps, and where onAnswer sends, belong to one
// session.
export function QuestionSlot({ question, items, onAnswer }: SlotProps) {
  // seen is every question shown here and not closed since, newest first. A
  // card keeps its place in it by id, and with it what was typed. It's null
  // until the first question, and the slot draws nothing until then.
  const [seen, setSeen] = useState<Question[] | null>(null);
  // newest is the id of the last question to come, closed since or not.
  const [newest, setNewest] = useState("");
  if (question !== undefined && !seen?.some((q) => q.id === question.id)) {
    setSeen([question, ...(seen ?? [])]);
    setNewest(question.id);
  }
  // A card that goes while the focus is in it would leave the focus nowhere.
  // It then goes to the main area, as on a change of view (App.tsx), so the
  // next Tab stays in the conversation. A card can go on any draw, so this
  // looks after each one.
  const slot = useRef<HTMLDivElement>(null);
  const focused = useRef(false);
  useEffect(() => {
    if (focused.current && document.activeElement === document.body) {
      focused.current = false;
      slot.current?.closest<HTMLElement>(".main")?.focus({ preventScroll: true });
    }
  });
  if (seen === null) {
    return null;
  }
  return (
    <div
      ref={slot}
      onFocus={() => {
        focused.current = true;
      }}
      onBlur={() => {
        focused.current = false;
      }}
    >
      {seen.map((q) => {
        const now = q.id === question?.id;
        return (
          <QuestionCard
            key={q.id}
            question={now ? question : q}
            here={now}
            latest={q.id === newest}
            outcome={items?.find((item) => item.id === `request-${q.id}`)?.outcome}
            onAnswer={onAnswer}
            onClose={() => setSeen((all) => (all ?? []).filter((other) => other.id !== q.id))}
          />
        );
      })}
    </div>
  );
}

// questionControls are what a click on the card can press, the topmost first.
// A choice's label stands for the radio or checkbox in it.
function questionControls(place: HTMLElement): HTMLElement[] {
  return (["label", "textarea", "button"] as const).flatMap((tag) => Array.from<HTMLElement>(place.querySelectorAll(tag)));
}

interface Props {
  question: Question;
  // here says the session's conversation still holds the question.
  here: boolean;
  // latest says no newer question has come since.
  latest: boolean;
  // outcome is how the question ended, once the conversation has its line.
  outcome: PermissionOutcome | undefined;
  // onAnswer sends the reply for the question id, the one this card shows,
  // so a click can't answer a newer question.
  onAnswer: (id: string, reply: QuestionReply) => Promise<QuestionResult>;
  // onClose drops what the card keeps of a question that's over.
  onClose: () => void;
}

// QuestionCard shows what a session asked the person: each question with its
// options, one choice or several, and a text of the person's own. Send answer
// sends the choices by their places and Dismiss closes the question with no
// answer; once either went, nothing on the card can be used again. A reply
// refused as ended leaves the card usable for as long as it shows. A question
// that's answered in the session's terminal shows the same words with nothing
// to click. One that's over shows only what came of the reply, until the next
// question, or, until the person closes it, that the reply failed and what they
// typed and didn't send.
//
// The session's words go in as text children, which React escapes, and only
// inside each question's one .question-words block, which is shaded and named
// for a screen reader, so a person can tell them from bunki's.
function QuestionCard({ question, here, latest, outcome, onAnswer, onClose }: Props) {
  const id = useId();
  const [drafts, setDrafts] = useState<Record<number, Draft>>({});
  const [busy, setBusy] = useState(false);
  const [closed, setClosed] = useState(false);
  // settled says the person's reply went through, so nothing typed is unsent.
  const [settled, setSettled] = useState(false);
  // unsure says an answer went out and nobody can tell whether it arrived.
  const [unsure, setUnsure] = useState(false);
  // failed says the last reply didn't go through or nobody can tell. The page
  // reads the conversation again right after, and that read may have neither
  // the question nor a line, so the card stays to say it.
  const [failed, setFailed] = useState(false);
  const [note, setNote] = useState("");
  // notKnown says bunki-core has the reply and hasn't said whether it went.
  const [notKnown, setNotKnown] = useState(false);
  if (notKnown && outcome !== undefined) {
    setNotKnown(false);
    if (outcome === "answered" || outcome === "dismissed") {
      setNote(outcome === "answered" ? SENT : DISMISSED);
    } else {
      // The reply was dropped, so what was typed is unsent after all.
      setSettled(false);
      setFailed(true);
      setNote(outcome === "withdrawn" ? TAKEN_BACK : NOT_DELIVERED);
    }
  }
  // sending stops a second click made before the first one is drawn.
  const sending = useRef(false);
  const card = useRef<HTMLElement>(null);
  const status = useRef<HTMLParagraphElement>(null);
  const focused = useRef(false);

  const parts = question.questions;
  // While a reply is on its way nobody knows yet whether it went, so the card
  // stays as it is until then.
  const over = !here && !busy;
  const open = answerable(question) && !closed && !over;
  const draftOf = (at: number) => drafts[at] ?? NOTHING;
  const change = (at: number, next: Partial<Draft>) => setDrafts((d) => ({ ...d, [at]: { ...(d[at] ?? NOTHING), ...next } }));
  const picks = parts.map((_, at) => pickOf(draftOf(at), at)).filter((p) => p !== null);
  const tooLong = picks.some((p) => characters(p.text) > TEXT_LIMIT);

  // A question that closes by itself takes the text box the person was typing
  // in with it, so the focus goes to the card rather than to nothing.
  useEffect(() => {
    if (!open && focused.current && document.activeElement === document.body) {
      card.current?.focus({ preventScroll: true });
    }
  }, [open]);

  const send = async (reply: QuestionReply) => {
    if (sending.current) {
      return;
    }
    sending.current = true;
    setBusy(true);
    setNote("");
    setFailed(false);
    const r = await onAnswer(question.id, reply);
    sending.current = false;
    setBusy(false);
    if (r.ok) {
      setClosed(true);
      setSettled(true);
      setNote(reply === "dismiss" ? DISMISSED : SENT);
    } else if (r.reason === "not_known") {
      // The reply counts, so the card is as after one that went.
      setClosed(true);
      setSettled(true);
      setNotKnown(true);
      // It still waited until this reply, so no earlier try had reached it.
      setUnsure(false);
      setNote(NOT_KNOWN);
    } else {
      setFailed(r.reason !== "not_chosen" && r.reason !== "credential");
      switch (r.reason) {
        case "credential":
          return;
        case "not_chosen":
          // The question still waits, so no earlier try had reached it.
          setUnsure(false);
          setNote(NOT_CHOSEN);
          break;
        case "failed":
          setUnsure((was) => was || reply !== "dismiss");
          setNote(UNSURE);
          break;
        case "ended":
          setNote(ENDED);
          break;
        case "not_delivered":
          setClosed(true);
          // It still waited until now, so no earlier try had reached it.
          setUnsure(false);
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

  const nameOf = (at: number) => (parts.length === 1 ? "Question" : `Question ${at + 1} of ${parts.length}`);
  // typed is, by place, what the person typed that never went out.
  const typed = parts.map((_, at) => (settled || draftOf(at).text.trim() === "" ? "" : draftOf(at).text));
  if (over && (settled ? !latest : !failed && typed.every((text) => text === ""))) {
    return null;
  }
  const frame = {
    className: over && settled ? "question-card question-done" : "question-card",
    "aria-label": "Question from the session",
    tabIndex: -1,
    ref: card,
    onFocus: () => {
      focused.current = true;
    },
    onBlur: () => {
      focused.current = false;
    },
  };
  // Its key keeps it one element when the question goes, and with it the focus.
  const said = (
    <p key="status" className="question-status" role="status" tabIndex={-1} ref={status}>
      {note}
      {(note === ENDED || note === UNLISTED) && unsure && ` ${EARLIER}`}
      {note === ENDED && open && ` ${TRY_AGAIN}`}
    </p>
  );
  if (over && settled) {
    // Nothing is left to press, so the room above the card goes too.
    return (
      <CardPlace arrows controls={questionControls} className="question-over">
        <section {...frame}>{said}</section>
      </CardPlace>
    );
  }
  if (over) {
    return (
      <CardPlace arrows controls={questionControls}>
        <section {...frame}>
          <p className="question-lead">{NOT_OPEN}</p>
          {failed && said}
          {typed.map((text, at) => text !== "" && <Typed key={at} name={parts.length === 1 ? undefined : nameOf(at)} text={text} unsure={unsure} />)}
          <div className="question-actions">
            <button type="button" onClick={onClose}>
              Close
            </button>
          </div>
        </section>
      </CardPlace>
    );
  }

  return (
    <CardPlace arrows controls={questionControls}>
      <section {...frame}>
        <p className="question-lead">
          This session asks you something. {SESSION_WORDS}
          {open && ` ${HELD_BRIEFLY}`}
        </p>
        {parts.map((part, at) => (
          <Part
            key={at}
            id={`${id}-${at}`}
            name={nameOf(at)}
            part={part}
            draft={draftOf(at)}
            open={open}
            busy={busy}
            typed={open ? "" : (typed[at] ?? "")}
            unsure={unsure}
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
            <button type="button" disabled={busy} title="Closes the question here and sends no answer" onClick={() => void send("dismiss")}>
              Dismiss
            </button>
          </div>
        )}
        {said}
      </section>
    </CardPlace>
  );
}

function answeredLine(answered: number, all: number): string {
  const line = `${answered} of ${all} questions answered.`;
  if (answered === 0 || answered === all) {
    return line;
  }
  return `${line} ${all - answered === 1 ? "The other one goes" : "The others go"} out without an answer.`;
}

// Typed is a text of the person's that never went out, or that may not have.
function Typed({ name, text, unsure }: { name?: string | undefined; text: string; unsure: boolean }) {
  return (
    <div className="question-unsent">
      {name !== undefined && <p className="question-name">{name}</p>}
      <p className="question-name">What you typed, {unsure ? "maybe not sent" : "not sent"}:</p>
      <p className="question-typed">{text}</p>
    </div>
  );
}

interface PartProps {
  id: string;
  name: string;
  part: QuestionPart;
  draft: Draft;
  open: boolean;
  busy: boolean;
  // typed is what to keep on show of the person's text once the question
  // can't be answered here, or "".
  typed: string;
  unsure: boolean;
  onChange: (next: Partial<Draft>) => void;
}

// Part is one question. Its choices are one group, named by the question, so
// a screen reader says what is being chosen, and the radios of a question that
// takes one answer share a name, so the arrow keys move between them.
function Part({ id, name, part, draft, open, busy, typed, unsure, onChange }: PartProps) {
  const type = part.multiple ? "checkbox" : "radio";
  const length = characters(draft.text);
  const tooLong = draft.own && length > TEXT_LIMIT;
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
      <div className="question-words" role="group" aria-label={SESSION_REGION}>
        <div className="question-asked" id={`${id}-text`}>
          {part.header !== "" && part.header !== undefined && <p className="question-header">{part.header}</p>}
          <p>{part.text}</p>
        </div>
        {part.options.map((option, at) => {
          const described = option.description !== "" && option.description !== undefined;
          const sampled = option.preview !== undefined && option.preview !== "";
          const about = [described ? `${id}-${at}-about` : "", sampled ? `${id}-${at}-sample` : ""].filter((s) => s !== "").join(" ");
          const words = <span className="question-label">{option.label}</span>;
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
                <p className="question-about" id={`${id}-${at}-about`}>
                  {option.description}
                </p>
              )}
              {/* A long preview scrolls in its box, which Tab reaches. */}
              {sampled && (
                <div className="question-about question-preview" role="group" aria-label={`Preview of choice ${at + 1}`} tabIndex={0}>
                  <pre id={`${id}-${at}-sample`}>{option.preview}</pre>
                </div>
              )}
            </div>
          );
        })}
      </div>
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
            aria-invalid={tooLong ? "true" : undefined}
            aria-describedby={tooLong ? `${id}-long` : undefined}
            onChange={(e) => onChange(part.multiple ? { text: e.target.value, own: true } : { text: e.target.value, own: true, options: [] })}
          />
          {tooLong && (
            <p className="question-long" id={`${id}-long`}>
              {length.toLocaleString("en-US")} of {TEXT_LIMIT.toLocaleString("en-US")} characters: shorten it to send it.
            </p>
          )}
        </div>
      )}
      {/* The question can go to the terminal while the person types. */}
      {typed !== "" && <Typed text={typed} unsure={unsure} />}
    </div>
  );
}
