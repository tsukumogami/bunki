import { useMemo, useState } from "react";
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
  if (mark !== "done") {
    return <Mark task={{ mark }} compact wordless />;
  }
  return (
    <svg className="call-check" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <path d="m3.5 8.5 3 3 6-7" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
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

// Rows draws one run of calls. more is how many calls came before those in
// list. live says the session is Working or Waiting on you and the page still
// hears from it: without that, a call with no result can't be told to run.
// Without onOpen nothing can be opened, and the rows are plain text. open is
// the id of the call that's open: the row that holds it shows so, also once
// more calls have joined it. onFold is told before the earlier rows open or
// close, so that who scrolls can leave the button where it is.
export function Rows({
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
  const earlier = earlierCount(rows);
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
        {(all ? rows : rows.slice(earlier)).map((row) => (
          <li key={row.id}>
            <RowView row={row} live={live} open={open !== undefined && row.calls.some((c) => c.id === open)} onOpen={onOpen} />
          </li>
        ))}
      </ul>
    </div>
  );
}
