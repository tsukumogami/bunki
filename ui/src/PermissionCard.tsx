import { memo, useRef, useState } from "react";
import { answerRequest, type Answer, type Fetch } from "./api";
import type { Card } from "./types";
import { askWords } from "./toolWords";

// ENDED says a press answered nothing, bunki-core having refused it as ended. It
// doesn't say the request has ended: a later permission wait can make the same
// card answerable again, and the page isn't told when. It speaks of the press,
// not of the person's answer, since an earlier press may have got through.
export const ENDED =
  "That press sent no answer, because the request couldn't be answered just then. If it's still shown, you can try again.";

// NOT_DELIVERED says the answer didn't reach the session. bunki-core can't tell
// whether the request was answered in a terminal before that, so this says where
// to look and not that there's something to answer.
export const NOT_DELIVERED =
  "Your answer didn't reach the session. A terminal attached to the session shows whether the request is still open.";

// NOT_SHOWN says bunki refused an allow because the whole text hadn't been
// shown; the request still waits.
export const NOT_SHOWN = "Nothing was allowed: bunki needs the whole text shown first. Show all, then allow it again.";

// NOT_KNOWN says bunki-core can't tell yet whether the answer went to the
// session. Its last sentence holds however that ends, since each end has a line,
// unless bunki-core starts again before the line is logged.
export const NOT_KNOWN =
  "bunki has your answer, but can't tell yet whether it went to the session. The conversation will say once it's known.";

// SHOWN_ALL stands where Show all was, once the whole text has been shown.
// That line keeps its room, and a bare gap wouldn't say that the press worked
// when it brought out only a little text.
export const SHOWN_ALL = "All of the text is shown.";

interface Props {
  taskId: string;
  card: Card;
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
  // onAnswered reads the conversation again, so the card goes once the
  // request has ended.
  onAnswered: () => void;
}

// linesOf draws lines, each with its line break but the text's last.
function linesOf(lines: string[], last: boolean) {
  return lines.map((line, i) => (
    <span key={i} className={line.includes("\t") ? "text-line tabbed" : "text-line"}>
      {last && i === lines.length - 1 ? line : line + "\n"}
    </span>
  ));
}

// CardText draws the card's text with each line as a block of its own, so
// that the piece of a long line that wraps is set in from the edge the lines
// start at (.text-line). The page's labels and markers stand at that edge, so
// a wrapped piece never reads as one, or as a new line. Each block keeps its
// line break, so the text is whole and copies as it is. It's drawn again only
// when the text changes, not on every refresh.
//
// text is what the card showed first and whole all of it, once shown. The
// lines of text stay the same elements then, since the browser holds the
// reader's place by one of them; with them gone it holds the buttons, and the
// reader lands at the text's end. The other lines come as one new element:
// adding lines to a list React has already drawn takes it time in the square
// of their number, seconds for a file of 45,000 lines.
const CardText = memo(function CardText({ text, whole }: { text: string; whole: string }) {
  const lines = whole.split("\n");
  const first = text.split("\n").length;
  const more = lines.length > first;
  return (
    <pre className="text">
      {linesOf(lines.slice(0, first), !more)}
      {more && <span>{linesOf(lines.slice(first), true)}</span>}
    </pre>
  );
});

// unseen says how much of a shortened card's whole text comes after the part
// it shows: the characters, counted as bunki-core counts them, and the lines
// they're on when that's more than one, the rest of the line the cut falls in
// among them.
function unseen(text: string, full: string): string {
  const rest = full.slice(text.length);
  let characters = 0;
  for (const _ of rest) {
    characters++;
  }
  // A cut at a line's end leaves nothing of that line, and a last line break
  // starts no line.
  const lines = rest.replace(/^\n/, "").replace(/\n$/, "").split("\n").length;
  const more = `${characters.toLocaleString("en-US")} more ${characters === 1 ? "character" : "characters"}`;
  const where = lines > 1 ? ` on ${lines.toLocaleString("en-US")} lines` : "";
  return `${more}${where} ${characters === 1 ? "isn't" : "aren't"} shown yet.`;
}

// Asks says what the session wants to do. A tool bunki has no words for is
// named in readable form, and its own name shows over that on hover and with
// the focus on it; a screen reader hears both. For the others the name is the
// sentence's title alone, so they add no Tab stop before Allow once.
function Asks({ tool }: { tool: string }) {
  const { words, name } = askWords(tool);
  if (name === undefined) {
    return (
      <p className="label" title={tool}>
        {words}
      </p>
    );
  }
  return (
    <p className="label">
      {words}{" "}
      <span className="tool-name" tabIndex={0}>
        {name}
        <span className="tool-raw">
          <span className="tool-gap">, </span>
          {tool}
        </span>
      </span>
    </p>
  );
}

// PermissionCard shows a permission request the task's session is waiting
// on, with Allow once and Deny. The command or input goes in as a text
// child, which React escapes. A shortened card says how much isn't shown yet
// and offers Show all, and Allow once stays off until the whole text has been
// shown; Deny never waits on that. An allow for a shortened card sends the
// digest of the text the card shows, and bunki-core refuses it unless that is
// the whole text, so the rule holds even if this page lets the click through.
// A card whose text names bunki's own data directory says so above it.
export function PermissionCard({ taskId, card, fetchFn, onRefused, onAnswered }: Props) {
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  // sentFor is the id of the request whose answer was taken, or that bunki-core
  // has without knowing yet whether it went. It takes no second answer, and its
  // card goes with one of the page's next reads.
  const [sentFor, setSentFor] = useState<string | null>(null);
  const off = busy || sentFor === card.id;
  const section = useRef<HTMLElement>(null);
  // shownFor is the id of the request whose whole text has been shown, so a
  // new request starts shortened again.
  const [shownFor, setShownFor] = useState<string | null>(null);
  // A shortened card without its whole text can't show it, so Allow once
  // stays off for it.
  const shownAll = !card.shortened || (shownFor === card.id && card.full_text !== undefined);
  const text = card.shortened && shownAll && card.full_text !== undefined ? card.full_text : card.text;

  const answer = async (a: Answer) => {
    // Looked up now: the card can be gone by the time the reply comes.
    const main = section.current?.closest<HTMLElement>(".main");
    setBusy(true);
    setNote(null);
    const r = await answerRequest(fetchFn, taskId, card.id, a, card.shortened ? text : undefined);
    setBusy(false);
    if (r.ok) {
      setSentFor(card.id);
      // A button that's switched off loses the focus, and the card goes soon.
      // So the focus goes to the main area, as on a change of view (App.tsx),
      // where another Enter answers nothing, unless the person moved it off the
      // card meanwhile.
      const at = document.activeElement;
      if (at === null || at === document.body || section.current?.contains(at) === true) {
        main?.focus({ preventScroll: true });
      }
      onAnswered();
      return;
    }
    switch (r.reason) {
      case "credential":
        onRefused?.();
        return;
      case "ended":
        setNote(ENDED);
        onAnswered();
        return;
      case "not_delivered":
        setNote(NOT_DELIVERED);
        onAnswered();
        return;
      case "not_shown":
        // The request still waits, so the card stays and starts shortened
        // again.
        setShownFor(null);
        setNote(NOT_SHOWN);
        return;
      case "not_known":
        // The page's next read takes the card away, and has mostly done so by
        // now: the page reads every 5 seconds, and bunki-core waited as long.
        // The note is for when that read is slow or fails. The focus isn't
        // moved here: the note stays in the card for the person to read.
        setSentFor(card.id);
        setNote(NOT_KNOWN);
        return;
      case "gone":
        setNote("This session is no longer listed.");
        return;
      case "failed":
        setNote("bunki isn't responding. Try again.");
        return;
    }
  };

  return (
    <section className="permission-card" aria-label="Permission request" ref={section}>
      <Asks tool={card.tool} />
      {card.touches_bunki && <p className="warning">This touches bunki's own files.</p>}
      <CardText key={card.id} text={card.text} whole={text} />
      {/* The line stays once all is shown, unseen but taking the room it
          took, with SHOWN_ALL over it: without it the buttons would move up
          to where Show all stood. CardPlace (cardPlace.tsx) keeps them clear
          of the pointer and drops early clicks when they do move; this line
          keeps Show all from moving them up at all. */}
      {card.shortened && (
        <p className="shortened">
          <span className={shownAll ? "offer spent" : "offer"} aria-hidden={shownAll}>
            (shortened){card.full_text !== undefined && ` ${unseen(card.text, card.full_text)}`}{" "}
            <button type="button" disabled={shownAll} onClick={() => setShownFor(card.id)}>
              Show all
            </button>
          </span>
          {shownAll && <span>{SHOWN_ALL}</span>}
        </p>
      )}
      <div className="actions">
        <button
          type="button"
          className="permission-allow"
          disabled={off || !shownAll}
          title={shownAll ? undefined : "Show all of the text first"}
          onClick={() => void answer("allow")}
        >
          Allow once
        </button>
        <button type="button" className="permission-deny" disabled={off} onClick={() => void answer("deny")}>
          Deny
        </button>
      </div>
      {note !== null && <p className="notice">{note}</p>}
    </section>
  );
}
