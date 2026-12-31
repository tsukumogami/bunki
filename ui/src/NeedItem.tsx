import type { ReactNode } from "react";
import type { OnAnswer } from "./AskAnswer";
import type { AskStates } from "./askStates";
import { markWord, StopMark, stopWord, type StopValue, type WaitMarkValue } from "./Mark";
import { NEEDED, neededText, OpenAsk } from "./OpenAsk";
import { settles } from "./settle";
import type { Need, NeedKind, TaskEntry } from "./types";
import { dayWords } from "./times";
import { WaitedAge } from "./WaitedAge";
import { waitedWords } from "./waits";

// kindWords name what a need asks of the person.
export const kindWords: Record<NeedKind, string> = {
  ask: "Ask",
  action: "Action",
  check: "Check",
  review: "Review",
};

// STOP_UNKNOWN stands in for the stop mark of a need whose raiser read can't
// tell whether it's stopped on the need.
export const STOP_UNKNOWN = "Can't tell if the session is stopped on this";

// kindWord is a need's kind as a word. The poller reads a kind the page
// doesn't know as ask, so every kind here has a word.
export function kindWord(kind: NeedKind): string {
  return kindWords[kind];
}

interface Props {
  need: Need;
  // unchecked says the need couldn't be checked again: the last read of its
  // tree failed, was partial and left it out, or is slow to answer, or the
  // connection to bunki-core is lost.
  unchecked: boolean;
  // lost says the connection to bunki-core is lost, so the raiser's mark reads
  // Can't tell.
  lost: boolean;
  // states holds what the person did to each ask, by its identity.
  states: AskStates;
  // onAnswer sends the person's answer. gone says the need is no longer in the
  // list and is drawn for what came of its answer.
  onAnswer?: OnAnswer | undefined;
  gone?: boolean | undefined;
  // beside is a button of the card's for the row under an answer's result.
  beside?: ReactNode;
  // writeToIt says that a recorded answer's words say what to do when the session has stopped.
  writeToIt?: boolean | undefined;
  // stop is the need's stop mark (needsBand): its session is stopped on it,
  // isn't, or none when its raiser's read can't tell.
  stop: StopValue | "none";
  // raiser is the listed session that raised the need, when there is one.
  raiser: TaskEntry | undefined;
  // wait is the mark the raiser's wait draws in place of its harness mark, as
  // its row in the list does.
  wait?: WaitMarkValue | undefined;
  // named says the item is drawn under its raiser's own name, on the Waiting
  // screen's card, so its last line doesn't name it again or open it. aged says
  // it still gives the need's age, for a card that has more than this one.
  named?: { aged: boolean } | undefined;
  // target is the id of the session the last line opens: the raiser, or the
  // session the need counts for when the raiser isn't listed.
  target: string;
  onSelect: (id: string) => void;
  // now is the time the ages are counted back from, for since when.
  now: number;
  // className is the item's own class where it's drawn.
  className: string;
}

// NeedItem draws one need: the ask itself, closed or open in its place
// (OpenAsk), then the line naming who raised it, its mark word when it's
// listed, and the age since it was raised, as koto counted it when the needs
// were read. That line is the one control that selects a session, the raiser;
// under the raiser's own name (named) only an age is left of it, as plain text.
// The ask's own controls open it, show its text, copy a line and, when onAnswer is
// given and bunki can hand an answer over, answer it.
//
// Closed, the ask shows its question alone. What's needed, the need's kind and
// whether its raiser is stopped on it are the button's hover text and
// description, and stand first in the open ask, the last two with the stop
// mark. When that can't be told, words say so in the mark's place, so nothing
// reads as "isn't stopped".
//
// The item is a group named by its kind word, its stop word, what's needed
// and its question, and Tab stops on it, so a screen reader moving through
// the Waiting screen hears what the need is and whether its
// raiser is stopped on it before reaching the controls.
export function NeedItem({ need, unchecked, lost, states, onAnswer, gone, beside, writeToIt, stop, raiser, wait, named, target, onSelect, now, className }: Props) {
  const waited = waitedWords(need.age_seconds);
  const age = waited !== undefined && <WaitedAge waited={waited} className="need-age" title={dayWords(now - need.age_seconds * 1000, now)} />;
  const kind = kindWord(need.need_kind);
  const stopped = stop === "none" ? STOP_UNKNOWN : stopWord(stop);
  const needed = neededText(need.content)?.text;
  const name = [kind, stopped, needed, need.text].filter((s) => s !== undefined).join(". ");
  const hint = [needed === undefined ? undefined : `${NEEDED}: ${needed}`, kind, stopped].filter((s) => s !== undefined).join("\n");
  return (
    <div className={`need-item ${className}`} role="group" tabIndex={0} aria-label={name}>
      <OpenAsk
        identity={need.identity}
        need={need}
        unchecked={unchecked}
        state={states.of(need.identity)}
        onState={states.change}
        onAnswer={onAnswer}
        gone={gone}
        beside={beside}
        writeToIt={writeToIt}
        off={lost}
        hint={hint}
        about={
          <p className="need-kind">
            <span className="need-kind-word">{kind}</span> {stop === "none" ? <span className="need-stop-unknown">{STOP_UNKNOWN}</span> : <StopMark stop={stop} />}
          </p>
        }
      />
      {named?.aged === true && age !== false && <p className="need-last">{age}</p>}
      {named === undefined && (
        <button type="button" className="need-raiser" onClick={() => onSelect(target)} {...settles(`need:${need.identity}:${target}`)}>
          <span className="need-raiser-name">{raiser === undefined ? need.raised_by.name : raiser.name}</span>
          {raiser !== undefined && (
            <>
              {" · "}
              <span className="need-raiser-mark">{markWord(raiser, lost, wait)}</span>
            </>
          )}
          {age !== false && (
            <>
              {" · "}
              {age}
            </>
          )}
        </button>
      )}
    </div>
  );
}
