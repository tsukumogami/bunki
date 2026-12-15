---
schema: prd/v1
status: Done
problem: |
  To start a task on repositories they haven't set up yet, a person has to
  leave bunki's page for a terminal, run niwa's workspace command with a
  name, a folder and one flag per repository, read its output to find the
  clone that failed, and retry it by hand. The slowest and most failure-prone
  step of getting a task going happens where the page can't see it, and a
  make cut off by closing the app leaves nothing that says what state the
  workspace is in.
goals: |
  A person makes a workspace from the page: they name it, list its
  repositories, see the folder it will be made in, watch each repository get
  cloned, retry one that failed without redoing the others, and land in the
  new-task box with the new workspace chosen. A make the app didn't see
  finish is never shown as ready.
absorbed:
  - docs/briefs/BRIEF-bunki-make-workspace.md
---

# PRD: bunki make a workspace

## Status

Done

Absorbed [BRIEF-bunki-make-workspace](docs/briefs/BRIEF-bunki-make-workspace.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists so the path from "I want to work on these repositories" to
a running task stays in bunki's page. The brief framed the gap as a detour:
the page can start a task in a workspace the person already has, but making
one means a terminal, niwa's flags, reading which clone failed and retrying it
by hand. It named two quieter gaps inside that: the person doesn't see where
the files go, and a make cut off by closing the app leaves nothing that says
what state it's in. The Problem Statement below states all of this, with the
measured behaviour of a cut-off make.

The outcome it set: the person names the workspace and lists its
repositories, sees the folder before anything happens, watches each
repository go from waiting to cloning to cloned, retries a failed one while
the cloned ones are left alone, and lands in the new-task box with the
workspace chosen, whether everything cloned or they went on without a
repository. Reopening after a cut-off make says the workspace isn't finished
rather than showing it ready. Goals carries this outcome.

It drew five scenarios (a first workspace, a repository not yet reachable,
going on without one, the app closing mid-make, and niwa refusing), which the
User Stories carry one for one, and a boundary that ends where the
start-and-talk feature's new-task box begins and leaves cleanup, setup
scripts, notifications and niwa's own fixes out. Requirements and Out of
Scope carry that boundary.

## Problem Statement

bunki's page is getting the ability to start a task in a workspace the
person already has (the start-and-talk feature, scoped in
tsukumogami/bunki#11). Every task runs in a niwa workspace, though, and the
page has no way to make one. A person who wants to work on a set of
repositories bunki doesn't know about yet has to go to a terminal, run
`niwa workspace make` with a name, a folder and a `--repo` flag per
repository, and wait.

Cloning several repositories takes from seconds to many minutes. In a
terminal the person sees niwa's short progress lines and, at the end, a list
of the repositories that didn't clone. When one fails, because they lack
access or the network dropped, they have to work out which one, fix the
cause, and run a separate retry command naming the instance and the
repository. Then they go back to the page, find the new workspace, and start
their task. So the path from "I want to work on these repositories" to a
running task breaks at its first step, at the part that is slowest and most
likely to fail.

Two quieter gaps sit inside this. niwa has no default place for workspaces,
so the person decides, or doesn't see, where on the machine the files go.
And a make that is ended partway leaves a workspace niwa lists as healthy:
measured with niwa v0.49.0, a make killed at any point after it starts
cloning leaves a registered workspace with no instance record, which niwa's
retry then refuses for every repository. Nothing tells the person that later.

## Goals

- A person who wants to work on repositories they haven't set up never opens
  a terminal to do it.
- Before anything is made, they see the folder it will be made in and can
  change it.
- While it's made, they see each repository's state as niwa reports it, and a
  failure says why in words they can act on.
- They retry one failed repository from the same place, and the ones already
  cloned are left alone.
- They end in the new-task box with the new workspace chosen, whether every
  repository cloned or they chose to go on without some.
- A make the app didn't see finish is never shown as ready, and the page says
  what can and can't be done about it.

## User Stories

- **A first workspace for new work.** As a person who wants an agent to work
  across three repositories I've never set up on this machine, I want to
  make the workspace from the new-task box, see where it will go, watch the
  three clone, and land back in the box with it chosen, so that my next
  sentence starts the task there.
- **A repository I can't reach yet.** As a person who listed a repository I
  don't have access to, I want to see that one fail with a sentence saying
  it couldn't be reached and niwa's own explanation, and, once I have
  access, retry just that one and watch it clone, so that I don't wait on
  the other repositories cloning again.
- **Going on without one repository.** As a person whose repository host is
  down for the afternoon, I want to stop retrying and go to the new-task box
  with the workspace chosen, with the page still showing which repository
  isn't cloned and offering its retry, so that I'm not stuck on the make and
  I know what's missing.
- **The app closes mid-make.** As a person who closed the app, or whose
  machine slept and ended it, while repositories were cloning, I want the
  page to show that workspace as not finished when I open it again, and
  either offer the retry of what's missing or tell me plainly that niwa can't
  continue it, so that I never start work in a workspace I think is ready but
  isn't.
- **niwa refuses.** As a person who typed a name that's already registered or
  picked a folder that isn't empty, I want bunki's sentence for that refusal
  with niwa's explanation, and what I typed still there to fix, so that I
  correct it and try again without retyping.

## Requirements

These requirements build the workspace-making contract that the
start-and-talk PRD (tsukumogami/bunki#11) wrote as its R34 to R40 and left
unbuilt. Each of those is carried here and made specific enough to test; the
mapping is in Decisions and Trade-offs. Where this PRD says "the
start-and-talk feature", it means what that PRD and its design put in place:
the new-task box and its workspace choice, the way the page shows niwa's
refusals (its R25), the credential and origin check that let only the
person's page act (its R30), the one place bunki reads its files directory
and tool search path from (its R27 and R28), and the one place bunki runs
niwa from.

The words this PRD uses for a repository's state on the page, and what sets
each:

| State | Set by |
|---|---|
| waiting | listed in niwa's `repos` progress line, with no later line about it |
| cloning | niwa's `repo-started` line for it |
| cloned | niwa's `repo-finished` line with outcome `cloned`, or a result line listing it as `cloned` |
| failed | niwa's `repo-finished` line with outcome `failed`, or a result line listing it as `failed` |
| not tried | a retry's result line listing it as `not-tried` |
| unknown | it was waiting or cloning when bunki ended, or when niwa ended without a result line |

A workspace is **finished** when niwa has reported every one of its
repositories cloned, and **not finished** otherwise. "Its repositories" are
the repository lines the person gave, by the names niwa reports for them.

### Functional

**Asking for a workspace**

- **R1.** The new-task box offers "Make a workspace". Choosing it shows a
  form asking for a workspace name, one or more repositories, and the folder.
  Each repository is one line, written the way niwa's `--repo` accepts one:
  an address, or the `name=...,group=...,url=...` form. bunki passes each
  line to niwa as written; whether an address is valid is niwa's call (R7).
- **R2.** The form shows the folder the workspace will be made in before
  anything is made, and the person can change it. By default the folder is
  `<parent>/<name>`. `<parent>` is the parent directory shared by the most
  rows in `niwa workspace list --json` whose state is `ok`; when two parents
  tie, the first in byte order wins. When niwa lists no `ok` row, or the
  listing fails or can't be read, `<parent>` is the person's home directory.
  Until the person edits the folder, it follows the name as they type it.
- **R3.** The page refuses to start a make, without running niwa, and shows
  the message below next to the field at fault:
  - name empty: "Give the workspace a name."
  - name breaks niwa's name rule (letters, digits, `.`, `_` and `-`, starting
    with a letter or digit, and not `.git` or `.niwa`): "Use letters, digits,
    '.', '_' and '-', starting with a letter or digit."
  - no repository lines, or more than 20: "List between 1 and 20
    repositories."
  - a repository line empty, starting with `-`, or holding a control
    character: "This repository line can't be used." next to that line
  - folder not an absolute path: "Give the full path of the folder."
  - the folder's parent directory doesn't exist: "This folder's parent
    doesn't exist. Create it first or choose another folder."
  bunki creates no directory itself.
- **R4.** The make runs through `niwa workspace make --json`. bunki itself
  creates, changes and removes nothing in the folder's parent directory or
  below it; everything there is niwa's doing. While one make or retry runs,
  starting another is refused with "A workspace is already being made. Wait
  for it to finish." Starting tasks and talking to them keep working
  meanwhile.

**Watching it made**

- **R5.** While the make runs, the page shows each step niwa reports with its
  state (running, done or failed) and, once niwa lists the repositories, each
  repository with its state from the table above. Each change shows within 2
  seconds of niwa printing the line that causes it. The page shows what niwa
  reports and nothing more: with a niwa that reports a repository only after
  its download (tsukumogami/niwa#805, not fixed in v0.49.0), a repository may
  go from waiting to cloned with no cloning between, and that is correct.
- **R6.** A failed repository shows a sentence bunki keeps for niwa's clone
  reason, and the `detail` niwa gives for that repository, when it gives
  one, as plain text beneath it:
  - `unreachable`: "This repository couldn't be reached. Check the address
    and that your account can read it."
  - `network`: "A network problem stopped this clone. Check your connection
    and retry."
  - `other` and any reason bunki doesn't know: "This repository didn't clone
    (reason: `<word>`)."
- **R7.** When niwa refuses the make, the page shows the refusal the way the
  start-and-talk feature shows refusals: bunki's sentence for the reason word,
  chosen by the word alone, with niwa's `detail` as plain text beneath it,
  next to the form. Each reason word niwa v0.49.0's program-results guide
  lists for `workspace make` has its own sentence: `repos-empty`,
  `name-invalid`, `repo-name-invalid`, `derived-name-invalid`,
  `group-name-invalid`, `repo-name-duplicate`, `derived-name-duplicate`,
  `url-empty`, `url-credentials`, `url-invalid`, `folder-invalid`,
  `folder-not-empty`, `folder-in-workspace`, `folder-in-instance`,
  `name-registered`, `usage` and `failed`. The design writes the sentences.
  Any other word gets "niwa refused this request (reason: `<word>`)." The
  form keeps the name, repositories and folder as typed.
- **R8.** A make that runs longer than 60 minutes, or a retry longer than 30,
  is ended by bunki. When niwa ends without a result or refusal line (it
  exited without one, printed something bunki can't read, or was ended for
  time), the page says "bunki couldn't read niwa's answer. The workspace may
  be partly made." and the workspace is not finished. Repositories niwa had
  reported cloned or failed keep that state; the rest become unknown.

**Retrying one repository**

- **R9.** While no make or retry runs, each repository of a not-finished
  workspace that isn't cloned (failed, not tried or unknown) has a "Retry"
  action. Retrying runs `niwa workspace retry --json` for that repository
  alone, naming the instance by the workspace name (niwa names a new
  workspace's first instance after the workspace), from the workspace's
  folder. It shows the same per-repository progress as the make (R5, R6).
  Repositories already cloned aren't cloned again.
- **R10.** When niwa refuses a retry, the page shows it next to that
  repository under R7's rule. Each reason word the guide lists for
  `workspace retry` has its own sentence: `instance-unknown`,
  `instance-locked`, `repo-unknown`, `repo-cloned`, `repo-path-occupied`,
  `url-invalid`, `url-credentials`, `repo-name-invalid`,
  `group-name-invalid`, `workspace-unknown`, `not-in-workspace`, `usage` and
  `failed`. Three get more than a sentence:
  - `repo-cloned`: the page shows the repository as cloned, since niwa says
    it is, and it counts as cloned toward the workspace being finished.
  - `repo-path-occupied`: "A leftover copy of this repository is in the
    workspace's folder, so niwa won't clone over it. Remove that folder and
    retry."
  - `instance-unknown`: "niwa didn't record this workspace before it was cut
    off, so it can't be retried from here." The page names the workspace's
    folder, says it has to be removed with niwa before a workspace can be
    made there again, and offers no further Retry for that workspace. bunki
    keeps this in its record, so it holds after a restart.

**Finishing**

- **R11.** When the workspace becomes finished, whether by the make or by a
  retry, the page returns to the new-task box with the new workspace chosen.
- **R12.** While a workspace is not finished and no make or retry runs, its
  view (R14) offers "Go on without them". Choosing it returns to the new-task
  box with the workspace chosen. While a make or retry runs, the action isn't
  there.

**A workspace that isn't finished**

- **R13.** bunki keeps a record of each make in its own files directory from
  the moment it starts niwa until the workspace is finished. The record holds
  the workspace name, the folder, the repository lines as given, each
  repository's name and last state, and whether a make or retry is running.
  A record bunki finds at start saying something was running means bunki
  ended mid-run; bunki marks those repositories that were waiting or cloning
  as unknown and never retries on its own. When niwa refuses the make, nothing
  was made (niwa takes back what a refused make did), and bunki deletes the
  record at once. When bunki ended before niwa listed the repositories, the
  record has no repository names: the view lists the repository lines as
  given, each unknown, offers no Retry, and says "bunki ended before niwa
  listed the repositories, so they can't be retried from here.", naming the
  folder as R10 does for `instance-unknown`. A repository line goes to disk
  only once niwa has printed its first progress line (by then niwa has turned
  away any line holding a credential), so when bunki ended before niwa printed
  anything, the record has no lines either: the view shows the name and folder
  with the same sentence and no repository list.
- **R14.** While bunki holds its record of a workspace, that workspace is
  never shown as ready. In the new-task
  box's workspace choice it is listed, can be chosen, and carries "Not
  finished"; when it's chosen, a note beside the choice names the
  repositories not cloned, says "A task can't start here until these clone.",
  and offers their Retry (R9). Its own view, reached from that note or from
  the make in progress, names the workspace and its folder and lists each
  repository with its state.
- **R15.** Closing only the page doesn't stop a make: niwa keeps running
  under bunki, and reopening the page shows the make's progress as it stands
  and carries on updating it. When bunki ends, niwa ends with it, and the
  next start shows the workspace as not finished (R13).
- **R16.** Once the workspace is finished, bunki deletes its record, and the
  workspace shows like any other.
- **R17.** On a not-finished workspace with nothing running, the person can
  dismiss bunki's record. The page first asks them to confirm with
  "Forget bunki's record of this workspace? It will then show like any other
  workspace niwa lists, and nothing niwa made is changed or removed." and
  removes the record only when they do. After that the workspace shows as
  niwa lists it, with no "Not finished" mark. Dismissing while a make or
  retry runs is refused.
- **R18.** When bunki can't write its record (for example, its files
  directory isn't writable), the make isn't started and the page says "bunki
  can't keep a record of this make, so it won't start it." A record bunki
  can't read shows as a not-finished workspace named by the record's file,
  with "bunki couldn't read its record of this workspace." and the dismiss
  action only.

### Non-functional

- **R19. What bunki runs and writes.** bunki runs `niwa` with only these
  commands: `sessions --json` (with or without a target), `workspace list
  --json`, `dispatch` and `retask` (the start-and-talk feature's), and
  `workspace make --json` and `workspace retry --json` (this feature's), the
  last two only when the person asks. The start-and-talk feature's other
  rules on changes stay as they are. The only files bunki writes are in its
  own files directory, now including the records of R13, with one
  exception: when the make form's trust box is ticked and niwa answers that
  the workspace is made, bunki appends `[claude] trust_instances = true` to
  that workspace's `.niwa/workspace.toml`, the file niwa just wrote, unless
  it already has a `[claude]` setting. niwa then marks each folder it makes
  for a task there as trusted in Claude Code, which refuses to start a task
  in a folder it doesn't trust; no niwa command sets the key. The box says
  what trusting means before the make runs, and the page says afterwards
  what bunki did. The build enforces this the way it enforces the
  start-and-talk feature's rule, with each guard self-tested, and allows
  the one package that makes this write an `os.Root` at the made folder
  and nothing else.
- **R20. Only the person's page can make.** A request that starts a make or a
  retry, or dismisses a record, is refused unless it carries the credential
  and passes the origin check the start-and-talk feature applies to starting
  a task.
- **R21. niwa's contract only.** Everything bunki learns about a make or
  retry it reads from niwa's JSON Lines output: it branches on each line's
  schema and event name and on reason words, ignores events and fields it
  doesn't know, and never matches on niwa's human-readable text.
- **R22. One mechanism each.** The make uses four pieces of the
  start-and-talk feature and adds no second mechanism for any of them: (a)
  its credential and origin check; (b) its single place for the app's files
  directory and the tool search path; (c) its single place for running niwa;
  (d) its new-task box, with its workspace choice and refusal display.
- **R23. Platforms.** Everything above works on macOS and on Ubuntu 24.04,
  with niwa v0.49.0 or later. The automated tests pass on both, and feed both
  v0.49.0's order of progress lines and the order with tsukumogami/niwa#805
  fixed. The walks are done on Linux with niwa v0.49.0.

## Acceptance Criteria

"Fake niwa" below is a test program placed first on the search path that
prints recorded niwa JSON Lines documents, with chosen delays between lines,
exits with a chosen code, and records each call's arguments and working
directory. The walks marked **(walk)** are done by a person on Linux with
niwa v0.49.0 installed and the start-and-talk feature working; they depend
on tsukumogami/bunki#10 being fixed, and until it is they can't be done. The
first three together walk the whole outcome: making a workspace with one
repository failing, retrying that one alone, and starting a task in the
result. "A
repository the walker can't read" is a private repository on a host the
walker's account has no access to yet.

**Walks**

- [ ] **(walk)** From the new-task box, make a workspace from a name and three
      repositories, one of which the walker can't read. The folder is shown
      before making. Each repository's state changes on the page while niwa
      runs, without reloading, and the unreadable one ends as failed with
      "This repository couldn't be reached. Check the address and that your
      account can read it." and niwa's detail beneath. (R1, R2, R5, R6)
- [ ] **(walk)** Grant the walker access to that repository, retry it from the
      page, and see it cloned. During the retry only that repository's state
      changes, and the other two repositories' `.git` directories keep the
      inode numbers they had before the retry. (R9)
- [ ] **(walk)** The page returns to the new-task box with the new workspace
      chosen and no "Not finished" mark; start a task, and the task's row in
      the list names the new workspace and its first conversation items
      appear. (R11, R16)
- [ ] **(walk)** Start a make of three repositories and quit the app while the
      clone step shows running. Start it again: the workspace is listed in
      the workspace choice with "Not finished", and its view shows its folder
      and each repository's state. Retry a repository: the page shows the
      `instance-unknown` sentence, names the folder, and offers no further
      Retry. (R13, R14, R10)
- [ ] **(walk)** Make a workspace with a name already registered to another
      folder: no repository is cloned, the page shows the sentence for
      `name-registered` with niwa's detail, and the form keeps the name,
      repositories and folder. Do the same with a folder that holds a file
      and see the sentence for `folder-not-empty`. (R7)

**Automated: asking**

- [ ] With fake niwa listing `ok` rows at `/a/x`, `/a/y` and `/b/z`, the default
      folder for name `w` is `/a/w`. With one `ok` row under each of `/b` and
      `/a`, it is `/a/w`. With rows whose state isn't `ok` only, no rows, a
      listing that exits non-zero, or one that isn't JSON, it is `<home>/w`.
      Typing a new name changes the folder until the folder is edited, and
      not after. (R2)
- [ ] Each condition in R3 gives its message next to its field and fake niwa
      records no call; 20 repository lines are accepted and 21 are refused.
      (R3)
- [ ] Fake niwa records a make's arguments as `workspace make --json`, one
      `--repo` per repository line in order and byte-for-byte as typed (an
      address line and a `name=...,group=...,url=...` line both), then the
      name and the folder, and nothing else. (R1, R4)
- [ ] With fake niwa printing a make stream and exiting, the folder's parent
      directory holds the same entries, with the same modification times, as
      before the make. (R4)
- [ ] A second make or retry sent while fake niwa still runs the first is
      refused with R4's sentence, and fake niwa records one call. (R4)

**Automated: watching**

- [ ] With fake niwa printing a recorded make stream with 3-second gaps, each
      step and repository state appears on the page within 2 seconds of its
      line, in both v0.49.0's line order and the niwa#805-fixed order. A
      repository with no `repo-started` line before its `repo-finished` goes
      from waiting to cloned. (R5, R23)
- [ ] For each clone reason (`unreachable`, `network`, `other`, and an unknown
      word) the failed repository shows R6's sentence and its `detail` as
      text; a `detail` holding HTML shows as literal text, and a failed
      repository with no `detail` shows the sentence alone. (R6)
- [ ] For each reason word R7 lists, fake niwa's refusal gives a sentence
      that no other word in the list gives, followed by the `detail`, and the
      form keeps its contents; an unknown word gives the fallback sentence.
      (R7)
- [ ] Fake niwa that exits with no last line, whose last line is a progress
      line, that prints a line that isn't JSON, or that is still running when
      the time limit passes (the test shortens it), gives R8's sentence and a
      not-finished workspace; the time-limited one has been ended. (R8)

**Automated: retrying**

- [ ] Retrying a failed repository sends fake niwa `workspace retry --json`
      with the workspace name as the instance and that repository's name,
      with the workspace's folder as the working directory; only that
      repository's state changes on the page. (R9)
- [ ] Retry is offered for failed, not-tried and unknown repositories, not for
      cloned ones, and not while a make or retry runs. (R9)
- [ ] For each reason word R10 lists, fake niwa's retry refusal gives its own
      sentence next to that repository; `repo-cloned` marks it cloned,
      `repo-path-occupied` gives R10's sentence, and `instance-unknown` gives
      R10's sentence and the folder and removes every Retry for that
      workspace. (R10)

**Automated: finishing and not finished**

- [ ] A make whose result lists every repository cloned returns to the
      new-task box with that workspace chosen and no "Not finished" mark, and
      the record file is gone. (R11, R16)
- [ ] A result with one failed repository offers "Go on without them";
      choosing it shows the box with the workspace chosen, marked "Not
      finished", with R14's note naming that repository and a Retry, and the
      record file still there. A start sent there that fake niwa's dispatch
      refuses shows the start-and-talk feature's refusal display. While fake
      niwa still runs, "Go on without them" isn't shown. (R12, R14)
- [ ] A retry whose result lists the last missing repository cloned, or a
      `repo-cloned` refusal for it, returns to the new-task box with the
      workspace chosen and no "Not finished" mark. (R10, R11)
- [ ] A make refused by fake niwa leaves no record file. With bunki stopped
      after fake niwa's first progress line but before its `repos` line and
      started again, the view lists the repository lines as given, each
      unknown, with no Retry and R13's sentence. With bunki stopped before
      fake niwa prints any line and started again, the view shows the name
      and folder, no repository list, no Retry and R13's sentence. (R13)
- [ ] While fake niwa's make runs, a task start and a message sent through
      the start-and-talk feature still reach fake niwa's `dispatch` and
      `retask`. (R4)
- [ ] With the page closed while fake niwa is mid-stream and opened again,
      the page shows the states niwa has printed so far and keeps updating;
      fake niwa wasn't ended. (R15)
- [ ] With bunki stopped while fake niwa is mid-stream and started again,
      fake niwa was ended, the workspace shows "Not finished" in the choice,
      repositories that were waiting or cloning show unknown, each not-cloned
      one has a Retry, and no niwa make or retry call is made until the
      person retries. (R13, R14, R15)
- [ ] A record's file holds the fields R13 lists; after a retry result that
      lists every repository cloned, the file is gone. (R13, R16)
- [ ] Dismiss shows R17's confirmation; cancelling keeps the record, and
      confirming removes only that record file, with the workspace folder's
      entries unchanged, and the workspace then shows with no "Not finished"
      mark. Dismiss sent while fake niwa runs is refused. (R17)
- [ ] With bunki's files directory made read-only, a make is refused with
      R18's sentence and fake niwa records no call. A record file holding
      bytes that aren't a record shows R18's sentence with only the dismiss
      action. (R18)

**Automated: rules**

- [ ] The build's guards fail on a planted change that runs a niwa command
      not in R19's list, or writes outside bunki's files directory, and pass
      without it. (R19)
- [ ] A make, retry or dismiss request without the credential, with a wrong
      one, or with another `Origin` header is refused, and fake niwa records
      no call. (R20)
- [ ] A make stream with an extra event name and extra fields on every line
      shows the same page as the stream without them. (R21)
- [ ] The build's guard configuration names the same packages as allowed to
      start programs and to write files as before this feature, and the
      design names, for each of the four pieces R22 lists, the start-and-talk
      piece the make uses. (R22)
- [ ] The automated tests above pass on macOS and on Ubuntu 24.04 runners.
      (R23)

## Out of Scope

- **Starting a task and talking to it.** That's the start-and-talk feature
  (tsukumogami/bunki#11); this feature ends where its new-task box begins.
- **Opening an existing folder or repository as a workspace, adding a
  repository to an existing workspace, or changing a workspace's
  configuration.** These are different commands with different failure
  modes; the evidence for this feature is a new workspace.
- **Removing or destroying a workspace, including one left half made.** The
  page says what state it's in and which folder; cleaning it up stays a niwa
  command the person runs. Destroying files from the page would break the
  rule that bunki changes only what it's asked to and writes only its own
  directory.
- **Running a repository's setup scripts.** niwa's make turns them off, and
  this feature doesn't turn them back on.
- **Per-repository options beyond niwa's repository syntax**, such as
  branches. One line carries what niwa's `--repo` accepts.
- **Desktop notifications** when a make finishes. The page is the only
  signal.
- **Fixing niwa's progress stream** so a repository is reported while its
  download runs (tsukumogami/niwa#805). This feature is written for the fixed
  behaviour and works, with coarser progress, on niwa v0.49.0.
- **Packaging, the permission card and the workflow step line**, which are
  separate features.
- **Anything that needs an unreleased niwa, koto, shirabe or harness.**

## Known Limitations

- **A make cut off in v0.49.0 can't be continued from the page.** niwa writes
  the instance's record only at the end of a make, and has no signal
  handling, so a make ended partway leaves a registered workspace whose every
  retry niwa refuses with `instance-unknown`, even when the clones finished on
  disk. The page says so and names the folder (R10, R14); the person cleans up
  with niwa. Measured on niwa v0.49.0.
- **A name used by a removed workspace may stay taken.** After a half-made
  workspace is removed, niwa can keep its name registered, and a new make with
  that name is refused with `name-registered`. The person picks another name.
  Measured on niwa v0.49.0.
- **Clones can outlive bunki.** When bunki ends, niwa ends with it, but the
  git clones niwa started run in their own processes and can finish after.
  The page only reports what niwa reported before it ended.
- **A workspace with a repository not cloned can't take a task.** niwa makes
  a new instance for each task by cloning every repository; one that can't
  clone stops the start. R14's note tells the person, and the start-and-talk
  feature shows niwa's answer if they try.
- **niwa's healthy listing isn't proof of a full clone.** niwa lists a
  workspace as `ok` from the moment it's registered, and counts repositories
  from its configuration, so bunki relies on its own record (R13), not on the
  listing, to know a make didn't finish.

## Decisions and Trade-offs

- **The start-and-talk PRD's R34 to R40 are this feature's contract, carried
  forward.** R34 is R1 and R4 here, with R19 for the two added commands; R35
  is R5 and R6; R36 is R9 and R10; R37 is R11, R12 and R14; R38 is R7; R39 is R8,
  R13 to R18; R40 is R2 and R3. Nothing in them was dropped. Two were
  sharpened by measurement: R37's "some left failed" now carries a note that a
  task can't start there yet, because niwa's task start needs every
  repository; R39's "offers their retry" now covers niwa refusing that retry,
  because a cut-off make leaves no instance record to retry against.
- **Default folder: next to the person's existing workspaces, else the home
  directory.** niwa has no default place. Alternatives were a fixed
  `~/workspaces` or `~/niwa` (needs a directory bunki would have to create,
  and R19 lets bunki write only its own), the current directory (meaningless
  for a desktop app), and no default (the brief asks for one). The parent
  shared by most healthy workspaces matches where this person already keeps
  them; the home directory always exists.
- **bunki keeps its own record of a make.** Alternatives were reading niwa's
  workspace listing (it shows a cut-off make as healthy) and reading niwa's
  instance files directly (outside niwa's contract, R21). A small record in
  bunki's own files directory is the only way to know, after a restart, that
  a make didn't finish.
- **No automatic retry, no cleanup from the page.** Retrying on reopen would
  run niwa without the person asking (R19); removing a half-made workspace
  would delete files bunki didn't make. Both are left to the person.
- **Form checks before niwa runs.** niwa answers a malformed argument list
  with a usage error and no JSON. Refusing those cases in the page, with a
  message per field, keeps every niwa answer the page shows a JSON one. The
  20-repository cap bounds one make's argument list and progress view; niwa
  itself has no cap.
- **One make or retry at a time.** Two makes would contend for the same
  machine's network and the same niwa registry; one at a time keeps the
  progress view and the record simple, and nothing in the evidence needs two.
- **Time limits of 60 minutes for a make and 30 for a retry.** Clones take
  from seconds to many minutes, and niwa has no limit of its own. A limit is
  needed so a hung niwa doesn't hold the one-at-a-time slot (R4) forever; an
  hour covers a large make on a slow connection, and a retry clones one
  repository.
- **Closing the page isn't closing bunki.** bunki runs niwa, not the page, so
  a closed page leaves the make running and a reopened page picks it up
  (R15). Only bunki ending cuts a make off, and that's the case R13 records.
- **A not-finished workspace can still be chosen.** Hiding it would leave the
  person no way back to its Retry from the new-task box; marking it "Not
  finished" with a note (R14) keeps it reachable without presenting it as
  ready.
