import { memo, useMemo, useRef, useState } from "react";
import { Check } from "./Check";
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { agentMark, earlierCount, joinCalls, rowState, rowWords, type AgentMark, type CallRow, type Words } from "./callRows";
import type { CallFact } from "./types";

// Pressed is what a press on a row gives: the row's kind, which says where it
// opens, and the ids of all its calls.
export interface Pressed {
  kind: CallFact["kind"];
  ids: string[];
}

// WordsView draws words that end in an ellipsis where there's no room, with
// all of them in the title. comma puts one after the words, in the text's own
// font also after a file's name, and it stays when they're cut.
export function WordsView({ words, comma = false }: { words: Words; comma?: boolean }) {
  const { text, file } = words;
  const end = comma && ",";
  return (
    <span className={["call-what", file !== undefined && "call-named", comma && "call-goes-on"].filter(Boolean).join(" ")} title={file === undefined ? text : `${text} ${file}`}>
      <span className="call-text">
        {text}
        {file === undefined && end}
      </span>
      {file !== undefined && (
        <>
          {" "}
          {comma ? (
            <span className="call-file">
              <code>{file}</code>
              {end}
            </span>
          ) : (
            <code>{file}</code>
          )}
        </>
      )}
    </span>
  );
}

// An agent that finished has a check. The other shapes are a session's marks.
function AgentShape({ mark }: { mark: AgentMark }) {
  return mark === "done" ? <Check className="call-check" /> : <Mark task={{ mark }} compact wordless />;
}

function RowView({ row, live, open, onOpen }: { row: CallRow; live: boolean; open: boolean; onOpen: ((row: Pressed) => void) | undefined }) {
  const state = rowState(row, live);
  const inside = (
    <>
      {row.kind === "agent" ? <AgentShape mark={agentMark(row, live)} /> : <Icon name={row.kind === "read" || row.kind === "change" ? "file" : "run"} small />}
      <WordsView words={rowWords(row)} />{" "}
      <span className="call-state">
        {state}
        {onOpen !== undefined && <Icon name="on" small />}
      </span>
    </>
  );
  if (onOpen === undefined) {
    return <div className="call-row">{inside}</div>;
  }
  return (
    <button
      type="button"
      className={open ? "call-row call-open" : "call-row"}
      aria-current={open ? "true" : undefined}
      onClick={() => onOpen({ kind: row.kind, ids: row.calls.map((c) => c.id) })}
    >
      {inside}
    </button>
  );
}

// useRowKeys gives each row a key that stays its own while the run changes at
// either end: calls join its last row, and bunki-core leaves out the oldest calls
// of a long run, which can take a shared row's first. A row keeps the key it had
// as long as one of its calls is still there.
function useRowKeys(rows: readonly CallRow[]): string[] {
  const known = useRef<ReadonlyMap<string, string>>(new Map());
  return useMemo(() => {
    const next = new Map<string, string>();
    const taken = new Set<string>();
    const keys = rows.map((row) => {
      const had = row.calls.map((c) => known.current.get(c.id)).find((k) => k !== undefined);
      const key = had === undefined || taken.has(had) ? row.id : had;
      taken.add(key);
      row.calls.forEach((c) => next.set(c.id, key));
      return key;
    });
    known.current = next;
    return keys;
  }, [rows]);
}

// Rows draws one run of calls. more is how many calls came before those in
// list. live says the session is Working or Waiting on you and the page still
// hears from it: without that, a call with no result can't be told to run.
// Without onOpen nothing can be opened, and the rows are plain text. open is
// the id of the call that's open: the row that holds it shows so, also once
// more calls have joined it. onFold is told before the earlier rows open or
// close, so that who scrolls can leave the button where it is.
//
// It's drawn again only when one of these changes, so who draws it has to hand
// over the same list, onOpen and onFold as long as they mean the same, and live
// as true only for a run with a call at work.
export const Rows = memo(function Rows({
  list,
  more = 0,
  live,
  open,
  onOpen,
  onFold,
}: {
  list: readonly CallFact[];
  more?: number | undefined;
  live: boolean;
  open?: string | undefined;
  onOpen?: ((row: Pressed) => void) | undefined;
  onFold?: (() => void) | undefined;
}) {
  const [all, setAll] = useState(false);
  const rows = useMemo(() => joinCalls(list), [list]);
  const keys = useRowKeys(rows);
  const earlier = earlierCount(rows);
  const from = all ? 0 : earlier;
  if (rows.length === 0 && more === 0) {
    return null;
  }
  return (
    <div className="call-rows">
      {more > 0 && <p className="call-left-out">{more === 1 ? "1 earlier call isn't shown" : `${more} earlier calls aren't shown`}</p>}
      {earlier > 0 && (
        <button
          type="button"
          className="call-row call-earlier"
          aria-expanded={all}
          onClick={() => {
            onFold?.();
            setAll(!all);
          }}
        >
          <Icon name={all ? "up" : "down"} small />
          <span>
            {all ? "Hide" : "Show"} {earlier} earlier
          </span>
        </button>
      )}
      <ul className="call-list">
        {rows.slice(from).map((row, i) => (
          <li key={keys[from + i]}>
            <RowView row={row} live={live} open={open !== undefined && row.calls.some((c) => c.id === open)} onOpen={onOpen} />
          </li>
        ))}
      </ul>
    </div>
  );
});
