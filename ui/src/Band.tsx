import { notChecked, useAskStates, useShownTrees } from "./askStates";
import { age, itemTarget, type BandItem, type BandTree, type NeedsBand, type Placed } from "./lineage";
import { Mark, markWord, type WaitMarkValue } from "./Mark";
import { NeedItem } from "./NeedItem";
import type { TaskEntry } from "./types";
import { holdWords, type SessionWaits } from "./waits";

// The band's words.
export const BAND_HEADING = "Waiting on you";
export const BAND_EMPTY = "Nothing on this computer is waiting on you.";
// BAND_EMPTY_HERE is BAND_EMPTY in a window with a workspace, which knows of
// that workspace's sessions only.
export const BAND_EMPTY_HERE = "Nothing in this workspace is waiting on you on this computer.";
// BAND_CHOOSE is all the band says in a window that has yet to choose a
// workspace, or whose workspace niwa no longer lists: it lists no session, so
// it can't say what waits.
export const BAND_CHOOSE = "Choose a workspace to see what's waiting on you.";
// BAND_READING stands in for the band's trees until every tree has had a
// first needs answer.
export const BAND_READING = "Reading needs...";
// TROUBLES are the count's ending in each state that has one, and the sentence
// for its hover text and accessible name, or for the band when there's no
// count. An ending has to fit the rail's one heading line, so the rows below
// don't move as it comes and goes.
export const TROUBLES = {
  some_unreadable: { ending: "incomplete", why: "Some sessions' questions can't be read." },
  some_reading: { ending: "reading", why: "Some sessions' questions are still being read." },
  some_old: { ending: "may be old", why: "Some sessions' questions may be out of date." },
};
// LIST_SHORT is the count's ending, and its sentence, while the session list
// came with a problem: a session that waits may not be in it. It comes before
// any of TROUBLES, which are about sessions the list does hold.
export const LIST_SHORT = { ending: "incomplete", why: "Some sessions may be missing." };
// BAND_LOST stands in for the band and the count while the connection is lost.
export const BAND_LOST = "Can't be read: connection lost.";
// The lines under a tree whose needs can't be read, or can only partly be.
export const TREE_FAILED = "This session's needs can't be read.";
export const UPDATE_KOTO = "Update koto to read them.";
export const TREE_UNREAD = "Some of this session's needs can't be read.";
// FAMILY_UNREAD is the note under a tree whose koto read only the session's
// own tree. It's a note, not a failure: the count doesn't end for it.
export const FAMILY_UNREAD = "Needs raised after this session was continued can't be read.";
// TURN_ENDED heads the top sessions at their turn with nothing waiting.
export const TURN_ENDED = "Turn ended";

// waitWords name what a harness wait is stopped on.
export const waitWords: Record<string, string> = holdWords;

// waitWord names a harness wait; a Waiting session whose kind isn't known
// reads as its mark does.
export function waitWord(task: TaskEntry): string {
  const kind = task.wait?.kind;
  return kind !== undefined && Object.hasOwn(waitWords, kind) ? (waitWords[kind] as string) : markWord(task);
}

// treeLines are the lines a tree shows about its needs read: none when it
// was read whole.
export function treeLines(tree: BandTree): string[] {
  if (tree.updateKoto) {
    return [`${TREE_FAILED} ${UPDATE_KOTO}`];
  }
  if (tree.failed) {
    return [TREE_FAILED];
  }
  const lines = tree.unread ? [TREE_UNREAD] : [];
  if (tree.familyUnread) {
    lines.push(`${FAMILY_UNREAD} ${UPDATE_KOTO}`);
  }
  return lines;
}

// countEnding is what follows the count, and in why the sentence that ending is
// short for. There's neither when the list and every tree are read, or before
// the first answers to a whole list. With the connection lost there's no count
// to end, so only the sentence.
// A window that has yet to choose a workspace has neither too.
export function countEnding({ state, listShort, choosing }: NeedsBand): { ending: string; why?: string } {
  if (choosing === true) {
    return { ending: "" };
  }
  if (state === "lost") {
    return { ending: "", why: BAND_LOST };
  }
  const trouble = listShort ? LIST_SHORT : state === "read" || state === "reading" ? undefined : TROUBLES[state];
  return trouble === undefined ? { ending: "" } : { ending: ` · ${trouble.ending}`, why: trouble.why };
}

// headingName is the heading's accessible name when there's a sentence to add.
export function headingName(band: NeedsBand): string | undefined {
  const { why } = countEnding(band);
  return why && `${BAND_HEADING}${band.counted ? ` ${band.count}` : ""}. ${why}`;
}

// bandSentence stands in for the count when there's none: the band is still
// reading, nothing waits, why that can't be said, or that a workspace has to be
// chosen first.
export function bandSentence(band: NeedsBand): string {
  if (band.choosing === true) {
    return BAND_CHOOSE;
  }
  return band.state === "reading" ? BAND_READING : (countEnding(band).why ?? (band.inWorkspace === true ? BAND_EMPTY_HERE : BAND_EMPTY));
}

// itemKey names an item among its tree's.
export function itemKey(item: BandItem): string {
  return item.kind === "wait" ? `wait:${item.entry.task.id}` : `need:${item.need.identity}`;
}

// bandLead is an entry's second line before its age: its state's word, or
// for a harness wait what it's stopped on, and who started it, for example
// "Your turn · started by you" or "Question · started by manager". Who
// started it is left out while its workspace's lineage can't say.
function bandLead({ starter }: Placed, word: string): string {
  if (starter === undefined) {
    return word;
  }
  return `${word} · ${starter.kind === "person" ? "started by you" : `started by ${starter.name}`}`;
}

// BandLine draws an entry's second line: lead, then the age in a span of
// its own as a row's is, so a long lead is cut before the age is. The age
// is left out when the session has no readable creation time.
function BandLine({ lead, created, now }: { lead: string; created: string | null; now: number }) {
  const ago = age(created, now);
  return (
    <span className="band-line">
      <span className="band-lead">{lead}</span>
      {ago !== "" && (
        <span className="band-tail">
          {" · "}
          <span className="age">{ago}</span>
        </span>
      )}
    </span>
  );
}

interface EntryProps {
  entry: Placed;
  className: string;
  lead: string;
  // wait is the mark the session's wait draws in place of its harness mark,
  // as its row in the list has it.
  wait?: WaitMarkValue | undefined;
  selected: string | null;
  onSelect: (id: string) => void;
  now: number;
}

// Entry is a session drawn in the band as a button: its mark's shape, name
// and workspace on the first line, and lead and age on the second.
function Entry({ entry, className, lead, wait, selected, onSelect, now }: EntryProps) {
  const current = entry.task.id === selected;
  return (
    <button
      type="button"
      className={current ? `${className} selected` : className}
      aria-current={current ? "true" : undefined}
      onClick={() => onSelect(entry.task.id)}
    >
      <span className="band-title">
        <Mark task={entry.task} compact wordless wait={wait} />
        <span className="band-name">{entry.task.name}</span>{" "}
        <span className="band-workspace">{entry.workspace}</span>
      </span>{" "}
      <BandLine lead={lead} created={entry.task.created} now={now} />
    </button>
  );
}

// WaitLine is a band heading's line saying what its top session waits for,
// inside the heading's button so it's part of the heading's name.
function WaitLine({ line }: { line: string | undefined }) {
  return (
    line !== undefined && (
      <>
        {" "}
        <span className="band-wait">{line}</span>
      </>
    )
  );
}

interface Props {
  // band is what waits on the person, from needsBand.
  band: NeedsBand;
  // waits holds what each stopped session's wait says, by session id; a
  // tree's heading carries its top session's line and wait mark, and a Turn
  // ended entry its session's wait mark.
  waits?: SessionWaits | undefined;
  selected: string | null;
  // onSelect is called on every click, the selected session's included.
  onSelect: (id: string) => void;
  // now is the time ages are counted from, in milliseconds.
  now: number;
  // notifyLine is the band's last line, about the desktop notification, when
  // there's something to say.
  notifyLine?: string | undefined;
}

// Band opens the rail with what waits on the person: a heading with the
// count of items, then each tree with an item, newest first: a heading
// naming its top session with its mark and the tree's number of items, the
// lines saying its needs can't be read, then its items, harness waits first
// and then needs, by group (holding, not_holding, none), each oldest
// first (needsBand); then "Turn ended" and the top sessions at their turn
// with nothing waiting whose wait is the person's turn or can't be told yet,
// uncounted. A harness wait is a button naming the session and what it's
// stopped on; a need is a NeedItem with its stop mark. Every heading, item
// and entry selects a session.
//
// Until every tree has had a needs answer it says it's reading and shows no
// count, so the first count it draws is the one the reads leave; a slow read
// counts as an answer here. It shows no tree then, or while the connection is
// lost, but one with an ask the person had open, with no number
// (useShownTrees). The heading ends with what the
// list or some tree's read lacks (countEnding). With no item there's no
// count, and a sentence says nothing waits, or why that can't be said.
//
// Gold is for what waits on the person: the heading and its count take it
// only while the band counts an item (the band-waiting class), and each item
// has a gold edge. A tree's heading and the Turn ended entries have none but
// their marks'.
//
// The band's last line says what bunki knows of its notifications: that they
// are off until bunki restarts, once the system has refused one, or on macOS
// that it's asking, isn't showing them, or that bunki can't tell
// (notifySentence).
export function Band({ band, waits, selected, onSelect, now, notifyLine }: Props) {
  const lost = band.state === "lost";
  const asks = useAskStates();
  const trees = useShownTrees(band, asks);
  const settled = band.state !== "reading";
  const { ending, why } = countEnding(band);
  return (
    <section className={band.counted ? "band band-waiting" : "band"} aria-label={BAND_HEADING}>
      <h2 className="band-heading" title={why} aria-label={headingName(band)}>
        {BAND_HEADING}
        {band.counted && (
          <>
            {" "}
            <span className="band-count">{band.count}</span>
          </>
        )}
        {ending !== "" && <span className="band-ending">{ending}</span>}
      </h2>
      {!band.counted && <p className="band-empty">{bandSentence(band)}</p>}
      {trees.length > 0 && (
        <ul className="band-trees">
          {trees.map((tree) => (
            <li key={tree.top.task.id} className="band-tree">
              <button
                type="button"
                className={tree.top.task.id === selected ? "band-tree-heading selected" : "band-tree-heading"}
                aria-current={tree.top.task.id === selected ? "true" : undefined}
                onClick={() => onSelect(tree.top.task.id)}
              >
                <Mark task={tree.top.task} lost={lost} compact wait={waits?.get(tree.top.task.id)?.mark} />
                <span className="band-name">{tree.top.task.name}</span>{" "}
                <span className="band-workspace">{tree.top.workspace}</span>{" "}
                {settled && !lost && <span className="band-figure">{tree.items.length}</span>}
                <WaitLine line={waits?.get(tree.top.task.id)?.line} />
              </button>
              {treeLines(tree).map((line) => (
                <p key={line} className="band-note">
                  {line}
                </p>
              ))}
              {tree.items.length > 0 && (
                <ul className="band-items">
                  {tree.items.map((item) => {
                    const target = itemTarget(tree, item);
                    return (
                      <li key={itemKey(item)}>
                        {item.kind === "wait" ? (
                          <Entry entry={item.entry} className="band-entry" lead={bandLead(item.entry, waitWord(item.entry.task))} selected={selected} onSelect={onSelect} now={now} />
                        ) : (
                          <NeedItem
                            need={item.need}
                            unchecked={notChecked(tree, item.need)}
                            lost={lost}
                            states={asks}
                            stop={item.stop}
                            raiser={item.raiser?.task}
                            onSelect={() => onSelect(target.task.id)}
                            selected={target.task.id === selected}
                            className="band-need"
                          />
                        )}
                      </li>
                    );
                  })}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
      {settled && band.turnEnded.length > 0 && (
        <>
          <h3 className="turn-heading">{TURN_ENDED}</h3>
          <ul className="turn-entries">
            {band.turnEnded.map((entry) => {
              const wait = waits?.get(entry.task.id)?.mark;
              return (
                <li key={entry.task.id}>
                  <Entry entry={entry} className="turn-entry" lead={bandLead(entry, markWord(entry.task, false, wait))} wait={wait} selected={selected} onSelect={onSelect} now={now} />
                </li>
              );
            })}
          </ul>
        </>
      )}
      {notifyLine !== undefined && <p className="band-note">{notifyLine}</p>}
    </section>
  );
}
