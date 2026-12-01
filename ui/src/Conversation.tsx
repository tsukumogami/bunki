import type { Conversation as ConversationDoc, Item } from "./types";

// ConversationFooter is where later work puts controls under the
// conversation. It renders nothing yet.
export function ConversationFooter() {
  return null;
}

export type ConversationState = "loading" | "shown" | "gone" | "failed";

interface Props {
  name: string;
  conversation: ConversationDoc | null;
  state: ConversationState;
}

export function Conversation({ name, conversation, state }: Props) {
  return (
    <section className="conversation" aria-label="Conversation">
      <header>
        <h2>{name}</h2>
      </header>
      {state === "gone" && <p className="notice">This task is no longer listed.</p>}
      {state === "failed" && <p className="notice">bunki isn't responding.</p>}
      {state === "loading" && conversation === null && <p className="notice">Loading...</p>}
      {conversation !== null && state !== "gone" && <Body conversation={conversation} />}
      <ConversationFooter />
    </section>
  );
}

function Body({ conversation }: { conversation: ConversationDoc }) {
  switch (conversation.status) {
    case "nothing_recorded":
      return <p className="notice">Nothing recorded yet.</p>;
    case "other_agent":
      return <p className="notice">bunki can't read this task's agent yet.</p>;
    case "unreadable":
      return <p className="notice">Couldn't read this task's record: {conversation.error ?? "unknown error"}</p>;
    case "ok":
      return (
        <ol className="items">
          {conversation.items.map((item) => (
            <ItemView key={item.id} item={item} />
          ))}
        </ol>
      );
  }
}

function ItemView({ item }: { item: Item }) {
  if (item.kind !== "prompt") {
    return null;
  }
  return (
    <li className={item.request ? "prompt request" : "prompt"}>
      <p className="label">{item.request ? "Request" : "Prompt"}</p>
      <p className="text">{item.text ?? ""}</p>
    </li>
  );
}
