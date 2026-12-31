import { useEffect, useId, useRef, useState } from "react";
import { browserClipboard, COPIED } from "./HandOffNotice";
import { settles } from "./settle";
import { clock } from "./times";

export const MESSAGE_COPY_FAILED = "Couldn't copy. Select the text and copy it.";

// COPIED_MS is how long the word that a message was copied stays.
export const COPIED_MS = 4_000;

// MessageTools is the row under a message: its time and a button that copies
// its text as written. The row always takes its room and only shows while the
// pointer is on the message or the focus is in it (.message-tools), so nothing
// moves when it comes. The word that it was copied stands at the row's free
// end for the same reason.
export function MessageTools({ time, text }: { time?: string | undefined; text: string }) {
  const [said, setSaid] = useState("");
  const id = useId();
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      clearTimeout(timer.current);
    };
  }, []);

  const copy = async () => {
    let words = COPIED;
    try {
      const target = browserClipboard();
      if (target === undefined) {
        words = MESSAGE_COPY_FAILED;
      } else {
        await target.writeText(text);
      }
    } catch {
      words = MESSAGE_COPY_FAILED;
    }
    if (!mounted.current) {
      return;
    }
    clearTimeout(timer.current);
    setSaid(words);
    timer.current = setTimeout(() => setSaid(""), COPIED_MS);
  };

  const at = time === undefined ? Number.NaN : Date.parse(time);
  return (
    <div className="message-tools">
      {time !== undefined && time !== "" && <time dateTime={time}>{Number.isNaN(at) ? time : clock(at)}</time>}
      <button type="button" className="message-copy" onClick={() => void copy()} {...settles(`message:${id}`)}>
        Copy
      </button>
      <span className="message-copied" role="status">
        {said}
      </span>
    </div>
  );
}
