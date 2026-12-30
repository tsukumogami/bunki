import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { heldWords, inputBlocks, leftOutWords, resultPieces, SENTENCES, statusSentence, type CallAnswer, type CallResult, type CallText, type OutputWords, type Piece } from "./output";
import { settles } from "./settle";
import type { CallFact } from "./types";

// OutputCall is one call of the open row. note is what the row says of how it
// ended, or "".
export interface OutputCall {
  id: string;
  kind: CallFact["kind"];
  words: OutputWords;
  note: string;
  state: CallFact["state"];
  endedAt?: string | undefined;
  size?: number | undefined;
}

type ShownCall = Pick<OutputCall, "kind" | "words" | "state">;

// OpenOutput is what is open in the tab: a row's words, its calls, and the one of
// them whose text is shown. Whoever opens a row with one call names that call in
// picked, so that its text stays when more calls join the row. agent is there for
// a row of an agent's.
export interface OpenOutput {
  session: string;
  agent?: string | undefined;
  words: OutputWords;
  calls: readonly OutputCall[];
  picked?: string | undefined;
}

export const NOTHING_OPEN = "Nothing is open. Press a row in the conversation to read what it gave.";
export const TRY_AGAIN = "Try again";
export const BACK = "All calls of this row";
export const TO_AGENT = "Back to the agent";

// ReadCall reads one call's text, and ends when signal does.
export type ReadCall = (session: string, call: string, agent: string | undefined, signal: AbortSignal) => Promise<CallAnswer>;

// Refresh reads again the part of the conversation, or of the agent's, that holds
// the call, and ends when signal does. It says whether that part was read, so that
// bunki-core knows its calls.
// search allows it to look through the record for that part when it isn't at hand.
export type Refresh = (call: string, signal: AbortSignal, search: boolean) => Promise<boolean>;

// Unsure is why a call without an end can't be said to run although its session or its
// agent is at work: what tells how the call went on is unread, or the call has left it.
export type Unsure = "unread" | "left";

// RUNNING_MS is how long after an answer a running call is asked for again. The
// issue gives its result 2 seconds to show, and the conversation, which tells that
// the call ended, is read less often than that.
export const RUNNING_MS = 1000;

function WordsOf({ words }: { words: OutputWords }) {
  return (
    <bdi>
      {words.text}
      {words.file !== undefined && (
        <>
          {" "}
          <bdi>{words.file}</bdi>
        </>
      )}
    </bdi>
  );
}

// HandOn is told when what has the focus is about to go from the page.
const HandOn = createContext<(() => void) | undefined>(undefined);

// useHandOn hands on the focus when it's on the element of box as that goes.
function useHandOn<E extends HTMLElement>(box: RefObject<E | null>): void {
  const handOn = useRef<(() => void) | undefined>(undefined);
  const now = useContext(HandOn);
  useLayoutEffect(() => {
    handOn.current = now;
  });
  // The cleanup runs while the element is still on the page.
  useLayoutEffect(() => {
    const el = box.current;
    return () => {
      if (el !== null && document.activeElement === el) {
        handOn.current?.();
      }
    };
  }, [box]);
}

// TextBox is one box of a call's text. It takes the focus, so that a key can
// reach it, select in it and scroll it.
function TextBox({ label, name, pieces }: { label: string | undefined; name: string; pieces: readonly Piece[] }) {
  const box = useRef<HTMLPreElement>(null);
  useHandOn(box);
  return (
    <>
      {label !== undefined && (
        <p className="output-label" aria-hidden="true">
          {label}
        </p>
      )}
      <pre className="output-text" ref={box} dir="ltr" tabIndex={0} role="group" aria-label={name}>
        {pieces.map((p, i) =>
          "text" in p ? (
            <code key={i}>{p.text}</code>
          ) : (
            <span key={i} className="output-gap">
              {leftOutWords(p.leftOut)}
            </span>
          ),
        )}
      </pre>
    </>
  );
}

// Answer is what a call gave. label stands above its box when something else
// comes before it.
function Answer({ result, label }: { result: CallResult; label?: string }) {
  const output = resultPieces(result);
  return (
    <>
      {output.length > 0 && <TextBox label={label} name="Output" pieces={output} />}
      {heldWords(result).map((words) => (
        <p key={words} className="output-note">
          {words}
        </p>
      ))}
      {result.rest_gone && <p className="output-note">{SENTENCES.restGone}</p>}
      {output.length === 0 && result.images === 0 && result.others === 0 && !result.rest_gone && <p className="output-note">{SENTENCES.empty}</p>}
    </>
  );
}

// Texts are a call's texts, what it gave before what it was given. The lines of a
// change come first of all, and what a change that went well answered says nothing
// they don't, so it's left out, also while awaited says that the conversation will still
// tell how the change went. One that was refused, didn't finish or can't be told of has
// its answer.
function Texts({ doc, call, awaited }: { doc: CallText; call: ShownCall; awaited: boolean }) {
  const blocks = inputBlocks(doc.input?.parts ?? [], call.words);
  const lines = blocks.filter((b) => b.label === undefined);
  const result = call.kind === "change" && (call.state === "done" || (call.state === "running" && awaited)) ? undefined : doc.result;
  return (
    <>
      {lines.map((b, i) => (
        <TextBox key={i} label={undefined} name="The change" pieces={b.pieces} />
      ))}
      {result !== undefined && (lines.length > 0 ? <Answer result={result} label="Output" /> : <Answer result={result} />)}
      {blocks.map((b, i) => b.label !== undefined && <TextBox key={i} label={b.label} name={b.label} pieces={b.pieces} />)}
    </>
  );
}

interface CallViewProps {
  session: string;
  agent: string | undefined;
  call: OutputCall;
  live: boolean;
  unsure: Unsure | undefined;
  connected: boolean;
  read: ReadCall;
  refresh: Refresh | undefined;
}

// CallView reads one call's text and shows it. Each call has a view of its own
// (its key), so no answer can show under another call and the text goes with the
// view.
function CallView({ session, agent, call, live, unsure, connected, read, refresh }: CallViewProps) {
  const [doc, setDoc] = useState<CallText | undefined>();
  const [asked, setAsked] = useState(0);
  // answered is what the last answer was asked for. As soon as something else is to be
  // asked for, the call is being read, so nothing is said of it from the answer before.
  const [answered, setAnswered] = useState<string | undefined>();
  // atWork says that a call with no end may still give its result. Once it may not, it's
  // read a last time: it can have ended just before, with no row left to tell of that.
  const atWork = live || unsure !== undefined;
  const asking = JSON.stringify([call.state, call.endedAt, call.size, asked, call.state === "running" && !atWork]);
  const reading = answered !== asking;
  // behind says that the text is from before the connection was lost.
  const [behind, setBehind] = useState(false);
  const latest = useRef({ read, refresh });
  useLayoutEffect(() => {
    latest.current = { read, refresh };
  });

  // search allows the next read to look through the record for the call: when it's opened
  // or come back to, after Try again and once the connection is back, but never because a
  // running call is asked for again. One that was cut off by another read goes on in that.
  const search = useRef(true);

  // A call that ends is read again, and so is every call once the connection is
  // back.
  useEffect(() => {
    if (!connected) {
      search.current = true;
      setBehind(true);
      return;
    }
    const ending = new AbortController();
    const ask = () => latest.current.read(session, call.id, agent, ending.signal);
    setAnswered(undefined);
    void (async () => {
      let answer = await ask();
      if (!ending.signal.aborted && answer.ok && answer.doc.status === "not_in_record") {
        // bunki-core knows a call for a while after a read of its part of the
        // conversation, so that part is read again and the call asked for once
        // more. Only then does the same answer say that the record lost the call.
        // Without that read it may only mean that bunki-core doesn't know it.
        const known = (await latest.current.refresh?.(call.id, ending.signal, search.current)) === true;
        if (!ending.signal.aborted) {
          answer = known ? await ask() : { ok: false, reason: "lost" };
        }
      }
      if (!ending.signal.aborted) {
        search.current = false;
        setDoc(answer.ok ? answer.doc : answer.reason === "gone" ? { schema: "bunki.call/v1", session, call: call.id, status: "record_gone" } : undefined);
        setAnswered(asking);
        setBehind(false);
      }
    })().catch(() => {
      if (!ending.signal.aborted) {
        search.current = false;
        setDoc(undefined);
        setAnswered(asking);
        setBehind(false);
      }
    });
    return () => ending.abort();
  }, [session, agent, call.id, asking, connected]);

  // A running call is asked for until it has a result, while the window can be
  // seen. That its record is gone is an answer too. A call that bunki-core doesn't
  // know any more is read from the start again, its part of the conversation too, and
  // nothing is asked beside that. It's one call, once in RUNNING_MS, and only while the
  // tab shows it: no change that the page is told of names a call. One that left what the
  // page holds is asked for too, since nothing else would tell that it ended.
  const left = unsure === "left";
  const waits = connected && !reading && atWork && call.state === "running" && doc?.status === "no_result";
  useEffect(() => {
    if (!waits) {
      return;
    }
    const ending = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      timer = setTimeout(() => void ask().catch(() => {}).then(() => !ending.signal.aborted && later()), RUNNING_MS);
    };
    const ask = async () => {
      if (document.hidden) {
        return;
      }
      const answer = await latest.current.read(session, call.id, agent, ending.signal);
      if (ending.signal.aborted) {
        return;
      }
      if (!answer.ok) {
        if (answer.reason === "gone") {
          setAsked((n) => n + 1);
        }
      } else if (answer.doc.status === "ok" || answer.doc.status === "record_gone") {
        setDoc(answer.doc);
      } else if (answer.doc.status === "not_in_record" && (!left || agent !== undefined)) {
        // The part of the session's conversation that's read again wouldn't have a call
        // that left it. An agent's can be searched for, once the person asks for that.
        setAsked((n) => n + 1);
      }
    };
    later();
    return () => {
      ending.abort();
      clearTimeout(timer);
    };
  }, [waits, left, session, agent, call.id]);

  let said: string | undefined;
  if (!connected) {
    said = doc === undefined ? SENTENCES.lostEmpty : SENTENCES.lost;
  } else if (behind || (reading && doc?.result === undefined && !(atWork && call.state === "running" && doc?.status === "no_result"))) {
    said = SENTENCES.reading;
  } else if (doc === undefined) {
    said = SENTENCES.unreadable;
  } else if (unsure === "unread" && call.state === "running" && doc.status === "no_result") {
    // It may have ended since, or still run.
    said = SENTENCES.reading;
  } else {
    said = statusSentence(doc.status, call.state, live);
  }
  const onAgain = () => {
    search.current = true;
    setAsked((n) => n + 1);
  };
  const again = connected && !reading && !behind && (doc === undefined || doc.status === "unreadable");
  return <CallBody said={said} doc={doc} call={call} awaited={live || unsure === "unread"} onAgain={again ? onAgain : undefined} />;
}

// Again is the button that reads a call again. A press takes it away, and so does
// the connection when it's lost.
function Again({ onAgain }: { onAgain: () => void }) {
  const button = useRef<HTMLButtonElement>(null);
  useHandOn(button);
  return (
    <button type="button" className="output-again" ref={button} onClick={onAgain}>
      {TRY_AGAIN}
    </button>
  );
}

// CallBody is a call's part of the tab as it stands: what is said of it, and its
// texts where there are any. Without onAgain there's nothing to try again.
export function CallBody({
  said,
  doc,
  call,
  awaited = false,
  onAgain,
}: {
  said: string | undefined;
  doc: CallText | undefined;
  call: ShownCall;
  awaited?: boolean;
  onAgain?: (() => void) | undefined;
}) {
  return (
    <>
      <p className={said === undefined ? "output-arrived" : "output-note"} role="status">
        {said ?? SENTENCES.arrived}
      </p>
      {onAgain !== undefined && <Again onAgain={onAgain} />}
      {doc !== undefined && <Texts doc={doc} call={call} awaited={awaited} />}
    </>
  );
}

// WayBack is the button before the title. It goes when the row is left with the one
// call that's shown.
function WayBack({ label, button, onClick }: { label: string; button: RefObject<HTMLButtonElement | null>; onClick: () => void }) {
  useHandOn(button);
  return (
    <button type="button" className="head-button" ref={button} aria-label={label} title={label} onClick={onClick} {...settles(`output:${label}`)}>
      <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
        <path d="M12 5 7 10l5 5" />
      </svg>
    </button>
  );
}

// CallName is one call in the list of its row's. names are the buttons by their calls.
function CallName({ call, names, onClick }: { call: OutputCall; names: RefObject<Map<string, HTMLButtonElement>>; onClick: () => void }) {
  const button = useRef<HTMLButtonElement>(null);
  useHandOn(button);
  useLayoutEffect(() => {
    const el = button.current;
    const all = names.current;
    if (el !== null) {
      all.set(call.id, el);
    }
    return () => void all.delete(call.id);
  }, [names, call.id]);
  return (
    <button type="button" className="output-call" ref={button} onClick={onClick} {...settles(`output:${call.id}`)}>
      <code className="output-call-name">
        <bdi>{call.words.file ?? call.words.text}</bdi>
      </code>
      {call.note !== "" && <span className="output-call-note">{call.note}</span>}
    </button>
  );
}

// OutputTab is the pane's Output tab: what the open row's calls were given and
// what came back. A row with several calls lists their files, and onPick opens one, or
// with undefined goes back to the list. live says the session is at work and the
// page hears from it, connected that the page hears from bunki at all. refresh
// reads the part of the conversation that the calls are in, or their agent's. onGone
// is called when what has the focus is about to go (SidePane.tsx). onBack leads to the
// agent whose row it is, and takesFocus says once that the person has just come from
// there, so the focus goes to the way back.
export function OutputTab({
  open,
  live,
  unsure,
  connected,
  read,
  refresh,
  onPick,
  onGone,
  onBack,
  takesFocus,
}: {
  open: OpenOutput | undefined;
  live: boolean;
  unsure?: Unsure | undefined;
  connected: boolean;
  read: ReadCall;
  refresh?: Refresh | undefined;
  onPick: (call: string | undefined) => void;
  onGone?: (() => void) | undefined;
  onBack?: (() => void) | undefined;
  takesFocus?: (() => boolean) | undefined;
}) {
  const back = useRef<HTMLButtonElement | null>(null);
  const rows = useRef(new Map<string, HTMLButtonElement>());
  // from is the call a press here left the list for or came back from. The press
  // takes away the button it was on, so the focus moves to what replaced it.
  const from = useRef<string | undefined>(undefined);
  const picked = open?.calls.find((c) => c.id === open.picked) ?? (open?.calls.length === 1 ? open.calls[0] : undefined);
  const shown = picked?.id;
  useEffect(() => {
    if (from.current !== undefined) {
      const next = shown === undefined ? rows.current.get(from.current) : back.current;
      from.current = undefined;
      // The call may have left the row while its text showed.
      if (next == null) {
        onGone?.();
      } else {
        next.focus();
      }
    }
  }, [shown, onGone]);

  useEffect(() => {
    if (takesFocus?.() === true) {
      back.current?.focus({ preventScroll: true });
    }
  }, [takesFocus]);

  if (open === undefined) {
    return <p className="output-note">{NOTHING_OPEN}</p>;
  }
  // The way back leads from one call to its row's list, and from there to the agent.
  const toList = open.calls.length > 1 && picked !== undefined ? () => press(picked.id, undefined) : undefined;
  const label = toList !== undefined ? BACK : TO_AGENT;
  const goBack = toList ?? onBack;
  const press = (id: string, to: string | undefined) => {
    from.current = id;
    onPick(to);
  };
  // After a press here the focus has its next place already.
  const handOn = () => {
    if (from.current === undefined) {
      onGone?.();
    }
  };
  let body: ReactNode;
  if (picked === undefined) {
    body = (
      <ul className="output-calls">
        {open.calls.map((c) => (
          <li key={c.id}>
            <CallName call={c} names={rows} onClick={() => press(c.id, c.id)} />
          </li>
        ))}
      </ul>
    );
  } else {
    body = (
      <CallView
        key={JSON.stringify([open.session, open.agent, picked.id])}
        session={open.session}
        agent={open.agent}
        call={picked}
        live={live}
        unsure={unsure}
        connected={connected}
        read={read}
        refresh={refresh}
      />
    );
  }
  return (
    <HandOn value={handOn}>
      <div className="output">
        <div className="output-title">
          {goBack !== undefined && <WayBack label={label} button={back} onClick={goBack} />}
          <span className="output-title-words">
            <WordsOf words={picked === undefined ? open.words : picked.words} />
          </span>
        </div>
        {body}
      </div>
    </HandOn>
  );
}
