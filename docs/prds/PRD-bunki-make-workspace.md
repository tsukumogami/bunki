---
schema: prd/v1
status: Draft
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
upstream: docs/briefs/BRIEF-bunki-make-workspace.md
---

# PRD: bunki make a workspace

## Status

Draft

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
the new-task box, the way the page shows niwa's refusals, the credential
that lets only the person's page act, the one place bunki reads its files
directory and tool search path from, and the one place bunki runs niwa from.

### Functional

**Asking for a workspace**

- **R1.** The new-task box offers "Make a workspace". Choosing it shows a
  form asking for a workspace name, one or more repositories (one per line,
  each written the way niwa's `--repo` accepts one: an address, or the
  `name=...,group=...,url=...` form), and the folder.
- **R2.** The form shows the folder the workspace will be made in before
  anything is made, and the person can change it. By default the folder is
  `<parent>/<name>`, where `<parent>` is the parent directory shared by the
  most workspaces niwa lists as healthy (state `ok`), ties broken by the
  alphabetically first path, and the person's home directory when niwa lists
  none. Until the person edits the folder, it follows the name as they type
  it.
- **R3.** The page refuses to start a make, without running niwa, and says
  why next to the field at fault, when: the name is empty or doesn't follow
  niwa's name rule (letters, digits, `.`, `_` and `-`, starting with a letter
  or digit, and not `.git` or `.niwa`); there are no repositories or more than
  20; a repository line is empty, starts with `-`, or holds a control
  character; the folder isn't an absolute path; or the folder's parent
  directory doesn't exist. bunki creates no directory itself.
- **R4.** The make runs through `niwa workspace make --json`, and nothing
  else bunki does creates, changes or removes anything in the folder. While
  one make or retry runs, starting another is refused with "A workspace is
  already being made. Wait for it to finish." Starting tasks and talking to
  them keep working meanwhile.

**Watching it made**

- **R5.** While the make runs, the page shows each step niwa reports with its
  state (running, done or failed). Once niwa lists the repositories, it shows
  each repository with its own state: waiting, cloning, cloned or failed.
  Each state change shows within 2 seconds of niwa printing it. The page
  shows what niwa reports and nothing more: with a niwa that reports a
  repository only after its download (tsukumogami/niwa#805, not fixed in
  v0.49.0), a repository may go from waiting to cloned with no cloning
  between, and that is correct.
- **R6.** A failed clone shows a sentence bunki keeps for niwa's clone reason,
  and niwa's explanation, when niwa gives one, as plain text beneath it:
  - `unreachable`: "This repository couldn't be reached. Check the address
    and that your account can read it."
  - `network`: "A network problem stopped this clone. Check your connection
    and retry."
  - `other` and any reason bunki doesn't know: "This repository didn't clone
    (reason: `<word>`)."
- **R7.** When niwa refuses the make, the page shows the refusal the way the
  start-and-talk feature shows refusals (its R25): bunki's sentence for the
  reason word, chosen by the word alone, with niwa's explanation as plain
  text beneath it, next to the form. Every reason word niwa v0.49.0 documents
  for `workspace make` and `workspace retry` refusals has its own sentence;
  the design lists them. Any other word gets "niwa refused this request
  (reason: `<word>`)." The form keeps the name, repositories and folder as
  typed.
- **R8.** When niwa ends without a final result line (it exited without one,
  printed something bunki can't read, or ran past the time limit the design
  sets), the page says "bunki couldn't read niwa's answer. The workspace may
  be partly made." and shows the workspace as not finished (R13).

**Retrying one repository**

- **R9.** Each repository niwa reports as failed, or as not tried, has a
  "Retry" action. Retrying runs `niwa workspace retry --json` for that
  repository alone, from the workspace's folder, and shows the same
  per-repository progress as the make (R5, R6). Repositories already cloned
  aren't cloned again.
- **R10.** When niwa refuses a retry, the page shows it under R7 next to that
  repository. Three refusals have sentences that say what the person can do:
  - `repo-cloned`: the page shows the repository as cloned, since niwa says
    it is.
  - `repo-path-occupied`: "A leftover copy of this repository is in the
    workspace's folder, so niwa won't clone over it. Remove that folder and
    retry."
  - `instance-unknown`: "niwa didn't record this workspace before it was cut
    off, so it can't be retried from here." The page then names the
    workspace's folder and says it has to be removed with niwa before a
    workspace can be made there again.

**Finishing**

- **R11.** When every repository is cloned, the page returns to the new-task
  box with the new workspace chosen.
- **R12.** While at least one repository isn't cloned, the page offers "Go on
  without them". Choosing it returns to the new-task box with the new
  workspace chosen, and next to the choice a note names the repositories not
  cloned, says a task can't start there until they clone, and offers their
  retry. Starting a task there is left to niwa: if it fails, the
  start-and-talk feature's refusal display applies.

**A make the app didn't see finish**

- **R13.** bunki keeps a record of each make and retry it starts, in its own
  files directory, until niwa reports every repository cloned. When bunki or
  the page closes while a make or retry runs, reopening the page shows that
  workspace as not finished, never as ready, everywhere the page names it.
  The not-finished view names the workspace and its folder, lists each
  repository with the last state niwa reported, and offers "Retry" for each
  repository not reported cloned. bunki never retries on its own.
- **R14.** A workspace bunki made is shown as ready only after niwa, in a
  make or retry result line, has reported every one of its repositories
  cloned. Once it has, bunki deletes its record of that make.
- **R15.** The person can dismiss a not-finished workspace's record. Doing so
  removes only bunki's record; it changes nothing niwa made, and the page says
  so before removing it.

### Non-functional

- **R16. What bunki runs and writes.** The start-and-talk feature's rule on
  changes (its R29) holds, with two additions: bunki may run
  `niwa workspace make --json` and `niwa workspace retry --json`, and only
  when the person asks. It writes the records of R13 in its own files
  directory, and nothing else. The build enforces this the way it enforces
  the start-and-talk feature's rule, with each guard self-tested.
- **R17. Only the person's page can make.** A request that starts a make or a
  retry, or dismisses a record, is refused unless it carries the credential
  the start-and-talk feature gives the page (its R30) and comes from the
  page's origin.
- **R18. niwa's contract only.** Everything bunki learns about a make or
  retry it reads from niwa's JSON Lines output: it branches on each line's
  schema and event name and on reason words, ignores events and fields it
  doesn't know, and never matches on niwa's human-readable text.
- **R19. One mechanism each.** The make reuses the start-and-talk feature's
  credential, its single place for the app's files directory and the tool
  search path, its single place for running niwa, and its new-task box,
  workspace choice and refusal display. It adds no second mechanism for any
  of them.
- **R20. Platforms.** Everything above works on macOS and on Ubuntu 24.04,
  with niwa v0.49.0 or later. The automated tests pass on both; the walks are
  done on Linux.

## Acceptance Criteria

"Fake niwa" below is a test program placed first on the search path that
prints recorded niwa JSON Lines documents, with chosen delays between lines,
and exits with a chosen code. The walks marked **(walk)** are done by a
person on Linux with niwa v0.49.0 installed and the start-and-talk feature
working; they depend on tsukumogami/bunki#10 being fixed. The first three are
the checks for this feature's three evidence lines. "A repository the walker
can't read" is a private repository on a host the walker's account has no
access to yet.

**Walks**

- [ ] **(walk)** From the new-task box, make a workspace from a name and three
      repositories, one of which the walker can't read. The folder is shown
      before making. Each repository's state changes on the page while niwa
      runs, without reloading, and the unreadable one ends as failed with
      "This repository couldn't be reached. Check the address and that your
      account can read it." and niwa's explanation beneath. (R1, R2, R5, R6)
- [ ] **(walk)** Grant the walker access to that repository, retry it from the
      page, and see it cloned. The retry's progress shows only that
      repository changing, and the other two repositories' folders keep the
      same inode for their `.git` directory as before the retry. (R9)
- [ ] **(walk)** The page returns to the new-task box with the new workspace
      chosen; start a task, and the task's row in the list names the new
      workspace and its first conversation items appear. (R11)
- [ ] **(walk)** Start a make of three repositories and quit the app while a
      repository shows cloning. Reopen it: the workspace shows as not
      finished, with its folder and each repository's last state, and nowhere
      as ready. Retry a repository: the page shows the `instance-unknown`
      sentence and names the folder. (R13, R10)
- [ ] **(walk)** Make a workspace with a name already registered to another
      folder: no repository is cloned, the page shows the sentence for
      `name-registered` with niwa's explanation, and the form keeps the name,
      repositories and folder. (R7)

**Automated**

- [ ] With fake niwa listing healthy workspaces under `/a/x`, `/a/y` and
      `/b/z`, the form's default folder for name `w` is `/a/w`; with an equal
      count under two parents the alphabetically first wins; with niwa listing
      none, or only rows not `ok`, it is `<home>/w`. Typing a new name changes
      the folder until the folder is edited, and not after. (R2)
- [ ] Each condition R3 names is refused by the page with its own message and
      fake niwa records no call. (R3)
- [ ] Fake niwa records the argument list of a make: `workspace make --json`,
      one `--repo` per repository line in order, the name and the folder, and
      no other argument. (R4, R16)
- [ ] A second make or retry sent while fake niwa is still running the first
      is refused with R4's sentence, and fake niwa records one call. (R4)
- [ ] With fake niwa printing a recorded v0.49.0 make stream (steps, a `repos`
      line, per-repository start and finish lines) with 3-second gaps, each
      step and repository state appears on the page within 2 seconds of its
      line. A stream with no `repo-started` line before a repository's
      `repo-finished` shows that repository go from waiting to cloned. (R5)
- [ ] For each clone reason (`unreachable`, `network`, `other`, and an
      unknown word) the failed repository shows R6's sentence and niwa's
      `detail` as text; a `detail` holding HTML is shown as literal text. (R6)
- [ ] For every refusal reason word niwa v0.49.0 documents for `workspace
      make` and `workspace retry`, a test feeds fake niwa's refusal line and
      checks the design's sentence and the kept form contents; an unknown
      word gets the fallback sentence. (R7, R10)
- [ ] Fake niwa that exits with no last line, with a last line that is a
      progress line, with unparseable output, or that runs past the design's
      time limit, gives R8's sentence and a not-finished workspace. (R8)
- [ ] Retrying a failed repository sends fake niwa `workspace retry --json`
      with the instance and that repository's name, run from the workspace's
      folder; the page shows that repository's progress and leaves the others
      as they were. (R9)
- [ ] `repo-cloned`, `repo-path-occupied` and `instance-unknown` refusals each
      give the page R10's behaviour. (R10)
- [ ] A make whose result reports every repository cloned returns to the
      new-task box with that workspace chosen. A result with one failed
      repository offers "Go on without them", and choosing it shows the box
      with the workspace chosen and R12's note naming that repository. (R11,
      R12)
- [ ] With bunki stopped while fake niwa is mid-stream and started again, the
      page shows the workspace as not finished, with each repository's last
      reported state and a Retry for each one not cloned, and doesn't show it
      as ready in the workspace choice. No niwa call is made until the person
      retries. (R13)
- [ ] After a retry result that reports every repository cloned, the record
      is gone from bunki's files directory and the workspace shows as ready.
      (R14)
- [ ] Dismissing a not-finished record removes only that record file; the
      workspace folder's contents are unchanged. (R15)
- [ ] The build's guards fail when a planted change runs a niwa command not in
      R16's list, or writes outside bunki's files directory, and pass without
      it. (R16)
- [ ] A make, retry or dismiss request without the credential, with a wrong
      one, or from another origin is refused and fake niwa records no call.
      (R17)
- [ ] A make stream with an extra event name and extra fields on every line
      shows the same page as the stream without them. (R18)
- [ ] The design names, for each of the credential, the files directory and
      search path, the running of niwa, and the new-task box, the one piece
      of the start-and-talk feature the make uses, and the code adds no other.
      (R19)
- [ ] The automated tests above pass on macOS and on Ubuntu 24.04 runners.
      (R20)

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
  disk. The page says so and names the folder (R10, R13); the person cleans up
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
  clone stops the start. R12's note tells the person, and the start-and-talk
  feature shows niwa's answer if they try.
- **niwa's healthy listing isn't proof of a full clone.** niwa lists a
  workspace as `ok` from the moment it's registered, and counts repositories
  from its configuration, so bunki relies on its own record (R13), not on the
  listing, to know a make didn't finish.

## Decisions and Trade-offs

- **The start-and-talk PRD's R34 to R40 are this feature's contract, carried
  forward.** R34 is R1 and R4 here, with R16 for the two added commands; R35
  is R5 and R6; R36 is R9 and R10; R37 is R11 and R12; R38 is R7; R39 is R8,
  R13, R14 and R15; R40 is R2 and R3. Nothing in them was dropped. Two were
  sharpened by measurement: R37's "some left failed" now carries a note that a
  task can't start there yet, because niwa's task start needs every
  repository; R39's "offers their retry" now covers niwa refusing that retry,
  because a cut-off make leaves no instance record to retry against.
- **Default folder: next to the person's existing workspaces, else the home
  directory.** niwa has no default place. Alternatives were a fixed
  `~/workspaces` or `~/niwa` (needs a directory bunki would have to create,
  and R16 lets bunki write only its own), the current directory (meaningless
  for a desktop app), and no default (the brief asks for one). The parent
  shared by most healthy workspaces matches where this person already keeps
  them; the home directory always exists.
- **bunki keeps its own record of a make.** Alternatives were reading niwa's
  workspace listing (it shows a cut-off make as healthy) and reading niwa's
  instance files directly (outside niwa's contract, R18). A small record in
  bunki's own files directory is the only way to know, after a restart, that
  a make didn't finish.
- **No automatic retry, no cleanup from the page.** Retrying on reopen would
  run niwa without the person asking (R16); removing a half-made workspace
  would delete files bunki didn't make. Both are left to the person.
- **Form checks before niwa runs.** niwa answers a malformed argument list
  with a usage error and no JSON. Refusing those cases in the page, with a
  message per field, keeps every niwa answer the page shows a JSON one. The
  20-repository cap bounds one make's argument list and progress view; niwa
  itself has no cap.
- **One make or retry at a time.** Two makes would contend for the same
  machine's network and the same niwa registry; one at a time keeps the
  progress view and the record simple, and nothing in the evidence needs two.
