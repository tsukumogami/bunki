import { useEffect, useRef, useState, type ReactNode } from "react";
import { heldWords, inputBlocks, leftOutWords, resultPieces, SENTENCES, statusSentence, type CallAnswer, type CallResult, type CallText, type OutputWords, type Piece } from "./output";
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

// ReadCall reads one call's text, and ends when signal does.
export type ReadCall = (session: string, call: string, agent: string | undefined, signal: AbortSignal) => Promise<CallAnswer>;

// Refresh reads again the part of the conversation, or of the agent's, that holds
// the call. It says whether that part was read and still holds it.
export type Refresh = (call: string) => Promise<boolean>;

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

// TextBox is one box of a call's text. It takes the focus, so that a key can
// reach it, select in it and scroll it.
function TextBox({ label, name, pieces }: { label: string | undefined; name: string; pieces: readonly Piece[] }) {
  return (
    <>
      {label !== undefined && (
        <p className="output-label" aria-hidden="true">
          {label}
        </p>
      )}
      <pre className="output-text" dir="ltr" tabIndex={0} role="group" aria-label={name}>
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
// they don't, so it's left out.
function Texts({ doc, call }: { doc: CallText; call: ShownCall }) {
  const blocks = inputBlocks(doc.input?.parts ?? [], call.words);
  const lines = blocks.filter((b) => b.label === undefined);
  const result = call.kind === "change" && call.state === "done" ? undefined : doc.result;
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
  connected: boolean;
  read: ReadCall;
  refresh: Refresh | undefined;
}

// CallView reads one call's text and shows it. Each call has a view of its own
// (its key), so no answer can show under another call and the text goes with the
// view.
function CallView({ session, agent, call, live, connected, read, refresh }: CallViewProps) {
  const [doc, setDoc] = useState<CallText | undefined>();
  const [reading, setReading] = useState(true);
  const [asked, setAsked] = useState(0);
  const latest = useRef({ read, refresh });
  latest.current = { read, refresh };

  // A call that ends is read again, and so is every call once the connection is
  // back.
  useEffect(() => {
    if (!connected) {
      return;
    }
    const ending = new AbortController();
    const ask = () => latest.current.read(session, call.id, agent, ending.signal);
    setReading(true);
    void (async () => {
      let answer = await ask();
      if (!ending.signal.aborted && answer.ok && answer.doc.status === "not_in_record") {
        // bunki-core knows a call for a while after a read of its part of the
        // conversation, so that part is read again and the call asked for once
        // more. Only then does the same answer say that the record lost the call.
        // Without that read it may only mean that bunki-core doesn't know it.
        const known = (await latest.current.refresh?.(call.id)) === true;
        if (!ending.signal.aborted) {
          answer = known ? await ask() : { ok: false, reason: "lost" };
        }
      }
      if (!ending.signal.aborted) {
        setDoc(answer.ok ? answer.doc : undefined);
        setReading(false);
      }
    })().catch(() => {
      if (!ending.signal.aborted) {
        setDoc(undefined);
        setReading(false);
      }
    });
    return () => ending.abort();
  }, [session, agent, call.id, call.state, call.endedAt, call.size, connected, asked]);

  let said: string | undefined;
  if (!connected) {
    said = doc === undefined ? SENTENCES.lostEmpty : SENTENCES.lost;
  } else if (reading && doc?.result === undefined && !(doc !== undefined && call.state === "running")) {
    said = SENTENCES.reading;
  } else if (doc === undefined) {
    said = SENTENCES.unreadable;
  } else {
    said = statusSentence(doc.status, call.state, live);
  }
  const again = connected && !reading && (doc === undefined || doc.status === "unreadable");
  return <CallBody said={said} doc={doc} call={call} onAgain={again ? () => setAsked(asked + 1) : undefined} />;
}

// CallBody is a call's part of the tab as it stands: what is said of it, and its
// texts where there are any. Without onAgain there's nothing to try again.
export function CallBody({ said, doc, call, onAgain }: { said: string | undefined; doc: CallText | undefined; call: ShownCall; onAgain?: (() => void) | undefined }) {
  return (
    <>
      <p className={said === undefined ? "output-arrived" : "output-note"} role="status">
        {said ?? SENTENCES.arrived}
      </p>
      {onAgain !== undefined && (
        <button type="button" className="output-again" onClick={onAgain}>
          {TRY_AGAIN}
        </button>
      )}
      {doc !== undefined && <Texts doc={doc} call={call} />}
    </>
  );
}

// OutputTab is the pane's Output tab: what the open row's calls were given and
// what came back. A row with several calls lists their files, and onPick opens one, or
// with undefined goes back to the list. live says the session is at work and the
// page hears from it, connected that the page hears from bunki at all. refresh
// reads the part of the conversation that the calls are in, or their agent's.
export function OutputTab({
  open,
  live,
  connected,
  read,
  refresh,
  onPick,
}: {
  open: OpenOutput | undefined;
  live: boolean;
  connected: boolean;
  read: ReadCall;
  refresh?: Refresh | undefined;
  onPick: (call: string | undefined) => void;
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
      (shown === undefined ? rows.current.get(from.current) : back.current)?.focus();
      from.current = undefined;
    }
  }, [shown]);

  if (open === undefined) {
    return <p className="output-note">{NOTHING_OPEN}</p>;
  }
  const several = open.calls.length > 1;
  const press = (id: string, to: string | undefined) => {
    from.current = id;
    onPick(to);
  };
  let body: ReactNode;
  if (picked === undefined) {
    body = (
      <ul className="output-calls">
        {open.calls.map((c) => (
          <li key={c.id}>
            <button
              type="button"
              className="output-call"
              ref={(el) => {
                if (el === null) {
                  rows.current.delete(c.id);
                } else {
                  rows.current.set(c.id, el);
                }
              }}
              onClick={() => press(c.id, c.id)}
            >
              <code className="output-call-name">
                <bdi>{c.words.file ?? c.words.text}</bdi>
              </code>
              {c.note !== "" && <span className="output-call-note">{c.note}</span>}
            </button>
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
        connected={connected}
        read={read}
        refresh={refresh}
      />
    );
  }
  return (
    <div className="output">
      <div className="output-title">
        {several && picked !== undefined && (
          <button type="button" className="head-button" ref={back} aria-label={BACK} title={BACK} onClick={() => press(picked.id, undefined)}>
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
              <path d="M12 5 7 10l5 5" />
            </svg>
          </button>
        )}
        <span className="output-title-words">
          <WordsOf words={picked === undefined ? open.words : picked.words} />
        </span>
      </div>
      {body}
    </div>
  );
}
