import { useState, type FormEvent } from "react";
import { sendMessage, type Declined, type Fetch, type SendResult } from "./api";

// Notice is what the box shows about the last send.
export type Notice =
  | { kind: "sent"; text: string; declined: Declined[] }
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-sent" };

// canSend says whether Send is enabled: not while a send is running, and
// not for a box that's empty or holds only whitespace.
export function canSend(text: string, sending: boolean): boolean {
  return !sending && text.trim() !== "";
}

// afterSend is the box's text and notice once a send of text has answered.
// Only a delivery clears the box; every other answer keeps the text, so
// nothing typed is lost. A refused credential returns null: the page then
// asks for the link instead.
export function afterSend(text: string, r: SendResult): { text: string; notice: Notice } | null {
  switch (r.result) {
    case "delivered":
      return { text: "", notice: { kind: "sent", text, declined: r.declined } };
    case "refused":
      return { text, notice: { kind: "refused", sentence: r.sentence, detail: r.detail } };
    case "unreadable":
      return { text, notice: { kind: "unreadable", sentence: r.sentence } };
    case "not-sent":
      return { text, notice: { kind: "not-sent" } };
    case "credential":
      return null;
  }
}

interface Props {
  taskId: string;
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
}

// MessageBox sends a message to the selected task.
export function MessageBox({ taskId, fetchFn, onRefused }: Props) {
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [notice, setNotice] = useState<Notice | null>(null);

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (!canSend(text, sending)) {
      return;
    }
    const sent = text;
    setSending(true);
    setNotice(null);
    const r = await sendMessage(fetchFn, taskId, sent);
    setSending(false);
    const next = afterSend(sent, r);
    if (next === null) {
      onRefused?.();
      return;
    }
    // A delivery clears only what was sent; text typed while it ran stays.
    setText((current) => (current === sent ? next.text : current));
    setNotice(next.notice);
  };

  return (
    <form className="message-box" onSubmit={(e) => void send(e)}>
      <label className="label" htmlFor="message-text">
        Message
      </label>
      <textarea id="message-text" value={text} onChange={(e) => setText(e.target.value)} rows={3} />
      <button type="submit" disabled={!canSend(text, sending)}>
        {sending ? "Sending..." : "Send"}
      </button>
      {notice !== null && <NoticeView notice={notice} />}
    </form>
  );
}

// NoticeView shows a notice. niwa's detail and the sent text are text
// children, which React escapes.
export function NoticeView({ notice }: { notice: Notice }) {
  switch (notice.kind) {
    case "sent":
      return (
        <div className="notice sent" role="status">
          <p>Sent: {notice.text}</p>
          {notice.declined.length > 0 && (
            <ul className="declined">
              {notice.declined.map((d, i) => (
                <li key={i}>
                  niwa declined a call to {d.tool}
                  {d.label !== "" && <> ({d.label})</>}
                </li>
              ))}
            </ul>
          )}
        </div>
      );
    case "refused":
      return (
        <div className="notice refused" role="alert">
          <p>{notice.sentence}</p>
          {notice.detail !== "" && <p className="detail">{notice.detail}</p>}
        </div>
      );
    case "unreadable":
      return (
        <p className="notice unreadable" role="alert">
          {notice.sentence}
        </p>
      );
    case "not-sent":
      return (
        <p className="notice" role="alert">
          bunki didn't send this message.
        </p>
      );
  }
}
