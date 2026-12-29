import { Fragment, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { Icon, type IconName } from "./Icon";
import { keyName } from "./keys";

// The words of the button that folds the list and brings it back.
export const FOLD = "Fold the list into icons";
export const UNFOLD = "Show the list";

// MenuItem is one place the list's menu leads to. The list draws it as a row
// with its label and the bar as an icon with its short word. Both call the
// same onSelect, so an icon can't do anything its item doesn't.
export interface MenuItem {
  name: IconName;
  label: string;
  short: string;
  // tip is the control's name in full.
  tip: string;
  onSelect: () => void;
  // current says the main area shows what the item leads to.
  current?: boolean | undefined;
  // disabled says the item leads nowhere for now.
  disabled?: boolean | undefined;
  // barOnly leaves the item out of the list's menu, where the list has a
  // control of its own for it.
  barOnly?: boolean | undefined;
  // badge is a short count on the item. says is what it means in words, for an
  // item with no name of its own in spoken. An unsure one has no colour:
  // nothing was found, but something may be missing.
  badge?: { text: string; says?: string; kind: "waiting" | "unsure" | "replies" } | undefined;
  // spoken is the item's whole name for a screen reader, where the label and
  // the badge don't say enough.
  spoken?: string | undefined;
  // row draws the item in the list's menu, where it has a row of its own.
  row?: ((onSelect: () => void) => ReactNode) | undefined;
}

function nameOf(item: MenuItem, name: string): string {
  if (item.spoken !== undefined) {
    return item.spoken;
  }
  return item.badge?.says === undefined ? name : `${name}, ${item.badge.says}`;
}

// The number of who waits looks as it does in the open list.
const badgeClass = { waiting: "menu-badge rail-count someone", unsure: "menu-badge rail-count", replies: "menu-badge replies" };

function Badge({ item }: { item: MenuItem }) {
  return item.badge === undefined ? null : (
    <span className={badgeClass[item.badge.kind]} aria-hidden="true">
      {item.badge.text}
    </span>
  );
}

// once is for a button that turns something on and off: key presses that repeat
// while a key is held down don't press it again.
export function once(event: KeyboardEvent): void {
  if (event.repeat && (event.key === "Enter" || event.key === " ")) {
    event.preventDefault();
  }
}

// FoldButton folds the list into the bar and brings it back.
export function FoldButton({ folded, onToggle, button }: { folded: boolean; onToggle: () => void; button: RefObject<HTMLButtonElement | null> }) {
  const label = folded ? UNFOLD : FOLD;
  return (
    <button
      type="button"
      className="rail-fold"
      ref={button}
      aria-label={label}
      title={`${label} (${keyName("B")})`}
      onClick={onToggle}
      onKeyDown={once}
    >
      <Icon name="list" />
    </button>
  );
}

// ListMenu is the menu at the top of the open list.
export function ListMenu({ items }: { items: MenuItem[] }) {
  const shown = items.filter((item) => item.barOnly !== true);
  return shown.length === 0 ? null : (
    <nav className="menu" aria-label="Menu">
      {shown.map((item) =>
        item.row !== undefined ? (
          <Fragment key={item.name}>{item.row(item.onSelect)}</Fragment>
        ) : (
          <button
            key={item.name}
            type="button"
            className={item.current === true ? "menu-item current" : "menu-item"}
            aria-current={item.current === true ? "page" : undefined}
            aria-label={nameOf(item, item.label)}
            title={item.tip}
            disabled={item.disabled}
            onClick={item.onSelect}
          >
            <Icon name={item.name} />
            <span className="menu-label">{item.label}</span>
            <Badge item={item} />
          </button>
        ),
      )}
    </nav>
  );
}

// IconBar is what the list folds into: an icon for each item, its short word
// under it. No icon folds or unfolds the list.
export function IconBar({ items }: { items: MenuItem[] }) {
  return (
    <nav className="icon-bar" aria-label="Menu">
      {items.map((item) => (
        <button
          key={item.name}
          type="button"
          className={item.current === true ? "icon-item current" : "icon-item"}
          aria-current={item.current === true ? "page" : undefined}
          aria-label={nameOf(item, item.tip)}
          title={item.tip}
          disabled={item.disabled}
          onClick={item.onSelect}
        >
          <Icon name={item.name} />
          <span className="icon-word">{item.short}</span>
          <Badge item={item} />
        </button>
      ))}
    </nav>
  );
}
