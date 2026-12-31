import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode, type RefObject } from "react";
import { SETTLE_MS } from "./cardPlace";
import { Icon } from "./Icon";
import { once } from "./Menu";

export const PANE_LABEL = "More about this session";
export const ENLARGE = "Enlarge the pane";
export const BACK = "Back to the conversation";
export const OPEN_PANE = "Open the pane";
export const FOLD_PANE = "Fold the pane away";

// PaneButton is the title bar's button that opens the pane and folds it away.
export function PaneButton({ open, onPress, button }: { open: boolean; onPress: () => void; button: RefObject<HTMLButtonElement | null> }) {
  const label = open ? FOLD_PANE : OPEN_PANE;
  return (
    <button type="button" className="pane-button" ref={button} aria-label={label} title={label} aria-pressed={open} onClick={onPress} onKeyDown={once}>
      <Icon name="pane" />
    </button>
  );
}

// STEPS_TAB is the tab that shows in place of a picked one that isn't there.
export const STEPS_TAB = "steps";

// PaneTab is one tab of the pane: its word, and what it draws. onGone is for a
// tab to call when what has the focus in it is about to go.
export interface PaneTab {
  name: string;
  label: string;
  draw: (onGone: () => void) => ReactNode;
}

interface Props {
  // tabs is never empty; the first one shows until one is picked. picked names
  // that one for whoever holds it, and onPick is a press on one.
  tabs: readonly [PaneTab, ...PaneTab[]];
  picked?: string | undefined;
  onPick?: (name: string) => void;
  // session is the one it's about. Another one's content starts anew.
  session: string;
  // over says the pane has the conversation's place, not its side.
  over: boolean;
  // onSize enlarges the pane beside the conversation, or goes back to the
  // conversation from the one in its place.
  onSize: () => void;
  // edge is the edge to drag, beside the conversation.
  edge?: ReactNode;
  // covered says that the list lies over it, so it can't be reached.
  covered?: boolean;
  // onFocusGone is called as the pane goes while the focus is in it.
  onFocusGone?: () => void;
}

// SidePane is the pane of a conversation: its tabs, and the button that gives
// it the conversation's place and gives that back.
export function SidePane({ tabs, picked: held, onPick, session, over, onSize, edge, covered = false, onFocusGone }: Props) {
  // React cleans up here before it takes the pane off the page, while the focus
  // can still be asked for.
  const pane = useRef<HTMLElement>(null);
  const focusGone = useRef(onFocusGone);
  useLayoutEffect(() => {
    focusGone.current = onFocusGone;
  });
  useLayoutEffect(() => {
    const el = pane.current;
    return () => {
      if (el?.contains(document.activeElement) === true) {
        focusGone.current?.();
      }
    };
  }, []);

  const id = useId();
  const [own, setOwn] = useState<string | undefined>(undefined);
  const picked = held ?? own;
  const pick = (name: string) => {
    setOwn(name);
    onPick?.(name);
  };
  const tab = (picked === undefined ? undefined : (tabs.find((t) => t.name === picked) ?? tabs.find((t) => t.name === STEPS_TAB))) ?? tabs[0];
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const focusTab = (name: string) => buttons.current.get(name)?.focus();

  // The arrow keys go round the tabs, which take one Tab together.
  const onKeyDown = (event: KeyboardEvent) => {
    const at = tabs.indexOf(tab);
    const to = event.key === "ArrowRight" ? at + 1 : event.key === "ArrowLeft" ? at - 1 : event.key === "Home" ? 0 : event.key === "End" ? tabs.length - 1 : undefined;
    const next = to === undefined ? undefined : tabs[(to + tabs.length) % tabs.length];
    if (next !== undefined) {
      event.preventDefault();
      pick(next.name);
      focusTab(next.name);
    }
  };

  // After a change of place something else is under the pointer, so the pane
  // takes no press for SETTLE_MS. A press by key has a detail of 0.
  const changed = useRef(Number.NEGATIVE_INFINITY);
  useLayoutEffect(() => {
    changed.current = performance.now();
  }, [over]);
  const guard = (event: MouseEvent) => {
    if (event.detail > 0 && event.timeStamp - changed.current < SETTLE_MS) {
      event.preventDefault();
      event.stopPropagation();
    }
  };

  return (
    <aside className={over ? "pane over sheet" : "pane beside"} aria-label={PANE_LABEL} ref={pane} inert={covered} onClickCapture={guard}>
      <div className="pane-head">
        <div className="pane-tabs" role="tablist" aria-label={PANE_LABEL} onKeyDown={onKeyDown}>
          {tabs.map((t) => (
            <button
              key={t.name}
              type="button"
              role="tab"
              id={`${id}${t.name}`}
              className={t === tab ? "pane-tab current" : "pane-tab"}
              aria-selected={t === tab}
              aria-controls={`${id}panel`}
              tabIndex={t === tab ? 0 : -1}
              ref={(el) => {
                // React clears a ref before it removes a row with the focus,
                // which then needs the tab, so the clearing is left out.
                if (el !== null) {
                  buttons.current.set(t.name, el);
                }
              }}
              onClick={() => pick(t.name)}
            >
              {t.label}
            </button>
          ))}
        </div>
        {/* One button in both places, so it keeps the keyboard's focus. */}
        <button type="button" className={over ? "pane-back" : "head-button"} aria-label={over ? undefined : ENLARGE} title={over ? undefined : ENLARGE} onClick={onSize}>
          {over ? BACK : <Icon name="enlarge" />}
        </button>
      </div>
      <div className="pane-body" key={`${session} ${tab.name}`} role="tabpanel" id={`${id}panel`} aria-labelledby={`${id}${tab.name}`}>
        <div className="pane-text">{tab.draw(() => focusTab(tab.name))}</div>
      </div>
      {!over && edge}
    </aside>
  );
}
