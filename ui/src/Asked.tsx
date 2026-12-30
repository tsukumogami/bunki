import type { Item } from "./types";

// THE_AGENT is what a screen reader hears before a message an agent wrote.
export const THE_AGENT = "The agent";

// ASKED stands over something the agent was asked while it worked, or after. The
// core doesn't say who asked it.
const ASKED = "Asked";

// AskedBox holds what an agent was asked, as it was written. It never looks like
// something the person wrote. by stands over the text; without it only the text
// shows, and without text only by. The small words lie in a line as high as the
// text's.
export function AskedBox({ by, text, note }: { by?: string | undefined; text?: string | undefined; note?: string | undefined }) {
  return (
    <div className="asked">
      {by !== undefined && (
        <p>
          <span className="asked-by">{by}</span>
        </p>
      )}
      {text !== undefined && <p className="asked-text">{text}</p>}
      {note !== undefined && (
        <p>
          <span className="asked-by">{note}</span>
        </p>
      )}
    </div>
  );
}

// AskedItem is a later ask, where it came in the conversation.
export function AskedItem({ item }: { item: Item }) {
  return (
    <li data-item={item.id}>
      <AskedBox by={ASKED} text={item.text ?? ""} />
    </li>
  );
}
