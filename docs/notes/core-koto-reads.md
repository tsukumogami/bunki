# What bunki-core reads from koto

Read this before changing the steps, needs, wait, raiser or mode routes, `core/internal/kotorun`, or a document's schema.

## Workflow steps

`GET /api/tasks/{id}/steps` answers the
`bunki.steps/v1` document of a listed task: the running root workflows koto
lists for its instance folder, each with its id, state and last activity,
latest first (`core/internal/steps`), `none` when there's nothing to show and
`unreadable` when the read fails, which the pane's Steps tab
(`ui/src/StepsTab.tsx`) shows as "The workflow step can't be read." Each run may also carry `history`, every state koto
recorded it entering with koto's `entered_at`, oldest first and repeats
kept, as koto's `steps.entries` give them; it's written only when the row's
`steps` has `complete: true` and 1 to 1,000 entries, each state passing the
name check ids and states pass, each `entered_at` at most 40 bytes and an
RFC 3339 time, and the last entry's state the row's state. Otherwise it's
left out, which means the run's history can't be read; that costs only that
run's history, never the read. The tab lists each run's entries oldest first, or, when the run has no
`history`, "The step history can't be read." over the one step that's known; a
failed read, a switch and a lost connection leave no list, and
`ui/test/steps.test.tsx` covers each. bunki-core reads it by running `koto session
list --steps --execution-dir <folder>` from that folder, through
`core/internal/kotorun`, and, only when that run exits 2 (koto 0.51.0 and
older refuse `--steps` so) or prints more than 1 MiB
(`kotorun.ErrAnswerTooLarge`), `koto session list --execution-dir <folder>`
under the same deadline and slot, whose runs then carry no history; any
other failure of either run is `unreadable`, koto's stderr is never read (it
goes to the null device, so nothing koto leaves running can cost an answer by
holding it open),
and nothing is remembered between reads. `kotorun` bounds each run by
`kotorun.Timeout` (3 seconds), within the one 3-second deadline of the
read, and kills koto's process group when it's cut short. koto runs on its local session backend
(`KOTO_SESSION_BACKEND=local`, and no other `KOTO_SESSION_` variable reaches it):
under `--execution-dir` koto leaves out every row only the cloud bucket holds,
so a folder's rows come from this host's session store whichever backend the
person uses, and the cloud backend's listing of the whole bucket, which koto
0.51.0 makes before a listing it hasn't made lately, takes far longer than
3 seconds. koto 0.51.0's answer also carries `excluded_remote_only`, which
the read ignores. A folder has at most one koto read at a
time: a request made while one runs waits for its answer. At most two reads
start koto at once (`StepSlots` in `core/internal/api/steps.go`); a read that
finds both taken answers 503 at once, while one that runs no koto (no folder,
or one that's missing) takes no slot.

## Needs

`GET /api/tasks/{id}/needs` answers the
`bunki.needs/v1` document of a listed task: the open needs waiting on the
person in the session tree under the task's koto anchor, `anchor-<harness
session id>`, built from the listed task's own session id, never from the
request (`core/internal/needs`). bunki-core reads it by running `koto
decisions open --person owner --at <anchor> --format v1` from `/`
(`kotorun.RootDir`), through `kotorun`'s `Needs`, under the same environment
rule and process-group kill as the listings, with a limit of its own, 30
seconds (`kotorun.NeedsTimeout`, which only the content read below shares; every
other koto read keeps the 3-second `Timeout`), and an answer cap of 4 MiB (`kotorun.NeedsMaxAnswer`). An answer in shape is
`ok`, with the items whose `waiting_on` is `person:owner` and whose kind is
`open` or `carried`, in koto's order; `unread` is true when koto's unread
list isn't empty. One in shape with no `covered`, or a null one, comes from
a koto released before it read an anchor's whole family: it answers for the
anchor's own tree but leaves out the needs raised under the family's later
anchors (`anchor-<id>-s2` and on), so it's `ok` with its items checked as
any answer's are and `family_unread: true` (left out when false). A
`covered` that's there must be a list of strings. Exit 2 is `update_koto`:
the koto there refuses the read's flags and can't read the tree at all. Exit 1 refusing with `unknown_session` or `no_anchor` is `ok` with no
needs, as is a task with no harness session id, which runs no koto; a
listed task whose session id fails niwarun's check (`NewSessionID`) answers
`unreadable` without running koto. Exit 3, any other exit or refusal, the 30-second cut, an answer past the cap and an
answer out of shape are `unreadable`. Each need carries its identity, its
`need_kind` (a missing or unknown one reads `ask`), the question and each
choice's label and meaning passed through `shown.Show` as a permission
request's text is, its age in seconds, and `raised_by`: koto's name for the
raiser and, read back by `kotorun.AnchorSessions` beside `AnchorFor`, when that name is `anchor-<id>` or a later anchor of the same
family, `anchor-<id>-s<n>` with n of 2 or more and no leading zero, and just
one listed task has harness session id `<id>`, that task's id. A raiser is
never matched by a display name. An identity off koto's identity grammar
(`pagedata.NeedIdentityPattern`, which the schema's `identity` carries as
its pattern), or a raiser name holding any character `shown.Show` would
escape, or a newline or tab (`shown.Plain`, the same check the steps read
holds ids and states to), makes the answer `unreadable`. An anchor has at most one koto read at a
time, shared by every request made while it runs, and the answer of a read
that took under 3 seconds isn't kept, unless it waited in line (below). At most two needs reads start koto at once (`NeedsSlots` in
`core/internal/api/needs.go`), counted apart from `StepSlots`, the two
routes each one `sharedReads` (`core/internal/api/shared.go`); a read that
finds both taken answers 503 at once.

koto's answer also lists open questions that wait on somebody other than the
person, and those are never needs: nothing counts them, reads what they say or
notifies for them. The document names them in `elsewhere`, left out when empty,
each with its identity and `waiting_on`, so the page can say whom a session
waits on. `session:<name>` and `anchor:<name>` are both of kind `session`,
`person:<handle>` is `person` and anything else `unknown`. `name` is koto's,
left out when it fails `shown.Plain`, which doesn't make the answer
`unreadable`; `task_id` is the listed session's, by its anchor as a raiser's is,
never by a display name. `settled`, also left out when empty, is the identities
of the questions koto lists with the kind `settled`, `settled-on-intent`,
`withdrawn` or `moot`: they wait on nobody. No koto up to 0.65.0 lists a
question that waits on a person other than the owner here, so the page can't
tell whom that one waits on. An item with no `waiting_on` makes the answer
`unreadable`; koto 0.56.0, the oldest bunki works with, writes it.

koto goes through its whole store for this read, so with a large one it takes
longer than the page's 4-second request (bunki#358). A read that has run for
`NeedsWait` (3 s) goes on without its requests: they get 202 with no body,
which the page takes as still reading, never as a failure. Its answer is kept
(`sharedReads.keep`), one for each anchor: every request gets it for
`NeedsRest` (8 s) after the read ended, in which koto isn't run for that
anchor, and the first request gets it however late, up to `NeedsKept` (2
minutes), after which it's dropped. The rest is over the page's longest cycle,
so each open window or reload gets the answer; `NeedsKept` is for a browser
that holds a hidden page's timers to one a minute. Once a
kept answer has been given and its rest is over, it isn't served again, and
the next read's answer replaces it, so an older answer never follows a newer
one.

A read that finds both slots taken also waits in line, once for each anchor,
and core starts the first in line itself when a slot frees and keeps its
answer, so reads that are always slow, or always cut at the limit, don't keep
another session's from running. An anchor nobody asks for within `NeedsKept`
leaves the line. bunki stopping cancels the reads that run and starts none in
line. The 202 and the 503 both renew the raiser names of the task's last
answer (`raiserNames.renew`), so the needs a page goes on showing keep their
stop marks. `core/internal/api/needslow_test.go` covers all of it with a koto
held by channels and short times set on the reads.

## What an ask says

Each need also carries `content`: what the session that raised it wrote beside
the question, such as what's needed, the background, a command, a reason for
each answer and what waits on it. bunki-core reads it by running `koto
decisions content read -- <identity>` from `/`, through `kotorun`'s `Content`,
with the needs read's 30-second limit and an answer cap of 64 KiB
(`kotorun.ContentMaxAnswer`). The identity is a `kotorun.NeedID`, made only by
`NewNeedID` and only from a needs answer, never from a request; the `--` is
there because a koto name may start with `-`. The needs parse and
`ReadContent` are in `core/internal/needs`.

`content.status` is one of five:

- `reading`: not read yet;
- `read`: koto exited 0 with a JSON object in shape, whatever it wrote to
  stderr, which is never read;
- `not_shown`: koto exited 0 with anything else, or with a key that starts
  with `must_`, which its writer uses for something a reader has to know
  about;
- `none`: koto exited 2 refusing with `decision_not_found`, and nothing else
  does this;
- `unreadable`: every other exit or refusal, a reason bunki doesn't know
  included, a run cut at the limit and a koto without the command. The ask
  still shows, with its question.

`needContents` in `core/internal/api/contents.go` is the one place that decides
when a content is read. The rule it keeps: once koto has given a content, no
page load or refresh reads it again while its ask is listed. The needs answer
starts the reads, one at a time in the background, so no request waits for one,
and the page gets the content with a later needs answer. `read` and `not_shown`
are final. `none` is read once more a minute later, since the tool that raises
an ask stores its content in a second koto run, and a `none` then is final.
Until that second look an ask raised less than a minute before the read stays
`reading`, and an older one is `none`. `unreadable` is read again by the first
needs answer five minutes or more after it failed. An ask is forgotten once
every tree that listed it has had a complete answer without it, so an answer
with `unread` or `family_unread` forgets nothing. The tree of a session that
left the list is never read again, so when 512 are held and a new ask comes,
those no answer has listed for an hour go first. When none can go, the new ask
reads `unreadable`, with no koto run, until there's room. Nothing is written down: a
restarted bunki-core reads each ask once again. `contents_test.go` beside it
counts the reads.

The watch loop starts no content read of its own. Its needs reads are the route's,
so their answers come to `needContents` as a request's do, and it's told when a
content has been read (`Loop.ContentChanged`). It then puts that content in the
entry of each tree that holds the need, in a commit that changes nothing else, and
without waiting for the next needs answer. A content that's let go of stays in the
entry as it was until the need goes from it. `loopcontents_test.go` counts koto's
runs with the loop's cycles, a second window and requests at once.

Every text goes through `shown.Show`, as a question does, with `shortened` and
`full_text`. The command doesn't: it's sent whole, for copying, or not at all.
One that isn't a single line of printable ASCII of at most 1,024 bytes is left
out and `command_withheld` is true.

A label the page shows can differ from koto's own when it holds invisible
characters, since `shown.Show` writes those out. Whatever sends an answer back
to koto has to send koto's label, not the one shown.

## Answering a question

`GET /api/tasks/{id}/needs/{session}/{decision}/answer` says whether bunki can hand
koto a person's answer to one question, `{"schema":"bunki.need-answer/v1",
"buttons":true}`, and a `POST` there with `{"choice":"<key>"}` hands it over. `{id}`
is the session whose tree lists the question, and the last two parts are its
identity. Both routes compare the path with the last needs answer for that tree and
answer 404 when it isn't there. A press also gets 404 for a key the question doesn't
have, 400 for a body out of shape, 409 while another press for the same question runs,
and 503 while bunki-core shuts down. After each of them this press sent nothing, and
the page reads the questions again; after a 409 the other press may have sent an
answer. What koto is given always comes from koto's own answer. The code is
`core/internal/api/answer.go` and `core/internal/needs/answer.go`.

A page needs two things before it shows a button: the look's yes, and a `key` on the
option. `needs.Offer` gives the keys, when the needs document or the feed's entry is
made:

- Only a content that's `read`, with its command shown, or `none` gives any. `none`
  is koto's clear word that nothing was stored; a read that failed or was cut never
  counts as it. With `none` the question and every option have to show whole.
- The options are koto's own when the question has any, else the content's, matched
  by the label as koto keeps it, which the page never gets. Two options with one
  label give no keys at all.
- The option that asks for the person's own words has `own_words` and no key.
  `needs.OwnWords` is the one place its label is written, from the options shirabe
  gives a question by default.

The look is made when a card first shows, and again only after one that couldn't find
out. It keeps nothing but the yes or no.
It finds the instance the asking session runs in and reads that instance's settings
([core-guards.md](core-guards.md), "The settings an answer runs with"). A session
niwa lists is known by the session id in its anchor's name. Any other asker is a
workflow: koto's plain listing of the tree's own instance has to name it exactly
once, in a folder that lies in one listed instance only, which a worktree below the
instance's folder does. If no instance or two could be meant, the
look says no. It then reads the question (`koto decisions history`, on the local
store), and says yes only if a press could send its answer now. Two looks run at
once at most (`AnswerLookSlots`).

A look that couldn't find out says neither: a run of koto that failed is never a no. When
koto couldn't be started, failed or was stopped at its limit, for the listing or for
the question's history, or gave one that isn't in shape, the look answers 503 with
`busy, try again` and no word of why. The page keeps a no
until the person leaves the workspace or loads the page again, so one slow moment of
koto's mustn't become one. An instance that can't be told for sure from a listing
that koto did give stays a no, and so do an asker niwa doesn't list, a folder that's
gone and settings that can't be used.

Three things have to hold in that read, for the look and again right before a press
(`Standing.Answerable`): the question is open, it waits on the owner (`addressee`),
and the history has an `unread` member. koto writes that member, empty or not, from
0.64.0 on. The same release is the first that refuses an answer given where the
asking session doesn't run; koto 0.56.0 to 0.63.0 take the same command, record the
answer on this machine and exit 0, and the session never sees it. bunki works with
those versions otherwise, so the member is what keeps an answer from them.

A press sends nothing unless they hold. It then reads the settings again,
and runs `koto decisions answer` from the instance's folder with them. One press runs
at a time for a question; a second gets 409. The run goes on when the page goes away.
koto has 45 seconds for the answer (`kotorun.AnswerTimeout`), 20 for each of the two
reads of the question and 3 for the listing, 88 in all. Before that the press looks
the question up in niwa's listing of sessions, which can take 10 more when the last
one is old, so the page waits for about 100.

The answer is `bunki.need-answered/v1`. Only two things make it `recorded`: koto
exited 0, or the question read again shows this very answer, given through bunki.
After any other end bunki reads the question again before it says anything
(`needs.Settle`):

- `not_recorded`, with a `reason`. `try_again` comes only with `unreachable`,
  `timeout` and `throttled`, while the question is still open, and with
  `not_checked`, when a read before the answer failed: that of the question, or
  koto's listing, which says where the asking session runs. Nothing was sent, and the
  next press reads both first. A listing that failed isn't `settings`, which the page
  takes as final.
  - `update_koto` and `passed_on`: the read before the press found an older koto, or
    a question that waits on somebody else now. Nothing was sent.
  - `settings`: the asking session's instance, or its store settings, can't be used
    any more. Nothing was sent.
  - `elsewhere`: the asking session runs on another machine, which `machine` names
    when koto does.
  - `store_mismatch`: that session belongs to another store than its instance's
    settings name. koto's own message names both, so none of it is passed on.
    A session opened on the local store while the settings name a shared one isn't
    refused: koto 0.65.0 records the answer in the local store, where the session
    reads it, and puts a copy into the shared one.
  - `copied_home` carries the `command` koto's message gives, for the person to run.
  - `upload_owed`: koto has to upload something it recorded earlier before it takes
    an answer, with the `command` for that.
  - `denied`: the store refused this machine. `unreadable`: koto couldn't make out
    where the session is kept, for a reason that trying again doesn't change or that
    bunki doesn't know.
  - `refused`: koto refused the answer for any other reason, a `session_conflict` it
    didn't apply among them, or couldn't be started.
  - `other_answer`: koto was called and another answer stands. `not_taken`: koto
    takes no answer to the question any more, and this machine's own store doesn't
    show why. `closed`: koto was called, didn't say it applied the answer, and the
    question is closed without one.
- `answered`: the question was no longer open before the press, so nothing was sent.
  With an `answer` that's what stands. With the reason `closed` nobody answered it:
  its asker took it back, or it was settled without an answer.
- `not_known`: koto was stopped at its limit, or ended without a word, or says it
  applied the answer, and the question read again settles nothing. It's also what a
  failed write gives when koto doesn't say whether anything was written and the
  question can't be read again. If the question shows
  another answer, that's `other_answer`. If it's closed without one, that's `closed`,
  unless koto said it applied the answer: then it stays `not_known`.

A `recorded` answer with `not_uploaded` is on this machine alone. Its `command` is
the one koto printed, and is missing when koto named none or bunki withheld it
(below). It's also missing when the store's version floor (koto's `version_floor_` codes)
stopped the upload: this koto may be too old for the store, or couldn't read the floor.
With `upload_unknown`
bunki knows of the answer only from reading the question again, as after a koto that
was stopped, so nothing says whether it was uploaded. koto's `session_conflict`
comes with a `resolve_command`, which bunki leaves out: it holds a choice between
two copies of the session, one of which is lost.

Of koto's own texts only the machine's name and a command are passed on, the command
only when it's plain words, and neither when it holds one of the settings that koto
run was given (`kotorun.Result.HoldsSetting`). A setting of 8 characters or more
counts anywhere in the text, a shorter one, such as a region, only as a word of its
own. Of an address the host, the name and password, and every other part of 8
characters or more count too, as they stand there and with %-escapes undone; a shorter
part, such as a two-letter folder of its path, doesn't. An address with a slash missing
after its scheme, or one in the password, isn't taken apart right, so only the whole
of it and some of its parts count. The backend's name is one of the settings, so a machine called `cloud-1` loses
its name, and a bucket called `session` would hide nearly every command. So two
commands bunki knows word for word are shown whatever the settings are:
`koto session new-home-id`, and `koto session flush` with the name of the session that
asked, which the page has already. Of a message that names several commands only the
first counts, and when that one is withheld none is shown, since a later one can be a
step for afterwards. What happened always reaches the page: a withheld text changes no
`result` and no `reason`. The page can't tell a withheld text from a koto that named
none, so its sentences have to be true of both. bunki runs none of the commands. koto's standard error is looked through for
its "nothing was written" and is never logged or sent.

koto reads a config file in the folder it runs from only
after a person has trusted that file's exact bytes, so running the answer from the
instance's folder doesn't let a repository's file choose the store. The fake koto has
no such file, so no test here shows it.

## A stopped session's wait

`GET /api/tasks/{id}/wait` answers
the `bunki.wait/v1` document of a listed task, what koto says a stopped
session waits for (`core/internal/waits`). Only a session bunki-core marks
`your_turn` or `waiting` is read; any other answers `{"status":"not_stopped"}`
without koto. bunki-core runs `koto wait show --harness-session <id>
--format v1` from `/`, through `kotorun`'s `WaitByHarness`, with the
listing's environment rule, 3-second `Timeout`, kill and 1 MiB cap
(`kotorun.MaxAnswer`). `<id>` is a `kotorun.HarnessID`, made only by
`HarnessIDFor`, which keeps a session id only when it also passes koto's
token rule and starts with a letter or digit, so a niwa id holding a '.'
answers `unreadable` without koto. Exit 2 is `update_koto`; any other
non-zero exit, a run error and an answer out of shape (not an object, an
`error` member, `v` not 1, a reason koto doesn't write, `armed` not a
boolean, a wait or need out of shape) are `unreadable`; a wait in effect
whose `activity_hook` is `unseen` is `unconfirmed` (`seen` and `host`, which
koto v0.56.1 writes for a wait the host ends, are trusted alike); anything
else is `ok`,
with `armed`, `reason`, the wait (its `recorded_at`, `activity_hook`, items
and `ended_at`), the needs and koto's session name. Only `ok` carries more
than `status`. Every string from koto passes through `shown.Show`, and a
`session` item's names are matched to listed tasks as a need's raiser is.
The route has at most one koto read of a harness session at a time, shared as
the needs route's are. The watch loop's reads aren't shared with it, and one the
loop let go of can still run beside the next. At most four wait reads start koto
at once (`WaitSlots` in `core/internal/api/waits.go`), the watch loop's included,
counted apart from the steps and needs slots.

## A need's raiser's wait

`GET /api/tasks/{top}/raisers/{name}/wait` (the pattern's variable is
still `{id}`, so an unlisted top is 404 as on every task route) answers the
same `bunki.wait/v1` document for a need's raiser, which may be a session no
task lists, read by its koto name: `koto wait show <name> --format v1` from
`/`, through `kotorun`'s `WaitByName`, with the same environment rule,
timeout, kill and cap, mapped by the same rules (`waits.RunByName` and
`waits.Run` share one mapping). `<name>` is a `kotorun.SessionName`, made
only by `NewSessionName`, which takes koto's session-name form
`^[a-zA-Z][a-zA-Z0-9._~-]*$` up to 256 bytes (`MaxSessionName`), so it
starts with a letter and can't read as a flag, and which only the needs
parse calls, on the `raised_by` koto wrote for a need it keeps; a raiser
off that form gets no name, so its needs get no stop mark rather than a
wrong one. The needs answer carries them as `needs.Answer.Raisers`, each
once in koto's order, never in the document. The raiser-name map
(`core/internal/api/raisers.go`) records, under the top's task id, each
raiser name an `ok` needs read of that top returned, with the time, before
the document is written; a needs read that ended and isn't `ok` records
nothing and renews nothing, while a 202 or a 503 renews the names not yet
expired. The route looks `{name}` up by equality under that top and
hands koto the stored `SessionName`, never the request's string; a name
not recorded for that top, named under another top only, or last named 20
seconds ago or more (`RaiserTTL`, over twice the page's longest needs cycle)
is 404 without koto, and the map drops
expired names on each record. There's no stopped check: a Working raiser
is read too. The read shares `waitReads`, its four slots and the 503 at
once, with the harness reads, single-flight keyed by top and name
(`raiserKey`, which can't collide with a harness id), so two tops' reads of
one name are two reads. `TestRaiser...` in `core/cmd/bunki-core` checks the
route against the fake koto, and `core/internal/api/raisers_test.go` the
map's expiry on an injected clock.

## Whether a session is interactive

`GET /api/tasks/{id}/mode` answers the `bunki.mode/v1` document,
whether koto counts a stopped session as interactive, which decides a stop
with nothing armed. Only a session bunki-core marks `your_turn` (stopped, no
harness hold) is read; any other answers `{"status":"not_asked"}` without
koto. bunki-core runs `koto session mode get <id>` from `/`, through
`kotorun`'s `Mode`, with the same `HarnessID`, environment rule, timeout,
kill and cap. `core/internal/waits.ReadMode` maps exit 0 with `v` 1 and
`interactive` true to `interactive` and with `interactive` false to
`not_interactive`; anything else, exit 2 from a koto without the command
included, is `unreadable`. One answer follows niwa instead: when `because`
is `no-record`, a session whose row in niwa's listing has the mode `auto`
reads `not_interactive` when niwa can tell that no person was active in it
in the last 900 seconds (`waits.PersonWindow`, koto's default window): its
activity is `none`, `beyond-read`, or a time outside the window (up to 60
seconds ahead is inside it). Any other activity, or none given, leaves it
`interactive`. A harness session has
at most one mode read at a time, shared the same way, and at most two start
koto at once (`ModeSlots` in `core/internal/api/mode.go`), counted apart
from every other route's slots. The page asks for it only for a session
whose wait answer is `ok` with nothing armed (`armed` false, or a wait
that's null or ended): interactive reads Replied, "Turn ended"; not
interactive is the Stuck fault, the danger triangle, with its reason's
line; unreadable or a failed read is can't tell.

## Waits and modes in the watch loop

`core/internal/watch/koto.go` reads the wait of each stopped session some window
shows, and its mode when the wait's answer leaves the stop's meaning to it: marked
`your_turn`, `ok` and nothing armed. The answers go into the session's entry in the
store. What windows show comes from the feeds (`Loop.SetFeed` in `open.go`). The
page opens none yet, so in the app the loop runs no koto and the routes above are
all there is.

A read is run only on a sign that its answer may have changed. For a wait
that's: a new stop, or one a window comes to show; the session's status record
or job state changing; a session the wait names stopping, starting or ending; a
time in it coming; the wait pointer (`anchor-<id>/ctx/koto/wait/pointer`) or
the log of the koto session koto named last moving; and a person opening the
session when the answer is over a minute old (`openAge`). For a mode it's the
mode file on the newest anchor of the session's family moving, a new anchor, or
a lease of bunki's ending with neither a renewal nor a release. koto's folder
is looked at once a second, as a place of its own beside the harness's folder
and the workspaces, so when it hangs only waits, raisers' included, and modes are
unreadable. No
file in it is opened and it isn't listed, and koto's name for a session is part
of a path only in koto's own form (`waits.Answer.Session`).

- The answers for a stop that's held are kept back and go into one commit with its
  mark, or, past 1.5 seconds, into one after it
  ([core-marks.md](core-marks.md#a-stop-is-shown-whole)). A session the wait names
  counts as stopped from the look that finds it, held or not, so its stop has no wait
  read twice.
- While a new stop is held, and for 3 seconds after it was found (`stopping`), a
  change to its status record or job state is no sign: the harness goes on writing
  both as a turn ends, and koto reads neither. The stop sets off one read of its wait.
  A change that also gives the session another mark is a sign even then.
- A read that a sign finds under way is let go of and run again, and its answer
  never counts, however late it comes. After two in a row the next one stands
  and another follows it, or a log that moves each second would keep a slow koto
  from ever answering.
- A mode turns by the clock without a read: koto's answer carries the leases'
  ends and the time a person last used the session, and `waits.Mode.At` applies
  koto's rule to them, 15 minutes included. A change to that rule in koto has to
  be made there too.
- bunki's own lease is in the mode file, and is renewed every 40 seconds. The
  presence loop therefore takes its leases through `Loop.Leases`, which compares
  koto's answer to a renewal with the mode the loop holds. When only that
  lease's end differs (`waits.Mode.Renews`), the answer takes the held one's
  place and the file as it is then counts as seen, so nothing is read. Anything else
  is left for the next look to find, which is a sign. So is a renewal while a read of
  the mode is under way, and that read is run again.
- While the mode's read is failing the loop may hold no mode, so koto's answer
  is compared with its answer to the lease before (`kotoState.leased`). A renewal
  is no sign then either: it starts no tries over, and one that got no answer
  doesn't. koto's answer isn't taken for the mode; the tries go on until one is
  good. A try already under way as a renewal ends is followed by another read
  (`kotoRun.again`).
- A change something else writes before koto writes a renewal that it answers is
  a sign, whether the mode can be read or not. One written between that and
  koto's end can't be told from the lease, so it can show late: up to the next
  renewal's answer, about 40 seconds, while the person is there, and up to the
  lease's end, about two minutes, once they've left. The same goes for a change
  around a renewal koto gives no answer to while the mode can't be read.
- Going away only stops the renewals, so a lease mostly just ends. The mode is
  then read once (`stop.lapsed`), which shows such a change. The loop keeps the
  end koto gave for each workspace's lease on a session (`kotoState.ends`), and a
  read that began after an end has covered it. An answer that shows a later end,
  from a renewal koto wrote but didn't answer, moves the end. A release koto
  answered drops it. With no window on the session the read waits for one, and
  when it fails it's tried again like any other.
- Two of niwa's entries can name one session. A renewal is settled for each.
- A failed read says `unreadable` at once and is tried again 5, 10, 30 and 60
  seconds after each failure in a row, then every 5 minutes until it succeeds
  (`retries`). A sign starts it over from 5 seconds. Opening the session doesn't:
  it only puts a read that's due already before the others, or a page that connects
  again and again would have koto tried each time. `POST /api/refresh`, which the
  page doesn't call, does start it over (`reading.refresh`), and no second read runs beside one under way. What another
  read does changes none of that: a good answer may be from before koto broke, so
  it can't tell that koto is back. One lasting failure costs four reads in about
  two minutes, then 12 an hour. `koto_failures_test.go` counts that.
- An `update_koto` answer isn't a failure. While it holds, no wait is asked and
  no failed mode is tried again, until the program on the search path is another
  file. It's shown for a wait that failed before it too. The program is looked at
  while any read is failing as well, a raiser's wait included (`wantsProgram`), and
  another file there has the failed ones tried again: a koto that gained the waits
  may still lack the mode read, and the one after it have that.
- A look at the harness's folder that fails marks every session Can't tell. That says
  nothing of a stop, so its answers stay. They go when a look says the session works
  again, or it leaves niwa's list. The wait of a listed session that raised a need
  stays too. No read of it starts meanwhile: what a sign asks for is run once a look
  says how the session is.
- The loop takes its slots from the routes' own (`WaitSlots`, `ModeSlots`) and
  never waits for one: what finds none free stays owed. Reads that only fill in
  what a window newly shows, and retries, take two wait slots and one mode slot
  at most (`maxFilling`), so a round of retries leaves slots for the routes and
  for a new stop. What a session is owed as a person opens it goes before both.
  Retries come last, in the order they fell due, so each gets its turn however
  many there are. The first wait of a new stop, and all a held one still waits for,
  goes before every other read (`urgent` in `stops.go`). The rest goes newest stop
  first, but any read that has waited 10 seconds (`turnAfter`) goes before all but
  those, the longest wait first, and one let go of for a sign goes on waiting from
  when it first did. Otherwise a few sessions whose logs move every second would keep
  a slow koto to themselves.
  A read given up on keeps its slot until koto is gone. A mode's read keeps it until
  the transcript is read for the newest prompt as well.
- What a window showed is kept 30 seconds after it left (`lingers`), so a reload
  asks nothing. Meanwhile signs are noted and no read is run.

`core/internal/watch/koto_test.go` covers these on a clock the test moves, with failed
reads, renewals, the ends of leases and the turns reads take in the `koto_failures`,
`koto_renewals`, `koto_lapses` and `koto_turns` test files beside it, and
`core/internal/api/koto_slots_test.go` counts the reads that run at once, on a
stand-in for koto, with the loop and the routes both asking.

## Needs, raisers and steps in the watch loop

For the workspaces a window shows, the loop also reads the needs of each session
tree (`core/internal/watch/needs.go`) and the waits of the sessions that raised
them (`raisers.go`), and for the sessions a window has open their workflow steps
(`steps.go`). They're the store's `needs/<top>`, `raiser/<top>/<name>` and
`steps/<id>`. With no feed none of it is started by the clock, but for what an ended
feed leaves behind (below), and the page opens none yet.

Which tree a session is in, and which tree owns a need that two list, is worked
out by `core/internal/lineage`'s `Trees` and `Owners`, by the page's rules. The
cases in `testdata/lineage/tops.json` run in a Go test and in
`ui/test/tops.test.ts`, so the two can't drift apart. A workspace has no trees
before niwa's word on who started whom there was read, or couldn't be, and before
a look at the records has covered every session listed in it, or a session that's
gone could pass for a top. Once that look is late, after 10 seconds, its trees are
told without it.

Needs and steps go through the routes' own `sharedReads` (`ask`), so a tree or a
folder has one koto run at a time, whoever asks. Reads are numbered as they start.
The loop takes only an answer with a higher number than the one it has, and its
own newer answer takes the place of a kept one no request has had, so neither the
entry nor a request goes back to an older answer. What the loop is told of still
counts as given to no request. The loop asks for two trees at most at a time, and
a request's place in line is kept beside those, so it has its turn however many
trees there are.

- A cycle lasts 5 to 7 seconds, four times as long as its reads ran within that,
  as the page's does (`ui/src/needsPoll.ts`), and reads each shown tree once.
  Many windows on one workspace share it. The loop only ends a cycle on a tick, so
  one that would run past 7 seconds by the next tick ends now, up to one tick, 0.25
  seconds, early. Ending late instead would break the 10 seconds below for a read
  of just under 3. The page's longest cycle is a timer of 7 seconds, so with reads
  that make every cycle the longest the loop has about 2% more of them than the
  page. That's an estimate, not a count.
- A need koto lists is in the entry within 10 seconds while koto answers a read in
  under 3, on the terms of R12 in `docs/prds/PRD-window-needs.md`, and with fast
  reads for 20 trees and 1,000 sessions too (R19). After a read of 3 seconds or
  more koto rests 8 seconds before it reads that tree again, so a need raised
  meanwhile waits for the read under way, the rest and the next read.
- A session that stops brings the next read of its tree forward, as its mark shows and
  not while the stop is held, to the front of
  the queue, and adds none: `needTree.credit` holds a tree to one read more than
  it had cycles, and the cycle after a read that came early goes without. When
  reads take so long that every cycle is the longest, 7 seconds, no cycle goes
  without, or a tree would be unread for longer than that. The extra read isn't
  made up for then, and the next stop waits for the cycle, under 7 seconds. A
  read that began before the stop doesn't answer it: another follows. The 8
  seconds' rest after a slow read goes before all of this.
- The shared reads keep the rest, by a clock nobody sets, and tell the loop how
  much of it is left (`Read.Rest`). A loop that asks too early, because the time of
  day was set or the machine slept, is told the same answer again with what's left,
  and asks no more until then. The rest stands still while a machine sleeps, so
  what was left of it as it fell asleep still has to pass once it's awake.
- The entry of a tree whose first read hasn't ended says `reading`, and one that
  can't be read `unreadable`: neither has needs, and neither counts as none. When
  a tree gets another top, the old top's entry goes in the commit that brings the
  new one's, which says `reading`.
- When a session of another tree joins a tree that's there already, as when niwa's
  word on who started it comes after both were read, that tree says `reading` too.
  The commit is the one that drops the other's entry. It stays so until a read that
  began since has answered (`needTree.joined`), and that read comes first in line,
  as after a stop.
- Such a tree takes over the needs of the entry that goes (`needTree.taken`), with
  the time each was raised, and their raisers' waits go on being read. They stand
  beside its own through a failed or a partial answer, and the first whole answer
  that began since the join decides alone. That they come is no change that has a
  wait read again, but one that then goes or says something else is. A tree koto
  isn't run for takes none over, since no answer would ever end them. A session that
  moves between two trees that both stand takes nothing along: its need stays with
  the first until that's read again.
- Whether a read began since a stop or a join goes by two clocks: the time of day it
  began at, and how long ago that is by a clock nobody sets (`Read.Ago`). Both have
  to say so, as a clock that's set in between can make either look later than it
  was. When they differ, the read counts as one from before, and another follows.
  That holds for a clock set once during a read. Set twice in the same read, with a
  stop or a join in it too, it can still have an older read pass for a newer one, or
  keep the tree on `reading` for as long as it was set by.
- When a top goes from the list in the same moment as a session comes that no look
  has covered yet, the trees below can't be placed anew. Then there's no entry for
  them until a look has: for about a second, or 10 while the harness's folder
  hangs. A missing entry draws as one that's being read, never as no needs.
- A read that failed keeps the needs of the last good one, with `read_failed`.
  One koto left part of the tree out of keeps those of the last whole one, with
  `unread`, but for the ones it names in `elsewhere` or `settled` (`needs.Moved`).
  One that was in either and that it names as the person's is a need again.
  `slow` is set when the answer is over 20 seconds old and the next is
  over 3 seconds late. There are no tries between cycles.
- The entry holds when a need was raised, not its age: the read's end less koto's
  age, worked out as the need is first seen, so an answer in which only ages moved
  changes nothing.
- Each need in the entry has its content beside it, by the rules under "What an ask
  says". One that couldn't be read says `unreadable` there, and the question stands.
  A content is no part of the needs answer, so a change in it has no wait read again.
- When an answer changes the needs a tree shows, ages aside, the wait of each
  stopped session in the tree is read once more, and that of each raiser a changed
  need names. Needs taken over count like the tree's own. A tree's first good answer
  is no change, since each stop has a first read of its own, unless the tree took
  needs over: then it's compared with those. One after failures is compared with the
  needs that stayed, so what changed meanwhile counts.
- A raiser is read by koto's name for it, by the rule the page has (`byName`, and
  `raiserSource` in `ui/src/waits.ts`): not when it's listed and Not running,
  Can't tell or Session gone, nor when it's stopped in the same tree and its own
  wait is of that very koto session. While its stop is held the rule goes by what its
  entry still says ([A stop is shown whole](core-marks.md#a-stop-is-shown-whole)). One
  that was read already keeps its answer while it's Can't tell. It's read again when its koto log moves, when a need
  that names it changes, and when a session its answer names stops, starts or ends
  or a time in it comes. It fails and is tried again as a stop is, and takes only
  the slots that reads which fill in may take, after the stops. A koto too old to
  read a wait by name is said in that raiser's entry alone. The name koto is run
  with stays in the loop (`TestNoEntryHoldsAKotoName`).
- Steps are read as the session is opened and every 5 seconds from the start of
  the last read. A failed one says `unreadable` until the next. The look at the
  folder is apart from the loop, and one that hangs for 10 seconds is
  `unreadable`; no other is sent for that session until it's back. With both slots
  taken the read waits for the next tick.
- As the last window leaves, needs reads still in line are taken back and nothing
  more is read, but for two things. The steps of what an ended feed had open are read
  for the 15 seconds in which it still counts as open (`endedFor`). And the contents
  of asks an answer has listed already are read: those in line and a second look still
  owed. A needs read that runs by then goes on to its end, and the asks it's the first
  to list have their contents read too, as do those whose content couldn't be read 5
  minutes before or earlier. The entries go 30 seconds later, as the waits' do.
- A new feed that finds those entries has nothing read by coming: the needs wait for
  the next cycle (`passNeeds`) and the steps for their next turn (`passSteps`). A
  session of the tree that stopped in between still brings a read of its needs. A
  window that comes back in the same feed has them read at once.
- `POST /api/refresh` tries a raiser's failed wait again, in the window's workspace. Needs and
  steps come by their cycle whatever happened, so it doesn't touch them.

A slow needs read holds up no tick, no wait, no mode and no steps, and one alone no
other tree. Two at once have both of the needs reads' slots, for up to 30 seconds,
and the other trees' needs wait for one of them to end. The end of bunki-core waits
for the loop to be told of the reads it cancels, and of a content just read. Being
told takes the loop's lock, so nothing may call `sharedReads.stop` or
`needContents.stop` while holding that (`TestStopEndsTheLoopsRead`,
`TestStopWaitsForTheLoopToBeToldOfAContent`).

## The documents' schemas

The task list,
conversation, lineage, steps, needs, answer, wait and mode documents' schemas, `schema/bunki.task-list.v1.json`,
`schema/bunki.conversation.v1.json`, `schema/bunki.lineage.v1.json`,
`schema/bunki.steps.v1.json`, `schema/bunki.needs.v1.json`,
`schema/bunki.need-answer.v1.json`, `schema/bunki.need-answered.v1.json`,
`schema/bunki.wait.v1.json` and `schema/bunki.mode.v1.json`, and the feed's lines',
`schema/bunki.feed.v1.json`, are
generated from the Go types by
`core/tools/schemagen`; rerun it after changing them. The feed's comes from the
store's types, with what they can't say (each kind of line, each kind of key) in
`core/tools/schemagen/feed.go`.
