import { useContext, useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type MouseEvent as ReactMouseEvent, type ReactNode, type RefObject } from "react";
import { removeSession, type Fetch } from "./api";
import { Covered, MenuOpen } from "./covered";
import { useCutText, type CutText } from "./CutText";
import { useEscape } from "./escapeKey";
import { keepOnePress, useCover } from "./pressCover";

// RemoveState is where a removal stands. "refused" and "unknown" leave a notice
// under the header and offer the removal again.
export type RemoveState = "idle" | "confirming" | "removing" | "refused" | "unknown";

// The question's words.
export const REMOVE_TITLE = "Remove this session?";
export const REMOVE_TEXT =
  "It leaves the list and its folder is deleted. Its conversation can usually be brought back from a terminal until about 30 days after it was last used. Sessions it started stay, and nothing is removed if it has work that isn't pushed.";
export const KEEP = "Keep it";
export const REMOVE_SESSION = "Remove session";
export const REMOVING = "Removing the session…";
// REASON names all of niwa's reason, where it's shown whole.
export const REASON = "Why the session wasn't removed";
export const REMOVE_UNKNOWN = "bunki can't tell whether the session was removed. Check the session list.";

// Removal is what the question before a removal needs: the listed
// session, the name the rail gives it, and what to do with each answer.
export interface Removal {
  taskId: string;
  railName: string;
  fetchFn: Fetch;
  // onRemoved runs once the core answers removed: the window goes home and
  // reads the session list at once.
  onRemoved: () => void;
  // onReadList reads the session list now.
  onReadList: () => void;
  // onRefused runs when the core no longer takes the page's credential.
  onRefused?: (() => void) | undefined;
}

// RemoveRefusal is the core's sentence for niwa's refusal and niwa's detail.
export interface RemoveRefusal {
  sentence: string;
  detail: string;
}

interface CardProps {
  state: "confirming" | "removing";
  railName: string;
  onKeep: () => void;
  onConfirm: () => void;
  keep?: RefObject<HTMLButtonElement | null> | undefined;
  card?: RefObject<HTMLDivElement | null> | undefined;
}

// RemoveCard is the question, on a card in the middle of the dimmed main area.
// It's modal there: a press beside it does nothing and Tab goes between its two
// buttons only. Once confirmed it says that the session is being removed and
// offers nothing more.
export function RemoveCard({ state, railName, onKeep, onConfirm, keep, card }: CardProps) {
  const remove = useRef<HTMLButtonElement | null>(null);
  const id = useId();
  const onKey = (event: ReactKeyboardEvent) => {
    keepOnePress(event);
    if (event.key !== "Tab" || event.ctrlKey || event.altKey || event.metaKey) {
      return;
    }
    event.preventDefault();
    const next = event.target === remove.current || (event.target !== keep?.current && !event.shiftKey) ? keep : remove;
    next?.current?.focus();
  };
  // A press beside the card would take the focus from it.
  const onPress = (event: ReactMouseEvent) => {
    if (card?.current?.contains(event.target as Node) !== true) {
      event.preventDefault();
    }
  };
  const asking = state === "confirming";
  return (
    <div className="remove-over" onMouseDown={onPress}>
      <div className="remove-dim" />
      <div className="remove-room">
        <div
          className="remove-card"
          ref={card}
          role="alertdialog"
          aria-modal="true"
          aria-labelledby={`${id}title`}
          aria-describedby={asking ? `${id}name ${id}text` : `${id}name`}
          aria-busy={asking ? undefined : true}
          tabIndex={-1}
          onKeyDown={onKey}
        >
          <p className="remove-title" id={`${id}title`}>
            {asking ? REMOVE_TITLE : REMOVING}
          </p>
          <p className="remove-name" id={`${id}name`}>
            {railName}
          </p>
          {asking && (
            <>
              <p className="remove-text" id={`${id}text`}>
                {REMOVE_TEXT}
              </p>
              <div className="remove-acts">
                <button type="button" className="remove-keep" ref={keep} onClick={onKeep}>
                  {KEEP}
                </button>
                <button type="button" className="remove-danger" ref={remove} onClick={onConfirm}>
                  {REMOVE_SESSION}
                </button>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

// RemoveNotice is what an answer that didn't remove the session leaves under the
// header. reason is niwa's detail, cut when it's long.
export function RemoveNotice({ state, sentence = "", reason }: { state: "refused" | "unknown"; sentence?: string | undefined; reason?: ReactNode }) {
  return state === "refused" ? (
    <div className="notice refused remove-notice" role="alert">
      <p>{sentence}</p>
      {reason}
    </div>
  ) : (
    <p className="notice unreadable remove-notice" role="alert">
      {REMOVE_UNKNOWN}
    </p>
  );
}

// RemoveQuestion is what useRemoveQuestion gives the conversation.
export interface RemoveQuestion {
  // ask opens the question; none for a session that can't be removed from here.
  ask: (() => void) | undefined;
  removing: boolean;
  // open says the card is over the main area, so nothing under it may be used.
  open: boolean;
  question: ReactNode;
  notice: ReactNode;
  // reason is niwa's detail: the notice has its short form, and the
  // conversation its whole one.
  reason: CutText;
  // told is the notice's box, for the conversation to scroll to.
  told: RefObject<HTMLDivElement | null>;
}

// useRemoveQuestion holds a removal's state. One confirm sends one request; the
// answer is handled with the latest props the conversation had. opener is the
// control that takes the focus once the card has gone.
export function useRemoveQuestion(removal: Removal | undefined, opener: RefObject<HTMLButtonElement | null>): RemoveQuestion {
  const [state, setState] = useState<RemoveState>("idle");
  const [refusal, setRefusal] = useState<RemoveRefusal | null>(null);
  const latest = useRef(removal);
  if (removal !== undefined) {
    latest.current = removal;
  }
  const sending = useRef(false);
  const keep = useRef<HTMLButtonElement | null>(null);
  const card = useRef<HTMLDivElement | null>(null);
  const told = useRef<HTMLDivElement | null>(null);
  const { shown: covered, cover, ended } = useCover(card);
  const offered = removal !== undefined;
  const reason = useCutText(state === "refused" && offered ? (refusal?.detail ?? "") : "", REASON);
  const confirming = state === "confirming" && offered;
  const removing = state === "removing";
  const open = confirming || removing;

  // shown says this conversation is still the one on screen. App keys the
  // conversation by session, so another pick unmounts it; a removal that
  // answers after that reads the list but doesn't take the window home from
  // the session now shown.
  const shown = useRef(true);
  useEffect(() => {
    shown.current = true;
    return () => {
      shown.current = false;
    };
  }, []);

  // A question that lost its removal, as while the connection is lost, doesn't
  // come back by itself.
  useEffect(() => {
    if (!offered) {
      setState((now) => (now === "confirming" ? "idle" : now));
    }
  }, [offered]);

  // The card has the focus while it's there: Keep it first, then the card
  // itself. After it the focus goes back to the opener, unless the person has
  // taken it to the list meanwhile. The page is drawn by then, so what the card
  // covered can take the focus again.
  const wasOpen = useRef(false);
  useLayoutEffect(() => {
    if (confirming) {
      focusInView(keep.current);
    } else if (removing) {
      card.current?.focus({ preventScroll: true });
    } else if (wasOpen.current && !held(document.activeElement)) {
      focusInView(opener.current);
    }
    wasOpen.current = open;
  }, [confirming, removing]);

  // Escape closes the question and sends nothing. Under a pane in the
  // conversation's place nobody sees the question, so an Escape the pane leaves
  // for the search isn't its answer. Once the removal is sent Escape does
  // nothing, and the page doesn't get it either: going home would leave before
  // the answer. While a menu of the title bar is open, Escape closes that.
  const outOfReach = useContext(Covered);
  const menuOpen = useContext(MenuOpen);
  useEscape(!menuOpen && (removing || (confirming && !outOfReach)), () => {
    if (confirming) {
      setState("idle");
    }
  });

  const confirm = () => {
    const r = latest.current;
    if (r === undefined || sending.current) {
      return;
    }
    sending.current = true;
    cover();
    setState("removing");
    void removeSession(r.fetchFn, r.taskId).then(async (answer) => {
      // These two take the whole conversation off the page, and the cover with
      // it, so they wait for the cover to end.
      if (answer.result === "removed" || answer.result === "credential") {
        await ended();
      }
      sending.current = false;
      const now = latest.current ?? r;
      switch (answer.result) {
        case "removed":
          setState("idle");
          if (shown.current) {
            now.onRemoved();
          } else {
            now.onReadList();
          }
          return;
        case "refused":
          setRefusal({ sentence: answer.sentence, detail: answer.detail });
          setState("refused");
          return;
        case "credential":
          setState("idle");
          now.onRefused?.();
          return;
        case "unreadable":
          setState("unknown");
          now.onReadList();
          return;
      }
    });
  };

  return {
    ask: offered ? () => setState((now) => (now === "removing" ? now : "confirming")) : undefined,
    removing,
    open,
    question: (
      <>
        {open && (
          <RemoveCard
            state={removing ? "removing" : "confirming"}
            railName={latest.current?.railName ?? ""}
            onKeep={() => {
              cover();
              setState("idle");
            }}
            onConfirm={confirm}
            keep={keep}
            card={card}
          />
        )}
        {covered}
      </>
    ),
    notice:
      (state === "refused" || state === "unknown") && offered ? (
        <div ref={told}>
          <RemoveNotice state={state} sentence={refusal?.sentence} reason={reason.short} />
        </div>
      ) : null,
    reason,
    told,
  };
}

// held says an element other than the page itself has the focus. What held it
// and has gone leaves it to the page.
function held(el: Element | null): boolean {
  return el !== null && el !== document.body && document.contains(el);
}

// focusInView gives button the focus and scrolls only as far as showing it
// needs, not at all when it's in view: a browser's own scroll to a focused
// control can go further. The tests' DOM has no scrollIntoView.
function focusInView(button: HTMLButtonElement | null): void {
  if (button === null) {
    return;
  }
  button.focus({ preventScroll: true });
  if (typeof button.scrollIntoView === "function") {
    button.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
}
