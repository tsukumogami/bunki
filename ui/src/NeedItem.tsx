import { useId, useState } from "react";
import { ageSeconds } from "./lineage";
import { markWord, StopMark, type StopValue } from "./Mark";
import type { Need, NeedKind, TaskEntry } from "./types";

// kindWords name what a need asks of the person.
export const kindWords: Record<NeedKind, string> = {
  ask: "Ask",
  action: "Action",
  check: "Check",
  review: "Review",
};

// meaningWords say in words what choosing a choice means, by koto's meaning.
// A meaning koto has that isn't here shows as koto's own word.
export const meaningWords: Record<string, string> = {
  confirmed: "confirms",
  declined: "declines",
  overturned: "overturns",
  done: "marks done",
};

export const SHORTENED = "(shortened)";
// STOP_UNKNOWN ends the raiser line of a need whose raiser read can't tell
// whether it's stopped on the need, in place of a stop mark.
export const STOP_UNKNOWN = " · can't tell if it's stopped on this";
export const SHOW_ALL = "Show all";

// kindWord is a need's kind as a word. The poller reads a kind the page
// doesn't know as ask, so every kind here has a word.
export function kindWord(kind: NeedKind): string {
  return kindWords[kind];
}

// meaningWord is what choosing a choice means, in words.
export function meaningWord(meaning: string): string {
  return Object.hasOwn(meaningWords, meaning) ? (meaningWords[meaning] as string) : meaning;
}

// Cut is one escaped text that may be shortened: what shows, and whether
// the whole of it is held back.
function Cut({ text, shortened, full, all }: { text: string; shortened: boolean; full: string | undefined; all: boolean }) {
  if (shortened && all && full !== undefined) {
    return <>{full}</>;
  }
  return (
    <>
      {text}
      {shortened && (
        <>
          {" "}
          <span className="need-shortened">{SHORTENED}</span>
        </>
      )}
    </>
  );
}

interface Props {
  need: Need;
  // stop is the need's stop mark (needsBand): Holding up, Not holding up,
  // or none when its raiser's read can't tell.
  stop: StopValue | "none";
  // raiser is the listed session that raised the need, when there is one.
  raiser: TaskEntry | undefined;
  // onSelect selects the raiser, or the top session when the raiser isn't
  // listed.
  onSelect: () => void;
  // selected says the session onSelect selects is the selected one.
  selected: boolean;
  // className is the item's own class where it's drawn: the band's or the
  // home view's.
  className: string;
}

// NeedItem draws one need: its kind as a word with its stop mark beside it,
// koto's text, its choices as a list of label and meaning, then the line
// naming who raised it, its mark word when it's listed, and the age since it
// was raised, as koto counted it when the needs were read; with no stop
// mark that line ends saying the page can't tell whether the raiser is
// stopped on it, so a missing mark never reads as "not holding up". That
// line is the one control that selects a session, the raiser; Show all only
// reveals text. The text and labels go in as text children, which React
// escapes, so Markdown and HTML show as their characters; bunki-core has
// already escaped invisible characters and cut each text at 2,000
// characters. Show all, outside the choices, shows every shortened text of
// the item whole. Choices are list text: nothing in an item settles a need.
//
// The item is a group named by its kind word, its stop word and its text,
// and Tab stops on it, so a screen reader moving through the band or the
// home view hears what the need is and whether it holds its raiser up
// before reaching the raiser control.
export function NeedItem({ need, stop, raiser, onSelect, selected, className }: Props) {
  const [all, setAll] = useState(false);
  const id = useId();
  const kindId = `${id}-kind`;
  const stopId = `${id}-stop`;
  const textId = `${id}-text`;
  const cut = need.shortened || need.choices.some((c) => c.label_shortened || c.meaning_shortened);
  const ago = ageSeconds(need.age_seconds);
  const labelledBy = stop === "none" ? `${kindId} ${textId}` : `${kindId} ${stopId} ${textId}`;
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
      <p className="need-text" id={textId}>
        <Cut text={need.text} shortened={need.shortened} full={need.full_text} all={all} />
      </p>
      {cut && !all && (
        <p className="need-more">
          <button type="button" onClick={() => setAll(true)}>
            {SHOW_ALL}
          </button>
        </p>
      )}
      {need.choices.length > 0 && (
        <ul className="need-choices">
          {need.choices.map((c, i) => (
            <li key={i}>
              <span className="need-label">
                <Cut text={c.label} shortened={c.label_shortened} full={c.label_full_text} all={all} />
              </span>{" "}
              <span className="need-meaning">
                <Cut text={meaningWord(c.meaning)} shortened={c.meaning_shortened} full={c.meaning_full_text} all={all} />
              </span>
            </li>
          ))}
        </ul>
      )}
      <button
        type="button"
        className={selected ? "need-raiser selected" : "need-raiser"}
        aria-current={selected ? "true" : undefined}
        onClick={onSelect}
      >
        <span className="need-raiser-name">{raiser === undefined ? need.raised_by.name : raiser.name}</span>
        {raiser !== undefined && (
          <>
            {" · "}
            <span className="need-raiser-mark">{markWord(raiser)}</span>
          </>
        )}
        {ago !== "" && (
          <>
            {" · "}
            <span className="age">{ago}</span>
          </>
        )}
        {stop === "none" && <span className="need-stop-unknown">{STOP_UNKNOWN}</span>}
      </button>
    </div>
  );
}
