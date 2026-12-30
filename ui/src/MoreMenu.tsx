import { useContext, type RefObject } from "react";
import { Covered } from "./covered";
import { Icon } from "./Icon";
import { useOpenMenu } from "./openMenu";
import { settles } from "./settle";

// The menu's words.
export const MORE = "More";
export const HIDE_TOOLS = "Hide what it ran";
export const SHOW_TOOLS = "Show what it ran";
export const ASK_REMOVE = "Remove session...";

interface Props {
  // button is the three dots, which take the focus back once the menu, or the
  // question it opened, has closed.
  button: RefObject<HTMLButtonElement | null>;
  // hasTools says the conversation holds something the session ran.
  hasTools: boolean;
  toolsShown: boolean;
  onTools: () => void;
  // onRemove opens the question before a removal; none for a session that can't
  // be removed from here.
  onRemove?: (() => void) | undefined;
  // removing says a removal is under way. The header is inert then, so the item
  // turned off is a second guard, for a click that reaches it all the same.
  removing?: boolean | undefined;
}

interface Item {
  id: "tools" | "remove";
  label: string;
  className: string;
  onSelect: () => void;
  disabled: boolean;
  // keys is the shortcut that does the same. The menu only names it: the
  // conversation listens for it, open or closed.
  keys?: string;
}

// MoreMenu is the three dots in a conversation's header and the menu they open.
// With nothing to offer there are no dots. How it opens, closes and is moved in
// is useOpenMenu's.
export function MoreMenu({ button, hasTools, toolsShown, onTools, onRemove, removing = false }: Props) {
  const list: Item[] = [
    ...(hasTools ? [{ id: "tools" as const, label: toolsShown ? HIDE_TOOLS : SHOW_TOOLS, className: "more-item", onSelect: onTools, disabled: false, keys: "Control+O" }] : []),
    ...(onRemove !== undefined ? [{ id: "remove" as const, label: ASK_REMOVE, className: "more-item more-remove", onSelect: onRemove, disabled: removing }] : []),
  ];
  // A list laid over the main area, or a pane in its place, leaves the menu out
  // of reach, and the next Escape has that to put away.
  const { isOpen, buttonProps, menuProps, entryProps, pick, covered } = useOpenMenu(button, list, { outOfReach: useContext(Covered) });
  if (list.length === 0) {
    return <>{covered}</>;
  }

  return (
    <>
      <button
        type="button"
        className="head-button"
        ref={button}
        aria-label={MORE}
        title={MORE}
        // The second click of a double-click that opened the session may land here.
        {...settles("more")}
        {...buttonProps}
      >
        <Icon name="more" />
      </button>
      {isOpen && (
        <div className="more-menu" aria-label={MORE} {...menuProps}>
          {list.map((item, i) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              tabIndex={-1}
              className={item.className}
              disabled={item.disabled}
              aria-keyshortcuts={item.keys}
              onClick={() => pick(item.onSelect)}
              {...entryProps(i)}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
      {covered}
    </>
  );
}
