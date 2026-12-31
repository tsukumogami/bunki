import { useId, type ReactNode } from "react";
import { AskAnswer, takesAnswers, type OnAnswer, type Option } from "./AskAnswer";
import { PENDING } from "./answerWords";
import type { AskedText, AskState } from "./askStates";
import { CardPlace } from "./cardPlace";
import { browserClipboard, COPIED, COPY_FAILED, type Clipboard } from "./HandOffNotice";
import { whole } from "./needContent";
import type { ContentOption, Need, NeedContent, ShownText } from "./types";

// The line an open ask has in place of its details when there are none to show.
export const READING_DETAILS = "Reading the details";
export const NO_DETAILS = "No details came with this ask";
export const UNREADABLE_DETAILS = "The details couldn't be read";
export const NOT_SHOWN_DETAILS = "bunki can't show the details of this ask";

export const NEEDED = "What's needed";

export const UNCHECKED = "bunki couldn't check this ask again. This is what it said last.";
export const BACKGROUND = "Background";
export const PROBLEM = "Problem";
export const QUESTION = "Question in full";
export const COMMAND = "Command";
export const COMMAND_WITHHELD = "A command came with this ask, but bunki can't show it.";
export const ANSWERS = "Possible answers";
export const RULE_LEAD = "Sets a rule for later:";
export const SETS_RULE = "Sets a rule for later.";
export const ANSWER_SETS_RULE = "The answer sets a rule for later.";
export const WAITING = "Waiting on the answer";
// PENDING is what a person types to answer in the session, and the line before it
// says where. NOT_HERE_LEAD is for an ask that has no buttons, and PENDING_LEAD for
// one that has, or may have them in a moment.
export const PENDING_LEAD = "To answer in the session that asked, type this there:";
export const NOT_HERE_LEAD = "You can't answer this in bunki. To answer, type this in the session that asked:";
export { PENDING };

export const COPY_COMMAND = "Copy the command";
export const COPY_PENDING = `Copy ${PENDING}`;

export const SHORTENED = "(shortened)";
export const SHOW_ALL = "Show all";

// meaningWords say in words what choosing a choice means, by koto's meaning.
// A meaning koto has that isn't here shows as koto's own word.
export const meaningWords: Record<string, string> = {
  confirmed: "confirms",
  declined: "declines",
  overturned: "overturns",
  done: "marks done",
};

// meaningWord is what choosing a choice means, in words.
export function meaningWord(meaning: string): string {
  return Object.hasOwn(meaningWords, meaning) ? (meaningWords[meaning] as string) : meaning;
}

// UNREAD stands in for the content of a need that carries none, from a
// bunki-core that doesn't read them.
const UNREAD: NeedContent = { status: "unreadable" };

// neededText is what an ask needs, or else its name; undefined when its content
// says neither or isn't there.
export function neededText(content: NeedContent = UNREAD): ShownText | undefined {
  return content.status === "read" ? (content.needed ?? content.label) : undefined;
}

// noDetails says why an ask has no details to show, or undefined when it has.
function noDetails(content: NeedContent): string | undefined {
  switch (content.status) {
    case "read":
      return undefined;
    case "reading":
      return READING_DETAILS;
    case "none":
      return NO_DETAILS;
    case "not_shown":
      return NOT_SHOWN_DETAILS;
    default:
      return UNREADABLE_DETAILS;
  }
}

// Answer is one possible answer as it's drawn.
interface Answer {
  label: ShownText;
  meaning?: ShownText;
  option?: ContentOption;
  key?: string | undefined;
  ownWords: boolean;
}

// answersOf are the possible answers: koto's choices, each with what the
// content says of the answer by the same label, then any the content alone
// has.
function answersOf(need: Need): Answer[] {
  const options = need.content?.status === "read" ? [...(need.content.options ?? [])] : [];
  const answers = need.choices.map((c): Answer => {
    const at = options.findIndex((o) => o.label.text === c.label && o.label.full_text === c.label_full_text);
    const option = at < 0 ? undefined : options.splice(at, 1)[0];
    return {
      label: shownText(c.label, c.label_shortened, c.label_full_text),
      meaning: shownText(meaningWord(c.meaning), c.meaning_shortened, c.meaning_full_text),
      ...(option === undefined ? {} : { option }),
      key: c.key ?? option?.key,
      ownWords: c.own_words === true || option?.own_words === true,
    };
  });
  return [...answers, ...options.map((option): Answer => ({ label: option.label, option, key: option.key, ownWords: option.own_words === true }))];
}

// optionsOf are the ask's possible answers as they're offered. A rule that
// goes with one is said before it's sent, since it holds for later too.
export function optionsOf(need: Need): Option[] {
  const anyRule = need.content?.status === "read" && need.content.standing === true;
  return answersOf(need).map(({ label, option, key, ownWords }) => ({
    label,
    key,
    ownWords,
    reason: option?.reason === undefined ? undefined : `${whole(option.reason)}${option.reason.shortened && option.reason.full_text === undefined ? ` ${SHORTENED}` : ""}`,
    rule: option?.rule !== undefined ? `${RULE_LEAD} ${whole(option.rule)}` : option?.standing === true ? SETS_RULE : anyRule ? ANSWER_SETS_RULE : undefined,
  }));
}

// askedOf is the ask's words, to tell whether it changed while the person was asked
// whether to send an answer to it. A choice's key isn't one of its words: bunki-core offers
// none while it reads the question's details again.
export function askedOf(need: Need): AskedText {
  const words = (of: unknown) => JSON.stringify(of, (name, value: unknown) => (name === "key" || name === "own_words" ? undefined : value));
  return {
    question: words([need.text, need.full_text, need.choices]),
    details: need.content?.status === "read" ? words(need.content) : undefined,
  };
}

function shownText(text: string, shortened: boolean, full: string | undefined): ShownText {
  return full === undefined ? { text, shortened } : { text, shortened, full_text: full };
}

// Shown is one escaped text that may be shortened: what shows, and whether
// the whole of it is held back. It goes in as a text child, which React
// escapes, so Markdown, HTML and links show as their characters.
function Shown({ of, all }: { of: ShownText; all: boolean }) {
  if (of.shortened && all && of.full_text !== undefined) {
    return <>{of.full_text}</>;
  }
  return (
    <>
      {of.text}
      {of.shortened && (
        <>
          {" "}
          <span className="need-shortened">{SHORTENED}</span>
        </>
      )}
    </>
  );
}

interface CopyLineProps {
  text: string;
  // name says what the button copies, for a screen reader.
  name: string;
  result: "copied" | "failed" | undefined;
  onCopy: () => void;
}

// CopyLine is a line to copy: the line, its button, then what came of it,
// whose place is kept so the button never moves for it.
function CopyLine({ text, name, result, onCopy }: CopyLineProps) {
  return (
    <div className="ask-copy">
      <code>{text}</code>
      <button type="button" aria-label={name} onClick={onCopy}>
        Copy
      </button>
      <span className="ask-copied" role="status">
        {result === "copied" ? COPIED : result === "failed" ? COPY_FAILED : ""}
      </span>
    </div>
  );
}

function Part({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <section className="ask-part">
      <h4>{heading}</h4>
      {children}
    </section>
  );
}

interface Props {
  // identity is koto's identity for the ask, which its state is kept by.
  identity: string;
  // need is everything there is to say of the ask.
  need: Need;
  // unchecked says the last read couldn't check the ask.
  unchecked: boolean;
  // state is what the person did to the ask, held outside the list's rows,
  // and onState changes part of it.
  state: AskState;
  onState: (identity: string, change: Partial<AskState>) => void;
  // onAnswer sends an answer by its key. Without it the ask has no buttons.
  onAnswer?: OnAnswer | undefined;
  // gone says the ask is no longer in the list and stays for what came of its
  // answer, and off that nothing can be sent just now.
  gone?: boolean | undefined;
  off?: boolean | undefined;
  // beside is a button of the card's for the row under an answer's result, and writeToIt adds a sentence
  // to the words of a recorded one (AskAnswer).
  beside?: ReactNode;
  writeToIt?: boolean | undefined;
  // clipboard is where Copy puts a line; the browser's by default.
  clipboard?: Clipboard | undefined;
  // hint is what the closed ask leaves out, for the button's hover text, which
  // is its description too. about is the same, drawn first in the open ask.
  hint?: string | undefined;
  about?: ReactNode;
}

// OpenAsk is one ask, closed or open in its place. Closed it's the question,
// on the button that opens it, and under it the options as buttons when bunki can
// hand an answer over (AskAnswer). The question is koto's own text, there from the
// first draw, so nothing moves when the content arrives. Open, it's the whole
// ask: what's needed, the background, the problem, the
// command with a Copy button, the possible answers with their reasons and
// what waits on it, then the line to type to answer in the session instead. It reads no
// list, selection or timer: all it draws comes from its props.
//
// Its buttons take no press for a moment after they appear or move
// (CardPlace), so nothing that arrives above an ask opens, closes or copies
// one that wasn't aimed at.
export function OpenAsk({ identity, need, unchecked, state, onState, onAnswer, gone = false, off = false, beside, writeToIt, clipboard, hint, about }: Props) {
  const detailsId = useId();
  const { open, all } = state;
  const content = need.content ?? UNREAD;
  const read = content.status === "read" ? content : undefined;
  const needed = neededText(content);
  const missing = noDetails(content);
  // The content's own question shows only in the open ask, and only when it
  // says something koto's doesn't.
  const question = shownText(need.text, need.shortened, need.full_text);
  const asked = read?.ask !== undefined && whole(read.ask) !== whole(question) ? read.ask : undefined;
  const answers = answersOf(need);
  const options = optionsOf(need);
  const here = onAnswer !== undefined && (state.answer !== undefined || takesAnswers(state, options, gone));
  // The options have no key while the details are still read, which says nothing yet.
  const notHere = onAnswer === undefined || state.look === "no" || (content.status !== "reading" && !options.some((o) => o.key !== undefined));
  const waiting = read?.waiting ?? [];
  const texts = [needed, question, asked, read?.context, read?.problem, ...answers.flatMap((a) => [a.label, a.meaning, a.option?.reason, a.option?.description, a.option?.rule]), ...waiting];
  const cut = texts.some((t) => t?.shortened === true && t.full_text !== undefined);

  const copy = async (what: "command" | "pending" | "run", text: string) => {
    const target = clipboard ?? browserClipboard();
    let result: "copied" | "failed" = "failed";
    try {
      if (target !== undefined) {
        await target.writeText(text);
        result = "copied";
      }
    } catch {
      // The person is told to copy it by hand.
    }
    onState(identity, { copied: { what, result } });
  };
  const resultOf = (what: "command" | "pending" | "run") => (state.copied?.what === what ? state.copied.result : undefined);

  return (
    <CardPlace className={open ? "ask ask-open" : "ask"} everyButton>
      <button
        type="button"
        className="ask-toggle need-text"
        title={open ? undefined : hint}
        aria-expanded={open}
        aria-controls={open ? detailsId : undefined}
        onClick={() => onState(identity, { open: !open, copied: undefined })}
      >
        <Shown of={question} all={open && all} />
      </button>
      {here && (
        <AskAnswer
          identity={identity}
          options={options}
          asked={askedOf(need)}
          state={state}
          onState={onState}
          onAnswer={onAnswer}
          gone={gone}
          off={off}
          commandLine={(command) => <CopyLine text={command} name={COPY_COMMAND} result={resultOf("run")} onCopy={() => void copy("run", command)} />}
          beside={beside}
          writeToIt={writeToIt}
        />
      )}
      {open && (
        <div className="ask-details" id={detailsId}>
          {about}
          {/* There before its words are, so a screen reader hears them come. */}
          <p className="ask-unchecked" role="status">
            {unchecked && UNCHECKED}
          </p>
          {cut && !all && (
            <p className="need-more">
              <button type="button" onClick={() => onState(identity, { all: true })}>
                {SHOW_ALL}
              </button>
            </p>
          )}
          {missing !== undefined && <p className="ask-missing">{missing}</p>}
          {needed !== undefined && (
            <Part heading={NEEDED}>
              <p className="need-text">
                <Shown of={needed} all={all} />
              </p>
            </Part>
          )}
          {read?.context !== undefined && (
            <Part heading={BACKGROUND}>
              <p className="need-text">
                <Shown of={read.context} all={all} />
              </p>
            </Part>
          )}
          {read?.problem !== undefined && (
            <Part heading={PROBLEM}>
              <p className="need-text">
                <Shown of={read.problem} all={all} />
              </p>
            </Part>
          )}
          {asked !== undefined && (
            <Part heading={QUESTION}>
              <p className="need-text">
                <Shown of={asked} all={all} />
              </p>
            </Part>
          )}
          {read?.command !== undefined && (
            <Part heading={COMMAND}>
              <CopyLine text={read.command} name={COPY_COMMAND} result={resultOf("command")} onCopy={() => void copy("command", read.command as string)} />
            </Part>
          )}
          {read?.command === undefined && read?.command_withheld === true && (
            <Part heading={COMMAND}>
              <p className="need-text">{COMMAND_WITHHELD}</p>
            </Part>
          )}
          {answers.length > 0 && (
            <Part heading={ANSWERS}>
              <ul className="need-choices">
                {answers.map((a, i) => (
                  <li key={i}>
                    <span className="need-label">
                      <Shown of={a.label} all={all} />
                    </span>
                    {a.meaning !== undefined && (
                      <>
                        {" "}
                        <span className="need-meaning">
                          <Shown of={a.meaning} all={all} />
                        </span>
                      </>
                    )}
                    {[a.option?.reason, a.option?.description].map(
                      (t, j) =>
                        t !== undefined && (
                          <p className="need-text" key={j}>
                            <Shown of={t} all={all} />
                          </p>
                        ),
                    )}
                    {a.option?.rule !== undefined ? (
                      <p className="need-text">
                        {RULE_LEAD} <Shown of={a.option.rule} all={all} />
                      </p>
                    ) : (
                      a.option?.standing === true && <p className="need-text">{SETS_RULE}</p>
                    )}
                  </li>
                ))}
              </ul>
            </Part>
          )}
          {read?.standing === true && !answers.some((a) => a.option?.rule !== undefined || a.option?.standing === true) && <p className="need-text">{ANSWER_SETS_RULE}</p>}
          {waiting.length > 0 && (
            <Part heading={WAITING}>
              <ul className="need-choices">
                {waiting.map((w, i) => (
                  <li key={i}>
                    <Shown of={w} all={all} />
                  </li>
                ))}
              </ul>
            </Part>
          )}
          {!gone && (
            <>
              <p className="ask-where">{notHere ? NOT_HERE_LEAD : PENDING_LEAD}</p>
              <CopyLine text={PENDING} name={COPY_PENDING} result={resultOf("pending")} onCopy={() => void copy("pending", PENDING)} />
            </>
          )}
        </div>
      )}
    </CardPlace>
  );
}
