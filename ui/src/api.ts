import { MODE_STATUSES, WAIT_STATUSES, type AgentConversation, type Agents, type Conversation, type Lineage, type Makes, type ModeDoc, type ModeStatus, type Needs, type RunAsList, type SetupItem, type Steps, type TaskList, type WaitDoc, type WaitStatus, type Workspaces } from "./types";

// Fetch is the part of window.fetch the page uses, so tests can pass a fake.
export type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

// A read either returns the document, finds the task gone (404), is refused
// because the core doesn't take the page's credential, or fails; a failed
// read leaves the last data on screen.
export type Result<T> = { ok: true; value: T } | { ok: false; reason: "gone" | "refused" | "failed" };

// CREDENTIAL_HEADER carries the credential on every data request.
export const CREDENTIAL_HEADER = "X-Bunki-Credential";

// FETCH_TIMEOUT_MS is how long a read waits for the core before giving up.
// It's shorter than the page's 5-second refresh, so a read the core accepted
// and never answered ends, as a failed read, before the next refresh is due;
// without it the refresh would stay in flight and every later one would join it.
export const FETCH_TIMEOUT_MS = 4000;

// Accept says whether a document read is the one asked for: a schema name
// the document must carry, or a check of its own for one with none.
type Accept = string | ((doc: object) => boolean);

async function read<T>(fetchFn: Fetch, path: string, schema: string, timeoutMs = FETCH_TIMEOUT_MS): Promise<Result<T>> {
  const r = await readOrBusy<T>(fetchFn, path, schema, timeoutMs, false);
  return r.ok || r.reason !== "busy" ? r : { ok: false, reason: "failed" };
}

// readOrBusy is read, but with busy set a 503 answers busy: the core had no
// slot free for the read and turned it down at once.
async function readOrBusy<T>(
  fetchFn: Fetch,
  path: string,
  accept: Accept,
  timeoutMs: number,
  busy: boolean,
): Promise<Result<T> | { ok: false; reason: "busy" }> {
  const r = await readTimed<T>(fetchFn, path, accept, timeoutMs, busy);
  return r.ok || r.reason !== "timeout" ? r : { ok: false, reason: "failed" };
}

// readTimed is readOrBusy, but a read cut off by its own timer answers
// timeout rather than failed, as does a 202: the core is still at the read.
export async function readTimed<T>(
  fetchFn: Fetch,
  path: string,
  accept: Accept,
  timeoutMs: number,
  busy: boolean,
  signal?: AbortSignal,
): Promise<Result<T> | { ok: false; reason: "busy" } | { ok: false; reason: "timeout" }> {
  const controller = new AbortController();
  const stop = () => controller.abort();
  // The read races the fetch, and then the body, against this promise rather
  // than waiting for the fetch to notice the abort, so it ends on time even if
  // a fetch never settles. Promise.race attaches a handler at once, so the
  // rejection is never unhandled.
  const timedOut = new Promise<never>((_, reject) => {
    controller.signal.addEventListener("abort", () => reject(new Error("the core didn't answer in time")), { once: true });
  });
  const timer = setTimeout(stop, timeoutMs);
  signal?.addEventListener("abort", stop, { once: true });
  try {
    const resp = await Promise.race([
      fetchFn(path, { headers: { Accept: "application/json" }, cache: "no-store", signal: controller.signal }),
      timedOut,
    ]);
    if (resp.status === 404) {
      return { ok: false, reason: "gone" };
    }
    if (resp.status === 403 && (await refusalReason(resp, timedOut)) === "credential-refused") {
      return { ok: false, reason: "refused" };
    }
    if (busy && resp.status === 503) {
      return { ok: false, reason: "busy" };
    }
    if (resp.status === 202) {
      return { ok: false, reason: "timeout" };
    }
    if (!resp.ok) {
      return { ok: false, reason: "failed" };
    }
    const doc: unknown = await Promise.race([resp.json(), timedOut]);
    if (typeof doc !== "object" || doc === null) {
      return { ok: false, reason: "failed" };
    }
    if (typeof accept === "string" ? (doc as { schema?: unknown }).schema !== accept : !accept(doc)) {
      return { ok: false, reason: "failed" };
    }
    return { ok: true, value: doc as T };
  } catch {
    return controller.signal.aborted ? { ok: false, reason: "timeout" } : { ok: false, reason: "failed" };
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener("abort", stop);
  }
}

// TASKS_TIMEOUT_MS is how long a task-list read waits for the core. The core
// gives niwa's session listing 10 seconds (SessionsTimeout in niwarun), and a
// busy host takes seconds of that; the 5 seconds past it cover the core's own
// mark and record reads, so the page never cuts off an answer the core is
// still working on. The read outlasts the page's 5-second refresh, and a
// refresh asked for while it runs joins it, so list reads never overlap.
export const TASKS_TIMEOUT_MS = 15_000;

// TaskListResult is a task-list read's result. timeout means the read ran
// past TASKS_TIMEOUT_MS: the core took the request and hasn't answered yet,
// which a busy host does, so the page keeps the last list it drew.
export type TaskListResult = Result<TaskList> | { ok: false; reason: "timeout" };

// getTasks reads the task list. With recent, the core may answer from its
// last list read, up to ten seconds old, with every mark read afresh: the
// page asks so when the change count moved, since only marks have changed.
export async function getTasks(fetchFn: Fetch, recent = false): Promise<TaskListResult> {
  const r = await readTimed<TaskList>(fetchFn, recent ? "/api/tasks?recent=1" : "/api/tasks", "bunki.task-list/v1", TASKS_TIMEOUT_MS, false);
  return r.ok || r.reason !== "busy" ? r : { ok: false, reason: "failed" };
}

// CHANGES_PATH is the change count's address: how many times the set of
// permission requests bunki-core holds has changed since it started.
export const CHANGES_PATH = "/api/changes";

// CHANGES_TIMEOUT_MS is how long a change-count read waits. The core answers
// from one counter, so a read that takes longer than the page's one-second
// check is dropped and the next check reads again.
export const CHANGES_TIMEOUT_MS = 1000;

// Changes is the change count's document.
export interface Changes {
  schema: "bunki.changes/v1";
  seq: number;
}

// getChanges reads the change count. Any failure, 404 from a core without
// the route included, is just a check that saw nothing: the 5-second
// refresh still runs.
export async function getChanges(fetchFn: Fetch): Promise<Result<Changes>> {
  const r = await read<Changes>(fetchFn, CHANGES_PATH, "bunki.changes/v1", CHANGES_TIMEOUT_MS);
  return r.ok && typeof r.value.seq === "number" ? r : { ok: false, reason: r.ok ? "failed" : r.reason };
}

// ConversationWindow names the part of a conversation to read: with from, the
// window from that cursor to the record's end (a poll of the window the page
// holds); with before, the window that ends at that cursor (Earlier
// messages); with neither, the latest window. The cursors are the start of a
// window bunki-core answered. open says that the read is the open
// conversation's own, with or without from, and its address then says that the
// page draws questions (questions=1): bunki-core holds a session's question
// only for a page that does. Overview, the Waiting screen and Earlier messages leave it out.
export interface ConversationWindow {
  from?: string;
  before?: string;
  open?: true;
}

export function conversationPath(id: string, window: ConversationWindow = {}): string {
  const query: string[] = [];
  if (window.from !== undefined) {
    query.push(`from=${encodeURIComponent(window.from)}`);
  } else if (window.before !== undefined) {
    query.push(`before=${encodeURIComponent(window.before)}`);
  }
  if (window.open) {
    query.push("questions=1");
  }
  const path = `/api/tasks/${encodeURIComponent(id)}/conversation`;
  return query.length === 0 ? path : `${path}?${query.join("&")}`;
}

// ConversationResult is a conversation read's result. busy means that bunki-core
// answered but took no read, mostly because its two places for one were taken: the
// next read may well be answered, so nothing is known to be lost.
export type ConversationResult = Result<Conversation> | { ok: false; reason: "busy" };

// getConversation reads a session's conversation. An abort of signal ends the
// read, and frees its place in bunki-core, which takes two at once.
export async function getConversation(fetchFn: Fetch, id: string, window: ConversationWindow = {}, signal?: AbortSignal): Promise<ConversationResult> {
  const r = await readTimed<Conversation>(fetchFn, conversationPath(id, window), "bunki.conversation/v1", FETCH_TIMEOUT_MS, true, signal);
  return !r.ok && r.reason === "timeout" ? { ok: false, reason: "failed" } : r;
}

// getSteps reads the selected task's workflow step.
export function getSteps(fetchFn: Fetch, id: string): Promise<Result<Steps>> {
  return read<Steps>(fetchFn, `/api/tasks/${encodeURIComponent(id)}/steps`, "bunki.steps/v1");
}

// NeedsResult is a needs read's result. busy means both of the core's needs
// slots were taken and it answered 503 at once; the read can be asked again.
// reading means it isn't done, by a 202 or by no answer in time: ask later.
export type NeedsResult = Result<Needs> | { ok: false; reason: "busy" | "reading" };

export function needsPath(id: string): string {
  return `/api/tasks/${encodeURIComponent(id)}/needs`;
}

// getNeeds reads the open needs of a top session's tree.
export async function getNeeds(fetchFn: Fetch, id: string): Promise<NeedsResult> {
  const r = await readTimed<Needs>(fetchFn, needsPath(id), "bunki.needs/v1", FETCH_TIMEOUT_MS, true);
  return r.ok || r.reason !== "timeout" ? r : { ok: false, reason: "reading" };
}

// WaitResult is a wait read's result. busy means every one of the core's
// wait slots was taken and it answered 503 at once; the read can be asked
// again.
export type WaitResult = Result<WaitDoc> | { ok: false; reason: "busy" };

export function waitPath(id: string): string {
  return `/api/tasks/${encodeURIComponent(id)}/wait`;
}

// isWaitDoc accepts a wait document: it carries no schema name, so its
// status must be one the core writes.
export function isWaitDoc(doc: object): boolean {
  return WAIT_STATUSES.includes((doc as { status?: unknown }).status as WaitStatus);
}

// getWait reads what koto says a stopped session waits for.
export function getWait(fetchFn: Fetch, id: string): Promise<WaitResult> {
  return readOrBusy<WaitDoc>(fetchFn, waitPath(id), isWaitDoc, FETCH_TIMEOUT_MS, true);
}

// raiserWaitPath is the raiser route: a need's raiser read by koto's name,
// under the top session whose needs read named it. The core answers only a
// name its own needs read of that top returned in the last 20 seconds, so
// the page can't make it run koto on a name of its own choosing.
export function raiserWaitPath(top: string, name: string): string {
  return `/api/tasks/${encodeURIComponent(top)}/raisers/${encodeURIComponent(name)}/wait`;
}

// getRaiserWait reads what koto says a need's raiser waits for, by its koto
// name. The answer is a wait document like getWait's, and it shares the
// core's wait slots, so a 503 reads busy. A 404 (a top niwa doesn't list, or
// a name not recently named under it) reads gone, which the wait poller
// holds as failed: can't tell.
export function getRaiserWait(fetchFn: Fetch, top: string, name: string): Promise<WaitResult> {
  return readOrBusy<WaitDoc>(fetchFn, raiserWaitPath(top, name), isWaitDoc, FETCH_TIMEOUT_MS, true);
}

// AgentsResult is a read of a session's agents. busy means every one of the
// core's slots for it was taken and it answered 503 at once; the read can be
// asked again.
export type AgentsResult = Result<Agents> | { ok: false; reason: "busy" };

export function agentsPath(id: string): string {
  return `/api/tasks/${encodeURIComponent(id)}/agents`;
}

// getAgents reads the agents a session started.
export function getAgents(fetchFn: Fetch, id: string): Promise<AgentsResult> {
  return readOrBusy<Agents>(fetchFn, agentsPath(id), "bunki.agents/v1", FETCH_TIMEOUT_MS, true);
}

// AgentConversationResult is a read of one agent's conversation. busy means both
// of the core's places for it were taken; the read can be asked again.
export type AgentConversationResult = Result<AgentConversation> | { ok: false; reason: "busy" };

// AgentWindow is the part of an agent's conversation to read, as a session's:
// from a cursor to the end, up to one, or the latest. limit is how many items it
// holds at least, when the record has them.
export interface AgentWindow {
  from?: string;
  before?: string;
  limit?: number;
}

export function agentConversationPath(id: string, agent: string, window: AgentWindow = {}): string {
  const query = Object.entries(window).map(([k, v]) => `${k}=${encodeURIComponent(v)}`);
  const path = `${agentsPath(id)}/${encodeURIComponent(agent)}/conversation`;
  return query.length === 0 ? path : `${path}?${query.join("&")}`;
}

// getAgentConversation reads the conversation of one agent of session id. An
// abort of signal ends the read, and frees its place in bunki-core.
export async function getAgentConversation(fetchFn: Fetch, id: string, agent: string, window: AgentWindow, signal: AbortSignal): Promise<AgentConversationResult> {
  const r = await readTimed<AgentConversation>(fetchFn, agentConversationPath(id, agent, window), "bunki.agent/v1", FETCH_TIMEOUT_MS, true, signal);
  return !r.ok && r.reason === "timeout" ? { ok: false, reason: "failed" } : r;
}

// ModeResult is a mode read's result. busy means both of the core's mode
// slots were taken and it answered 503 at once; the read can be asked
// again.
export type ModeResult = Result<ModeDoc> | { ok: false; reason: "busy" };

export function modePath(id: string): string {
  return `/api/tasks/${encodeURIComponent(id)}/mode`;
}

// isModeDoc accepts a mode document: like the wait document it carries no
// schema name, so its status must be one the core writes.
export function isModeDoc(doc: object): boolean {
  return MODE_STATUSES.includes((doc as { status?: unknown }).status as ModeStatus);
}

// getMode reads whether koto counts a stopped session as interactive.
export function getMode(fetchFn: Fetch, id: string): Promise<ModeResult> {
  return readOrBusy<ModeDoc>(fetchFn, modePath(id), isModeDoc, FETCH_TIMEOUT_MS, true);
}

// LINEAGE_TIMEOUT_MS is how long a lineage read waits for the core, which may
// wait 10 seconds for one of its lineage slots and then 10 more for niwa. The
// read runs apart from the page's refresh, so waiting this long holds nothing
// else back.
export const LINEAGE_TIMEOUT_MS = 25_000;

// lineagePath is the address of one workspace root's lineage.
export function lineagePath(root: string): string {
  return `/api/lineage?root=${encodeURIComponent(root)}`;
}

export function getLineage(fetchFn: Fetch, root: string): Promise<Result<Lineage>> {
  return read<Lineage>(fetchFn, lineagePath(root), "bunki.lineage/v1", LINEAGE_TIMEOUT_MS);
}

// readSetup reads a workspaces document's setup list as far as it's well
// formed. The core passes the list on as the desktop app wrote it, so nothing
// about it is taken on trust: anything but a list reads as empty, an item is
// dropped unless its id, state and sentence are strings and its state is one
// the page knows, and fix keeps only its strings (none when it isn't a list).
export function readSetup(raw: unknown): SetupItem[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const items: SetupItem[] = [];
  for (const entry of raw as unknown[]) {
    if (typeof entry !== "object" || entry === null) {
      continue;
    }
    const { id, state, sentence, fix } = entry as Record<string, unknown>;
    if (typeof id !== "string" || typeof sentence !== "string" || (state !== "failing" && state !== "unknown")) {
      continue;
    }
    const lines = Array.isArray(fix) ? (fix as unknown[]).filter((line): line is string => typeof line === "string") : [];
    items.push({ id, state, sentence, fix: lines });
  }
  return items;
}

// getWorkspaces reads the workspaces document, its setup list through
// readSetup. A document without the list is left without it.
export async function getWorkspaces(fetchFn: Fetch): Promise<Result<Workspaces>> {
  const r = await read<Workspaces>(fetchFn, "/api/workspaces", "bunki.workspaces/v1");
  if (!r.ok || !("setup" in r.value)) {
    return r;
  }
  return { ok: true, value: { ...r.value, setup: readSetup(r.value.setup) } };
}

export function getRunAs(fetchFn: Fetch): Promise<Result<RunAsList>> {
  return read<RunAsList>(fetchFn, "/api/run-as", "bunki.run-as/v1");
}

// refusalReason reads the reason word of a 403, 409 or 503 answer, or "" when
// there's none.
export async function refusalReason(resp: Response, timedOut?: Promise<never>): Promise<string> {
  try {
    const body = resp.json();
    const doc: unknown = await (timedOut === undefined ? body : Promise.race([body, timedOut]));
    const reason = typeof doc === "object" && doc !== null ? (doc as { reason?: unknown }).reason : undefined;
    return typeof reason === "string" ? reason : "";
  } catch {
    return "";
  }
}

// withCredential is fetchFn with the credential header added to every request.
export function withCredential(fetchFn: Fetch, credential: string): Fetch {
  return (input, init) => {
    const headers = new Headers(init?.headers);
    headers.set(CREDENTIAL_HEADER, credential);
    return fetchFn(input, { ...init, headers });
  };
}

// CredentialStore keeps the credential between loads of the page, so a reload
// or a second tab on the bare address keeps working.
export interface CredentialStore {
  get(): string | null;
  set(credential: string): void;
}

export const CREDENTIAL_KEY = "bunki.credential";

// storedCredentials keeps the credential in storage, such as localStorage.
// Storage that throws (blocked, full) acts as empty.
export function storedCredentials(storage: Pick<Storage, "getItem" | "setItem">): CredentialStore {
  return {
    get() {
      try {
        return storage.getItem(CREDENTIAL_KEY);
      } catch {
        return null;
      }
    },
    set(credential) {
      try {
        storage.setItem(CREDENTIAL_KEY, credential);
      } catch {
        // The page still works this load; a reload needs the link again.
      }
    },
  };
}

// takeCode returns the start code from the address's fragment, or null when
// there's none. The caller strips the fragment from the address bar.
export function takeCode(hash: string): string | null {
  const code = hash.startsWith("#") ? hash.slice(1) : hash;
  return /^[A-Za-z0-9_-]{1,128}$/.test(code) ? code : null;
}

// StartResult is how the page starts: with a credential, or with the reason
// it has none. "no-link" means the page was opened without a start code and
// holds no credential; "link-used" means the code was already spent and no
// stored credential works; "failed" means the core didn't answer. turnedDown
// is the stored credential the core refused on the way, if it did.
export type StartResult =
  | { ok: true; credential: string }
  | { ok: false; reason: "no-link" | "link-used" | "failed"; turnedDown?: string };

// startSession gets the page a credential. A start code in the address is
// always exchanged first, and a credential it brings replaces any stored one,
// which may be left from an earlier start of bunki on the same port. When the
// code brings none, the stored credential is used if the core accepts it. It's
// read after the exchange, since another window may store this start's while
// the exchange runs. Without a code, a stored credential is used as it is; the
// first read finds out whether the core still takes it.
//
// When this returns no credential, Start waits for a stored one that the page
// wasn't refused with. That includes one the core couldn't be asked about here.
export async function startSession(fetchFn: Fetch, store: CredentialStore, code: string | null): Promise<StartResult> {
  if (code === null) {
    const stored = store.get();
    return stored === null ? { ok: false, reason: "no-link" } : { ok: true, credential: stored };
  }
  const exchanged = await exchange(fetchFn, code);
  if (exchanged.ok) {
    store.set(exchanged.credential);
    return exchanged;
  }
  const stored = store.get();
  if (stored !== null) {
    const r = await getTasks(withCredential(fetchFn, stored));
    if (r.ok) {
      return { ok: true, credential: stored };
    }
    if (r.reason === "refused") {
      return { ok: false, reason: exchanged.reason, turnedDown: stored };
    }
  }
  return { ok: false, reason: exchanged.reason };
}

async function exchange(
  fetchFn: Fetch,
  code: string,
): Promise<{ ok: true; credential: string } | { ok: false; reason: "link-used" | "failed" }> {
  try {
    const resp = await fetchFn("/api/session", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ code }),
      cache: "no-store",
    });
    if (resp.status === 403) {
      return { ok: false, reason: (await refusalReason(resp)) === "link-used" ? "link-used" : "failed" };
    }
    const doc: unknown = resp.ok ? await resp.json() : null;
    const credential = typeof doc === "object" && doc !== null ? (doc as { credential?: unknown }).credential : undefined;
    if (typeof credential !== "string" || credential === "") {
      return { ok: false, reason: "failed" };
    }
    return { ok: true, credential };
  } catch {
    return { ok: false, reason: "failed" };
  }
}

// SEND_TIMEOUT_MS is how long a send waits for the core, which waits for
// niwa's retask for up to two minutes.
export const SEND_TIMEOUT_MS = 150_000;

// Declined is one call niwa declined while delivering a message.
export interface Declined {
  tool: string;
  label: string;
}

// SendMode is how a message goes: now, after stopping a Working task's turn, or
// held until the turn ends. None declines what a Waiting task waits on: that's
// sendHeldNow's, which names it.
export type SendMode = "now" | "interrupt" | "hold";

// SendResult is what came of a send. "delivered", "held", "refused" and
// "unreadable" are the core's answers; "credential" means the core didn't
// take the page's credential, and "not-sent" means the core turned the
// request down before giving niwa the message.
// A delivered result's requestDeclined is set when the message ended the
// permission request bunki held for the task, as declined. A refused one's
// mayHaveArrived is set when the message may have arrived all the same, which
// an unreadable answer always leaves open. A held one's waits is set when it
// was to go at once and the session waits on the person.
export type SendResult =
  | { result: "delivered"; declined: Declined[]; requestDeclined?: boolean }
  | { result: "held"; waits?: boolean }
  | { result: "refused"; reason: string; sentence: string; detail: string; mayHaveArrived?: boolean }
  | { result: "unreadable"; sentence: string }
  | { result: "credential" }
  | { result: "not-sent" };

// UNREADABLE is shown when the page can't tell whether niwa got the message.
export const UNREADABLE = "bunki couldn't read niwa's answer. Check the session list before trying again.";

// sendMessage sends text to the task in mode, now unless told otherwise. A
// busy task's answer comes back held. A 503 is not-sent only with the reason
// the core gives when it couldn't read the session list, since it looks there
// before it sends or holds anything. Anything that leaves the page unsure
// whether niwa acted, a timeout or a network failure included, is
// unreadable; the page never sends again on its own.
export async function sendMessage(fetchFn: Fetch, id: string, text: string, mode: SendMode = "now"): Promise<SendResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), SEND_TIMEOUT_MS);
  try {
    const resp = await fetchFn(`/api/tasks/${encodeURIComponent(id)}/messages`, {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ text, mode }),
      cache: "no-store",
      signal: controller.signal,
    });
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "not-sent" };
    }
    if (resp.status >= 400 && resp.status < 500) {
      return { result: "not-sent" };
    }
    if (resp.status === 503 && (await refusalReason(resp)) === "sessions-unreadable") {
      return { result: "not-sent" };
    }
    return await sendAnswer(resp);
  } catch {
    return { result: "unreadable", sentence: UNREADABLE };
  } finally {
    clearTimeout(timer);
  }
}

// sendAnswer reads the core's answer to a send.
async function sendAnswer(resp: Response): Promise<SendResult> {
  const doc: unknown = resp.ok ? await resp.json() : null;
  const d = (typeof doc === "object" && doc !== null ? doc : {}) as Record<string, unknown>;
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  switch (d.result) {
    case "delivered":
      return d.request_declined === true
        ? { result: "delivered", declined: declinedList(d.declined), requestDeclined: true }
        : { result: "delivered", declined: declinedList(d.declined) };
    case "held":
      return d.reason === "waiting" ? { result: "held", waits: true } : { result: "held" };
    case "refused":
      return {
        result: "refused",
        reason: str(d.reason),
        sentence: str(d.sentence),
        detail: str(d.detail),
        ...(d.may_have_arrived === true ? { mayHaveArrived: true } : {}),
      };
  }
  return { result: "unreadable", sentence: UNREADABLE };
}

// SendHeldResult is what came of sending a held message at once: a send's
// answer, or "elsewhere" when that message was already sent, being sent or taken
// back, so nothing was sent now. After each but "credential" and "not-sent" the
// list says where the message is.
export type SendHeldResult = SendResult | { result: "elsewhere" };

// sendHeldNow sends the task's held message with the id message before its turn's
// end. request is the permission request or question a decline was offered for, and
// empty for an interrupt; the core leaves the message waiting when it finds another
// one open.
export async function sendHeldNow(fetchFn: Fetch, id: string, message: string, mode: "interrupt" | "decline", request: string): Promise<SendHeldResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), SEND_TIMEOUT_MS);
  try {
    const resp = await fetchFn(`/api/tasks/${encodeURIComponent(id)}/held/${encodeURIComponent(message)}/send`, {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ mode, request }),
      cache: "no-store",
      signal: controller.signal,
    });
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "not-sent" };
    }
    if (resp.status === 404 || (resp.status === 409 && (await refusalReason(resp)) === "sending")) {
      return { result: "elsewhere" };
    }
    if (resp.status >= 400) {
      return { result: "not-sent" };
    }
    return await sendAnswer(resp);
  } catch {
    return { result: "unreadable", sentence: UNREADABLE };
  } finally {
    clearTimeout(timer);
  }
}

// WithdrawResult is what came of withdrawing a held message: its text, or
// why it stayed. "sending" means a delivery is in flight.
export type WithdrawResult =
  | { ok: true; text: string }
  | { ok: false; reason: "sending" | "gone" | "credential" | "failed" };

// withdrawHeld removes the task's held message with the id message, the one
// the page shows, and answers its text: a waiting message is withdrawn, a
// returned one taken back, and a delivered one's notice cleared, with no
// text. When that message is gone the answer is "gone", and any other the
// task has stays.
export async function withdrawHeld(fetchFn: Fetch, id: string, message: string): Promise<WithdrawResult> {
  try {
    const resp = await fetchFn(`/api/tasks/${encodeURIComponent(id)}/held?message=${encodeURIComponent(message)}`, {
      method: "DELETE",
      headers: { Accept: "application/json" },
      cache: "no-store",
    });
    if (resp.status === 403) {
      return { ok: false, reason: (await refusalReason(resp)) === "credential-refused" ? "credential" : "failed" };
    }
    if (resp.status === 404) {
      return { ok: false, reason: "gone" };
    }
    if (resp.status === 409) {
      return { ok: false, reason: (await refusalReason(resp)) === "sending" ? "sending" : "failed" };
    }
    const doc: unknown = resp.ok ? await resp.json() : null;
    const text = typeof doc === "object" && doc !== null ? (doc as { text?: unknown }).text : undefined;
    return typeof text === "string" ? { ok: true, text } : { ok: false, reason: "failed" };
  } catch {
    return { ok: false, reason: "failed" };
  }
}

function declinedList(v: unknown): Declined[] {
  if (!Array.isArray(v)) {
    return [];
  }
  return v
    .filter((d): d is Record<string, unknown> => typeof d === "object" && d !== null)
    .map((d) => ({ tool: typeof d.tool === "string" ? d.tool : "", label: typeof d.label === "string" ? d.label : "" }));
}

// START_TIMEOUT_MS is how long a start waits for the core, which waits for
// niwa's dispatch for up to ten minutes.
export const START_TIMEOUT_MS = 660_000;

// StartRequest is one task to start. run_as is "plain" or a skill the run-as
// list offered; name is empty when the person gave none.
export interface StartRequest {
  workspace: string;
  run_as: string;
  text: string;
  name: string;
}

// StartWarnings is what niwa warned of as it started a session: its own
// lines, already escaped by the core, and how many more it printed, or parts
// of them, that the core only counted. cutShort is set when bunki stopped
// waiting for the rest of niwa's output, so there may be more than these.
export interface StartWarnings {
  lines: string[];
  leftOut: number;
  cutShort?: true;
}

// startWarnings reads a start's warnings, or null when there are none and
// none may be missing.
function startWarnings(lines: unknown, leftOut: unknown, cutShort: unknown): StartWarnings | null {
  const w: StartWarnings = {
    lines: Array.isArray(lines) ? lines.filter((l): l is string => typeof l === "string") : [],
    leftOut: typeof leftOut === "number" && Number.isInteger(leftOut) && leftOut > 0 ? leftOut : 0,
    ...(cutShort === true && { cutShort }),
  };
  return w.lines.length === 0 && w.leftOut === 0 && w.cutShort === undefined ? null : w;
}

export const START_WARNINGS_KEY = "bunki.start.warnings";

// MAX_KEPT_STARTS is how many starts' warnings the browser keeps, the newest.
export const MAX_KEPT_STARTS = 20;

// KeptWarnings is one start's warnings, under the id of its session.
export interface KeptWarnings extends StartWarnings {
  id: string;
}

// keptWarnings reads the starts' warnings the browser keeps, newest first.
// Storage that throws and anything malformed read as none.
export function keptWarnings(): KeptWarnings[] {
  try {
    const doc: unknown = JSON.parse(window.localStorage.getItem(START_WARNINGS_KEY) ?? "[]");
    return (Array.isArray(doc) ? doc : []).flatMap((e: unknown) => {
      const { id, lines, leftOut, cutShort } = (typeof e === "object" && e !== null ? e : {}) as Record<string, unknown>;
      const w = startWarnings(lines, leftOut, cutShort);
      return typeof id === "string" && id !== "" && w !== null ? [{ id, ...w }] : [];
    });
  } catch {
    return [];
  }
}

// keepWarnings puts one session's warnings in the browser's storage, or with
// null takes them out. Every bunki window shares that storage, so it's read
// again first. A write that throws is dropped.
export function keepWarnings(id: string, warnings: StartWarnings | null): void {
  const others = keptWarnings().filter((k) => k.id !== id);
  const kept = warnings === null ? others : [{ id, ...warnings }, ...others].slice(0, MAX_KEPT_STARTS);
  try {
    window.localStorage.setItem(START_WARNINGS_KEY, JSON.stringify(kept));
  } catch {
    // The page still shows them until it's loaded again.
  }
}

// StartTaskResult is what came of a start, read like a send's result. A start
// carries warnings only when niwa printed some, or may have.
export type StartTaskResult =
  | { result: "started"; id: string; warnings?: StartWarnings }
  | { result: "refused"; reason: string; sentence: string; detail: string }
  | { result: "unreadable"; sentence: string }
  | { result: "credential" }
  | { result: "not-sent" };

// startTask asks the core to start a task. Anything that leaves the page
// unsure whether niwa acted is unreadable; the page never starts again on its
// own.
export async function startTask(fetchFn: Fetch, req: StartRequest): Promise<StartTaskResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), START_TIMEOUT_MS);
  try {
    const body: Record<string, string> = { workspace: req.workspace, run_as: req.run_as, text: req.text };
    if (req.name !== "") {
      body.name = req.name;
    }
    const resp = await fetchFn("/api/tasks", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(body),
      cache: "no-store",
      signal: controller.signal,
    });
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "not-sent" };
    }
    if (resp.status >= 400 && resp.status < 500) {
      return { result: "not-sent" };
    }
    const doc: unknown = resp.ok ? await resp.json() : null;
    const d = (typeof doc === "object" && doc !== null ? doc : {}) as Record<string, unknown>;
    const str = (v: unknown) => (typeof v === "string" ? v : "");
    switch (d.result) {
      case "started": {
        const warnings = startWarnings(d.warnings, d.warnings_left_out, d.warnings_cut_short);
        return { result: "started", id: str(d.id), ...(warnings !== null && { warnings }) };
      }
      case "refused":
        return { result: "refused", reason: str(d.reason), sentence: str(d.sentence), detail: str(d.detail) };
    }
    return { result: "unreadable", sentence: UNREADABLE };
  } catch {
    return { result: "unreadable", sentence: UNREADABLE };
  } finally {
    clearTimeout(timer);
  }
}

// MAKE_POLL_MS is how often the page reads the make while one runs.
export const MAKE_POLL_MS = 1000;

export function getMakes(fetchFn: Fetch): Promise<Result<Makes>> {
  return read<Makes>(fetchFn, "/api/makes", "bunki.makes/v1");
}

// MAKE_TIMEOUT_MS is how long a make's start waits for the core, which
// answers as soon as niwa is running, before niwa prints anything.
export const MAKE_TIMEOUT_MS = 15_000;

// MakeRequest is one workspace to make: its name, its folder, and one
// repository line per --repo, as the person wrote them.
export interface MakeRequest {
  name: string;
  folder: string;
  repos: string[];
  // trust asks bunki to turn on niwa's instance trust in the made
  // workspace's config.
  trust: boolean;
  // skills asks bunki to enable the installed shirabe in the made
  // workspace's config.
  skills?: boolean;
}

// MakeStartResult is what came of asking for a make, read like a start's
// result.
export type MakeStartResult =
  | { result: "started"; id: string }
  | { result: "field"; field: string; line: number | null; sentence: string }
  | { result: "refused"; reason: string; sentence: string; detail: string }
  | { result: "unreadable"; sentence: string }
  | { result: "credential" }
  | { result: "not-sent" };

// startMake asks the core to make a workspace. Anything that leaves the page
// unsure whether the make started is unreadable; the page never asks again
// on its own.
export async function startMake(fetchFn: Fetch, req: MakeRequest): Promise<MakeStartResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), MAKE_TIMEOUT_MS);
  try {
    const resp = await fetchFn("/api/makes", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ name: req.name, folder: req.folder, repos: req.repos, trust: req.trust, ...(req.skills === true ? { skills: true } : {}) }),
      cache: "no-store",
      signal: controller.signal,
    });
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "not-sent" };
    }
    if (resp.status === 400) {
      return fieldAnswer(await resp.json().catch(() => null));
    }
    if (resp.status >= 400 && resp.status < 500) {
      return { result: "not-sent" };
    }
    const doc: unknown = resp.ok ? await resp.json() : null;
    const d = (typeof doc === "object" && doc !== null ? doc : {}) as Record<string, unknown>;
    const str = (v: unknown) => (typeof v === "string" ? v : "");
    switch (d.result) {
      case "started":
        return { result: "started", id: str(d.id) };
      case "refused":
        return { result: "refused", reason: str(d.reason), sentence: str(d.sentence), detail: str(d.detail) };
    }
    return { result: "unreadable", sentence: UNREADABLE_MAKE };
  } catch {
    return { result: "unreadable", sentence: UNREADABLE_MAKE };
  } finally {
    clearTimeout(timer);
  }
}

// fieldAnswer reads bunki-core's 400 answer to a make: the field at fault and
// its sentence, and the line for a repository line. Any other 400 is a
// request the core turned away.
function fieldAnswer(doc: unknown): MakeStartResult {
  const d = (typeof doc === "object" && doc !== null ? doc : {}) as Record<string, unknown>;
  const field = d.field;
  if ((field !== "name" && field !== "repos" && field !== "folder") || typeof d.sentence !== "string" || d.sentence === "") {
    return { result: "not-sent" };
  }
  const line = typeof d.line === "number" && Number.isInteger(d.line) && d.line >= 0 ? d.line : null;
  return { result: "field", field, line, sentence: d.sentence };
}

// UNREADABLE_MAKE is shown when the page can't tell whether the make started.
export const UNREADABLE_MAKE = "bunki couldn't read the core's answer. Check the list of workspaces before trying again.";

// UNREADABLE_RETRY and UNREADABLE_DISMISS are shown when the page can't tell
// whether a retry started or a record was dismissed.
export const UNREADABLE_RETRY = "bunki couldn't read the core's answer, so it can't tell whether the retry started.";
export const UNREADABLE_DISMISS = "bunki couldn't read the core's answer, so it can't tell whether the record was dismissed.";

// RetryResult is what came of asking for a retry, read like a make's start.
export type RetryResult = Exclude<MakeStartResult, { result: "field" }>;

// DismissResult is what came of asking to dismiss a record.
export type DismissResult =
  | { result: "dismissed" }
  | { result: "refused"; reason: string; sentence: string; detail: string }
  | { result: "unreadable"; sentence: string }
  | { result: "credential" }
  | { result: "not-sent" };

// ask sends one request that changes something and reads the core's answer
// document, or says why there's none: a refused credential, a request the
// core turned away (any other 4xx), or an answer that can't be read.
async function ask(
  fetchFn: Fetch,
  path: string,
  method: string,
  body: string | undefined,
): Promise<Record<string, unknown> | "credential" | "not-sent" | "unreadable"> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), MAKE_TIMEOUT_MS);
  try {
    const init: RequestInit = { method, headers: { Accept: "application/json" }, cache: "no-store", signal: controller.signal };
    if (body !== undefined) {
      init.headers = { Accept: "application/json", "Content-Type": "application/json" };
      init.body = body;
    }
    const resp = await fetchFn(path, init);
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? "credential" : "not-sent";
    }
    if (resp.status >= 400 && resp.status < 500) {
      return "not-sent";
    }
    const doc: unknown = resp.ok ? await resp.json() : null;
    return typeof doc === "object" && doc !== null ? (doc as Record<string, unknown>) : {};
  } catch {
    return "unreadable";
  } finally {
    clearTimeout(timer);
  }
}

function text(v: unknown): string {
  return typeof v === "string" ? v : "";
}

// retryRepo asks the core to retry one repository of a kept record. Like a
// make, the page never asks again on its own.
export async function retryRepo(fetchFn: Fetch, id: string, repo: string): Promise<RetryResult> {
  const d = await ask(fetchFn, `/api/makes/${encodeURIComponent(id)}/retry`, "POST", JSON.stringify({ repo }));
  if (d === "credential" || d === "not-sent") {
    return { result: d };
  }
  if (d !== "unreadable") {
    switch (d.result) {
      case "started":
        return { result: "started", id: text(d.id) };
      case "refused":
        return { result: "refused", reason: text(d.reason), sentence: text(d.sentence), detail: text(d.detail) };
    }
  }
  return { result: "unreadable", sentence: UNREADABLE_RETRY };
}

// dismissMake asks the core to forget its record of a workspace.
export async function dismissMake(fetchFn: Fetch, id: string): Promise<DismissResult> {
  const d = await ask(fetchFn, `/api/makes/${encodeURIComponent(id)}`, "DELETE", undefined);
  if (d === "credential" || d === "not-sent") {
    return { result: d };
  }
  if (d !== "unreadable") {
    switch (d.result) {
      case "dismissed":
        return { result: "dismissed" };
      case "refused":
        return { result: "refused", reason: text(d.reason), sentence: text(d.sentence), detail: text(d.detail) };
    }
  }
  return { result: "unreadable", sentence: UNREADABLE_DISMISS };
}

// REMOVE_TIMEOUT_MS is how long a removal waits for the core, which stops
// niwa's cleanup after five minutes (RemoveTimeout in niwarun).
export const REMOVE_TIMEOUT_MS = 330_000;

// RemoveResult is what came of asking the core to remove a session.
// "removed", "refused" and "unreadable" are the core's answers, and
// "unreadable" also stands for any answer the page can't read or a request
// that didn't reach the core; "credential" means the core didn't take the
// page's credential.
export type RemoveResult =
  | { result: "removed" }
  | { result: "refused"; reason: string; sentence: string; detail: string }
  | { result: "unreadable" }
  | { result: "credential" };

// removeSession asks the core to remove the listed session id through niwa's
// cleanup. The page never asks again on its own.
export async function removeSession(fetchFn: Fetch, id: string): Promise<RemoveResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REMOVE_TIMEOUT_MS);
  try {
    const resp = await fetchFn(`/api/tasks/${encodeURIComponent(id)}/remove`, {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: "{}",
      cache: "no-store",
      signal: controller.signal,
    });
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "unreadable" };
    }
    if (resp.status !== 200) {
      return { result: "unreadable" };
    }
    const doc: unknown = await resp.json();
    const d = (typeof doc === "object" && doc !== null ? doc : {}) as Record<string, unknown>;
    switch (d.result) {
      case "removed":
        return { result: "removed" };
      case "refused":
        return { result: "refused", reason: text(d.reason), sentence: text(d.sentence), detail: text(d.detail) };
    }
    return { result: "unreadable" };
  } catch {
    return { result: "unreadable" };
  } finally {
    clearTimeout(timer);
  }
}

// PresenceState is the page's word on whether the person is in the open
// session: present, away (the window lost focus or went idle) or left (the
// session was closed, or the page is going away). open says only that the window
// has the session open: a window that's away repeats it, and any window says it
// for the next session while the last one's left is unanswered.
export type PresenceState = "present" | "away" | "left" | "open";

// PresenceWord is one word to POST /api/presence: the window's workspace
// root, the session it's about, the state, the id of the window that says it,
// and the word's number, which counts up in each window.
export interface PresenceWord {
  workspace: string;
  task: string;
  state: PresenceState;
  window: string;
  word: number;
}

// Lease is bunki-core's last known outcome of the lease for the word's
// session: held, pending (no take yet, or koto has no anchor for it yet),
// failed, or none (no lease wanted).
export type Lease = "held" | "pending" | "failed" | "none";

// PresenceResult is what came of a word: the lease's outcome, a credential
// the core didn't take, or anything else (another refusal, an answer the page
// can't read, no answer at all, the 204 to an open), which tells the page
// nothing about the lease.
export type PresenceResult = { result: "lease"; lease: Lease } | { result: "credential" } | { result: "unreadable" };

// PRESENCE_TIMEOUT_MS is how long a word waits for the core, which answers at
// once without waiting on koto. It's under the 10-second beat, so a word
// never outlives the next one.
export const PRESENCE_TIMEOUT_MS = 8000;

const LEASES: readonly string[] = ["held", "pending", "failed", "none"];

// postPresence sends one presence word with the page's credentialed fetch.
// keepalive asks the browser to finish the request after the page is gone,
// for the word sent on pagehide. A word that isn't answered is never sent
// again: the next change or beat carries the page's state anyway.
export async function postPresence(fetchFn: Fetch, word: PresenceWord, keepalive = false): Promise<PresenceResult> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), PRESENCE_TIMEOUT_MS);
  try {
    const init: RequestInit = {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ workspace: word.workspace, task: word.task, state: word.state, window: word.window, word: word.word }),
      cache: "no-store",
      signal: controller.signal,
    };
    if (keepalive) {
      init.keepalive = true;
    }
    const resp = await fetchFn("/api/presence", init);
    if (resp.status === 403) {
      return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "unreadable" };
    }
    if (resp.status !== 200) {
      return { result: "unreadable" };
    }
    const doc: unknown = await resp.json();
    const lease = typeof doc === "object" && doc !== null ? (doc as { lease?: unknown }).lease : undefined;
    return typeof lease === "string" && LEASES.includes(lease) ? { result: "lease", lease: lease as Lease } : { result: "unreadable" };
  } catch {
    return { result: "unreadable" };
  } finally {
    clearTimeout(timer);
  }
}

// Answer is the person's answer to a permission request.
export type Answer = "allow" | "deny";

// AnswerResult is what came of answering a request: applied, or why not.
// "ended" means bunki-core couldn't take an answer to the request just then: it
// was already answered, withdrawn or timed out, or the session was last seen no
// longer waiting on it, which a later permission wait can undo;
// "not_delivered" means the answer didn't reach the session, where the
// request may or may not still be open; "not_shown" means bunki-core refused
// an allow for a shortened request because the text the page showed wasn't the
// whole of it, and the request still waits; "not_known" means bunki-core has
// the answer and can't tell yet whether it went to the session, so the request
// takes no other, and its line in the conversation says what came of it.
export type AnswerResult =
  | { ok: true }
  | { ok: false; reason: "ended" | "not_delivered" | "not_shown" | "not_known" | "gone" | "credential" | "failed" };

// sha256Hex is the SHA-256 of text's UTF-8 bytes, in lowercase hex.
export async function sha256Hex(text: string): Promise<string> {
  const sum = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(sum), (b) => b.toString(16).padStart(2, "0")).join("");
}

// answerRequest posts the person's answer to the task's permission request.
// An allow for a shortened request passes shown, the text the card showed
// when the person clicked, and carries its digest as shown_sha256:
// bunki-core allows the request only when that is the whole text's digest.
export async function answerRequest(
  fetchFn: Fetch,
  taskId: string,
  requestId: string,
  answer: Answer,
  shown?: string,
): Promise<AnswerResult> {
  try {
    const body = answer === "allow" && shown !== undefined ? { answer, shown_sha256: await sha256Hex(shown) } : { answer };
    const r = await postAnswer(fetchFn, taskId, requestId, body);
    return r === "applied" ? { ok: true } : { ok: false, reason: r === "not_chosen" ? "ended" : r };
  } catch {
    return { ok: false, reason: "failed" };
  }
}

// postAnswer posts one answer to a request or a question the task's session
// raised, and reads what came of it: "applied", or why not. A 409 with a
// reason the page doesn't know reads "ended". It throws when the core can't be
// reached or its answer isn't JSON.
async function postAnswer(
  fetchFn: Fetch,
  taskId: string,
  requestId: string,
  body: object,
): Promise<"applied" | "ended" | "not_delivered" | "not_shown" | "not_chosen" | "not_known" | "gone" | "credential" | "failed"> {
  const resp = await fetchFn(`/api/tasks/${encodeURIComponent(taskId)}/requests/${encodeURIComponent(requestId)}`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json" },
    cache: "no-store",
    body: JSON.stringify(body),
  });
  if (resp.status === 403) {
    return (await refusalReason(resp)) === "credential-refused" ? "credential" : "failed";
  }
  if (resp.status === 404) {
    return "gone";
  }
  if (resp.status === 409) {
    const why = await refusalReason(resp);
    return why === "not_delivered" || why === "not_shown" || why === "not_chosen" ? why : "ended";
  }
  if (resp.status === 202) {
    return (await refusalReason(resp)) === "not_known" ? "not_known" : "failed";
  }
  const doc: unknown = resp.ok ? await resp.json() : null;
  const applied = typeof doc === "object" && doc !== null ? (doc as { applied?: unknown }).applied : undefined;
  return applied === true ? "applied" : "failed";
}

// QuestionPick is the person's answer to one question of a call: the question's place,
// the places of the options picked, all from 0, and the text they typed, ""
// for none. A question the person skipped has no pick.
export interface QuestionPick {
  question: number;
  options: number[];
  text: string;
}

// QuestionReply is what the person did with a question: answered it, or
// closed it with no answer.
export type QuestionReply = { picks: QuestionPick[] } | "dismiss";

// QuestionResult is what came of a reply, as an AnswerResult is.
// "not_chosen" means the core read no answer in the picks and the question
// still waits.
export type QuestionResult =
  | { ok: true }
  | { ok: false; reason: "ended" | "not_delivered" | "not_chosen" | "not_known" | "gone" | "credential" | "failed" };

// answerQuestion posts the person's reply to the question questionId of the
// task's session. Dismissing posts a deny, which closes the question and
// carries no answer.
export async function answerQuestion(fetchFn: Fetch, taskId: string, questionId: string, reply: QuestionReply): Promise<QuestionResult> {
  try {
    const body = reply === "dismiss" ? { answer: "deny" } : { answer: "choose", picks: reply.picks };
    const r = await postAnswer(fetchFn, taskId, questionId, body);
    return r === "applied" ? { ok: true } : { ok: false, reason: r === "not_shown" ? "ended" : r };
  } catch {
    return { ok: false, reason: "failed" };
  }
}
