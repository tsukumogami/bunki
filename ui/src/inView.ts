import { useEffect, useState } from "react";

// useInView says whether any of el is where a person can see it, scrolled to and
// inside the window. A browser that can't tell counts it as seen.
export function useInView(el: Element | null): boolean {
  const [seen, setSeen] = useState(() => typeof IntersectionObserver === "undefined");
  useEffect(() => {
    if (el === null || typeof IntersectionObserver === "undefined") {
      return;
    }
    const observer = new IntersectionObserver((entries) => setSeen(entries.at(-1)?.isIntersecting === true));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return seen;
}
