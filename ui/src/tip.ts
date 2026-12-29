import { useState } from "react";

// useTip shows the words that belong to an element while the pointer is on it
// or it has the focus, so what the pointer can read a key can too.
export function useTip(): { shown: boolean; on: { onPointerEnter: () => void; onPointerLeave: () => void; onFocus: () => void; onBlur: () => void } } {
  const [pointed, setPointed] = useState(false);
  const [focused, setFocused] = useState(false);
  return {
    shown: pointed || focused,
    on: {
      onPointerEnter: () => setPointed(true),
      onPointerLeave: () => setPointed(false),
      onFocus: () => setFocused(true),
      onBlur: () => setFocused(false),
    },
  };
}
