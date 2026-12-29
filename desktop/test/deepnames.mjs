// deepnames.mjs measures how much of a session's name shows three levels deep
// in the list. installed.test.mjs runs answerWithTree and deepRows in the page,
// so each stands alone and uses nothing outside itself.

// DEEP_NAMES are the third level's sessions: long names that begin alike, three
// of them waiting on the person. One ends in a dash and eight characters, as
// niwa's session names can: that ending may be cut off, the part before it not.
export const DEEP_NAMES = [
  { name: "harbor_small_fixes_4-1a2b3c4d", mark: "waiting" },
  { name: "harbor_small_fixes_2", mark: "waiting" },
  { name: "harbor_small_fixes_3", mark: "working" },
  { name: "harbor_store_build_2", mark: "waiting" },
  { name: "harbor_store_build_3", mark: "working" },
  { name: "harbor_quality_check", mark: "working" },
  { name: "harbor_quality_notes", mark: "working" },
];

// mustShow is how many of name's first characters have to show: all of them
// before an ending of a dash and eight characters, and 12 of any other name.
export function mustShow(name) {
  return /-[0-9a-z]{8}$/.test(name) ? name.length - 9 : 12;
}

// answerWithTree makes the page's reads of the list and of who started whom
// answer with a tree of names' sessions, under two others, in the workspace of
// the list's first session. One of names with top set has no other over it.
// minutes is how long ago one started, and otherwise they're under 70, the first
// the oldest. Every other read goes to bunki-core as before.
export function answerWithTree(names) {
  const real = window.fetch.bind(window);
  const created = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
  window.fetch = async (input, init) => {
    const path = new URL(typeof input === "string" ? input : (input.url ?? String(input)), window.location.href).pathname;
    const answer = await real(input, init);
    if (!answer.ok || (path !== "/api/tasks" && path !== "/api/lineage") || (init?.method ?? "GET") !== "GET") {
      return answer;
    }
    const doc = await answer.json();
    if (path === "/api/tasks") {
      const { agent, workspace_root } = doc.tasks[0];
      const session = (id, name, mark, minutes) => ({
        id,
        name,
        mark,
        agent,
        workspace_root,
        created: created(minutes),
        ...(mark === "waiting" ? { wait: { kind: "question", card: false } } : {}),
      });
      doc.tasks = [
        session("deep-lead", "harbor_lead", "working", 90),
        session("deep-manager", "harbor_quality_lead", "working", 80),
        ...names.map(({ name, mark, minutes }, i) => session(`deep-${i}`, name, mark, minutes ?? 70 - i)),
      ];
    } else {
      doc.status = "ok";
      doc.links = [{ id: "deep-manager", parent: "deep-lead" }, ...names.flatMap(({ top }, i) => (top ? [] : [{ id: `deep-${i}`, parent: "deep-manager" }]))];
    }
    return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
  };
}

// deepRows is each third-level row as drawn: its name, how many of the name's
// characters show in full beside the ellipsis, whether its state's word is
// whole, its text and its title, and the list's width without a scrollbar.
export function deepRows() {
  return [...document.querySelectorAll('.task-list li[aria-level="3"] button.task')].map((row) => {
    const el = row.querySelector(".task-name");
    const text = el.firstChild;
    const range = document.createRange();
    const width = (n) => {
      range.setStart(text, 0);
      range.setEnd(text, n);
      return range.getBoundingClientRect().width;
    };
    const dots = document.createElement("span");
    dots.textContent = "\u2026";
    dots.style.position = "absolute";
    el.append(dots);
    const ellipsis = dots.getBoundingClientRect().width;
    dots.remove();
    const room = el.getBoundingClientRect().width;
    let shown = text.length;
    if (width(shown) > room + 0.1) {
      while (shown > 0 && width(shown) + ellipsis > room) {
        shown -= 1;
      }
    }
    const word = row.querySelector(".state-word");
    return {
      name: el.textContent,
      shown,
      wordWhole: word.scrollWidth <= word.clientWidth,
      word: word.textContent,
      title: row.title.split("\n"),
      list: document.querySelector(".tasks").clientWidth,
      height: row.getBoundingClientRect().height,
    };
  });
}
