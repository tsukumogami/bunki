import { useId } from "react";
import type { AskStates } from "./askStates";
import { markWord, StopMark, type StopValue, type WaitMarkValue } from "./Mark";
import { OpenAsk } from "./OpenAsk";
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

// STOP_UNKNOWN ends the raiser line of a need whose raiser read can't tell
// whether it's stopped on the need, in place of a stop mark.
export const STOP_UNKNOWN = " · can't tell if it's stopped on this";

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

// NeedItem draws one need: its kind as a word with its stop mark beside it,
// the ask itself, closed or open in its place (OpenAsk), then the line
// naming who raised it, its mark word when it's listed, and the age since it
// was raised, as koto counted it when the needs were read; with no stop
// mark that line ends saying the page can't tell whether the raiser is
// stopped on it, so a missing mark never reads as "isn't stopped". That
// line is the one control that selects a session, the raiser; under the raiser's
// own name (named) it's plain text. The ask's own controls only open it, show
// its text and copy a line. Nothing in an item settles a need.
//
// The item is a group named by its kind word, its stop word, what's needed
// and its question, and Tab stops on it, so a screen reader moving through
// the Waiting screen hears what the need is and whether its
// raiser is stopped on it before reaching the controls.
export function NeedItem({ need, unchecked, lost, states, stop, raiser, wait, named, target, onSelect, now, className }: Props) {
  const id = useId();
  const kindId = `${id}-kind`;
  const stopId = `${id}-stop`;
  const textId = `${id}-text`;
  const neededId = `${id}-needed`;
  const waited = waitedWords(need.age_seconds);
  const age = waited !== undefined && <WaitedAge waited={waited} className="need-age" title={dayWords(now - need.age_seconds * 1000, now)} />;
  // What's needed is part of the name once it's known; a line that only says
  // how the read went is heard on its button instead.
  const labelledBy = [kindId, stop !== "none" && stopId, need.content?.status === "read" && neededId, textId].filter(Boolean).join(" ");
  const aged = named?.aged === true && age;
  const unstopped = stop === "none" ? STOP_UNKNOWN.replace(" · ", "") : "";
  return (
    <div className={`need-item ${className}`} role="group" tabIndex={0} aria-labelledby={labelledBy}>
      <p className="need-kind">
        <span className="need-kind-word" id={kindId}>
          {kindWord(need.need_kind)}
        </span>
        {stop !== "none" && (
          <>
            {" "}
            <StopMark stop={stop} wordId={stopId} />
          </>
        )}
      </p>
      <OpenAsk
        identity={need.identity}
        need={need}
        unchecked={unchecked}
        state={states.of(need.identity)}
        onState={states.change}
        neededId={neededId}
        questionId={textId}
      />
      {named !== undefined && (aged !== false || unstopped !== "") && (
        <p className="need-last">
          {aged}
          {aged !== false && unstopped !== "" && " · "}
          {unstopped}
        </p>
      )}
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
          {stop === "none" && <span className="need-stop-unknown">{STOP_UNKNOWN}</span>}
        </button>
      )}
    </div>
  );
}
