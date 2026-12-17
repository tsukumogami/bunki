import { useState } from "react";
import { age } from "./lineage";
import { markWord } from "./Mark";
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
export const SHOW_ALL = "Show all";

// kindWord is a need's kind as a word; a kind the page doesn't know shows as
// koto's own word.
export function kindWord(kind: string): string {
  return Object.hasOwn(kindWords, kind) ? kindWords[kind as NeedKind] : kind;
}

// meaningWord is what choosing a choice means, in words.
export function meaningWord(meaning: string): string {
  return Object.hasOwn(meaningWords, meaning) ? (meaningWords[meaning] as string) : meaning;
}

// raisedAt is the time a need was raised, from its age when it was read, for
// the band's age form.
function raisedAt(need: Need, now: number): string {
  return new Date(now - need.age_seconds * 1000).toISOString();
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
  // raiser is the listed session that raised the need, when there is one.
  raiser: TaskEntry | undefined;
  // onSelect selects the raiser, or the top session when the raiser isn't
  // listed.
  onSelect: () => void;
  // selected says the session onSelect selects is the selected one.
  selected: boolean;
  now: number;
  // className is the item's own class where it's drawn: the band's or the
  // home view's.
  className: string;
}

// NeedItem draws one need: its kind as a word, koto's text, its choices as a
// list of label and meaning, then the line naming who raised it, its mark
// word when it's listed, and the age since it was raised. That line is the
// item's one control and selects the raiser. The text and labels go in as
// text children, which React escapes, so Markdown and HTML show as their
// characters; bunki-core has already escaped invisible characters and cut
// each text at 2,000 characters. Show all, outside the choices, shows every
// shortened text of the item whole. Choices are list text: nothing in an
// item settles a need.
export function NeedItem({ need, raiser, onSelect, selected, now, className }: Props) {
  const [all, setAll] = useState(false);
  const cut = need.shortened || need.choices.some((c) => c.label_shortened || c.meaning_shortened);
  const ago = age(raisedAt(need, now), now);
  return (
    <div className={`need-item ${className}`}>
      <p className="need-kind">{kindWord(need.need_kind)}</p>
      <p className="need-text">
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
      </button>
    </div>
  );
}
