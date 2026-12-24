---
schema: prd/v1
status: In Progress
problem: |
  bunki's window does about fifty things for a person following niwa sessions,
  and no one place says what they are. A pull request can take one away by
  changing the code and its test together, and a release can ship without it.
  What only a real Claude Code session can show was last tried on no fixed day,
  while niwa, koto, shirabe and Claude Code keep releasing underneath.
goals: |
  A person who relies on the window keeps what it does from one release to the
  next. Something goes away only when a contributor replaces it on purpose and
  says so in the same change, and a release that would lose something by
  accident, or that nobody has tried on current tools, stops before it is cut.
absorbed:
  - docs/briefs/BRIEF-window-keep-list.md
---

# PRD: window keep list

## Status

In Progress

Absorbed [BRIEF-window-keep-list](docs/briefs/BRIEF-window-keep-list.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists for the person who relies on the window. They should be able to update
bunki without wondering what they'll lose: what worked before the update works after it,
unless the owner decided, on record, to ship with something known to be broken.

It meets people at five moments. A contributor breaks something without meaning to and
learns it from their own pull request. A contributor replaces something on purpose and
passes by saying what a person does now. A contributor only tidies a test, and one step
moves them on. A releaser finds out, before a draft exists, that the hand part was done on
an older tool. The owner lets one release out with a known failure, and the next one stops
again.

The list holds what works today, in terms of what a person can do. It catches accidents,
not someone who means to get around it, and it changes nothing about the window.

## Problem Statement

People follow their niwa sessions in bunki's window: they see which session is working
and which waits on them, read a conversation, send a message or leave one to go when
the turn ends, answer a permission request, remove a finished session. Many of those
sessions were started from a terminal. The window does about fifty such things, and
people have come to count on them.

Nothing written down says so. A contributor who reshapes the message box can't look up
what a person must still be able to do afterwards. If a test stands in the way, they
can change it along with the code, and the pull request reads like any other.

Hosted checks stop at a second line. They run bunki against stand-ins for niwa, koto
and Claude Code, so they can't show that a real session answers a message sent from the
window. That was last tried by hand on 2026-12-21, and one of its six steps couldn't be
finished. The four tools release on their own schedules, niwa sometimes twice in a day,
so what worked then may not work now with bunki unchanged.

A releaser sees that the tests passed. They can't see which of the things people rely on
those tests cover, which nobody has tried since a tool moved, or which are known to be
broken.

## Goals

- Someone who follows sessions in the window can update bunki without losing what they
  had, unless the owner decided, on record, to ship that release with something known to
  be broken.
- A contributor learns from their own pull request that a change touches something a
  person relies on, and can still change it by saying what a person does now.
- A contributor who only tidied a test is told the one command that moves them on.
- A releaser learns before a draft exists which entry is unproven, on which tool's
  version, and what to run. Nobody has to sit at a screen for it.

## User Stories

- As a contributor reworking how messages are sent, I want the pull request to fail when
  I break a held message's survival of a restart, on a test the list ties to what a
  person can do, so that I fix it before anybody using the window sees the loss.
- As a contributor giving the window a new way to do something, I want to reword that
  entry in the same pull request and have it pass, so that the reviewer reads the old and
  new wording side by side and judges the trade.
- As a contributor whose open pull request renames a variable inside a listed test, I
  want the failure to give me the one command to run when nothing a person sees has
  changed, so that my pull request isn't stuck.
- As a releaser, a week after Claude Code's last minor version, I want to be told before
  a draft exists that the hand part was done on the older one and what to run, so that an
  agent session can run it in about ten minutes and the release can go ahead.
- As bunki's owner, on the day of an urgent fix, I want to let one release out with a
  hand check known to fail, writing what fails and what it means for a person, so that
  the next release stops again until it's fixed or decided on afresh.

## Requirements

An *entry* is one thing a person can see or do in the window on a niwa session, whoever
started the session.

### The list

- **R1.** The repository holds one list of entries, in one document, covering everything
  a person can see and do in the window on a niwa session today: opening the app, windows
  and moving around, the session list, what waits on the person, reading a conversation,
  acting on a session, and starting work.
- **R2.** Each entry has an id that stays the same when its wording changes, and one or
  two sentences saying what a person can do. The wording doesn't describe how it looks.
- **R3.** Each entry names at least one proof, and may name more than one kind:
  - one or more automated tests, each by file and name;
  - a hand step, which says what is done with the real tools and what counts as a pass;
  - a mark that it needs a person's eye, which stands alone or beside tests, never beside
    a hand step.
- **R4.** Entries that need a person's eye are visibly marked in the list, say why no
  other proof will do, and never block a release.
- **R5.** The list says, in its own text, what the check in R6 to R10 can't notice:
  - a behaviour that changed while its test still passes;
  - a new thing the window offers that nobody listed;
  - a change in a helper that a listed test calls;
  - an author who refreshes a fingerprint without rewording an entry that needed it;
  - an entry deleted together with its test. The reviewer of the pull request sees both go.

### The check on every pull request

- **R6.** A check fails when an entry has no proof, or when two entries share an id.
- **R7.** The check fails when a named test doesn't exist, when its file and name match
  more than one test, when it's always skipped, or when no continuous-integration step
  runs it. A test that skips only outside continuous integration counts as run.
- **R8.** The list holds, beside each named test, a short fingerprint of that test's own
  source. The check fails when the test's source no longer matches it. An edit elsewhere
  in the same file doesn't fail it.
- **R9.** One command refreshes the fingerprints. It changes nothing else in the list.
- **R10.** The failure in R8 names the entry's id and wording, the test's file and name,
  and says what to do in each case. If what a person can do is unchanged: run the command
  in R9, given in full. If it changed: reword the entry to say what a person does now,
  then run that command.
- **R11.** The check runs on every pull request, draft ones included, inside a job the
  release workflow already requires to be green on the released commit.

### The hand part and its record

- **R12.** One command runs every hand step against real niwa, koto and Claude Code,
  from a terminal with no screen, with shirabe installed as a person has it, started by an agent session that niwa dispatched.
- **R13.** The command ends by itself. Its exit status tells three outcomes apart:
  every hand step passed; at least one failed; it couldn't run, or couldn't clean up.
- **R14.** The command removes every session it started, on failure and interruption
  too, and no other session. If one can't be removed, it says which and how to remove it,
  and doesn't report a pass.
- **R15.** The command never talks to the installed bunki, uses its port or data folder,
  or sends anything to a session it didn't start.
- **R16.** The command writes the record's content itself: the date, the versions of
  niwa, koto, shirabe, Claude Code and bunki, the bunki commit, and a result for each hand
  step. bunki's version exists only in the release's tag, so whoever runs the command gives
  it the version being prepared, and the record says the hand part was done for that one.
- **R17.** The repository holds that dated record. Git history keeps the earlier ones.
- **R18.** The hand part has only steps that hosted tests can't stand in for, and its
  steps between them use niwa, koto, shirabe and Claude Code for real.

### Stopping a release

- **R19.** A release is refused when the record is behind the newest minor version of
  niwa, koto, shirabe, Claude Code or bunki. For the first four, newest means the latest
  published release that isn't a draft or a prerelease, not what is installed. For bunki it
  means the version being released, compared with the one the record was made for.
- **R20.** A release is refused when the newest version of any of those can't be read,
  or when the record is missing or can't be read.
- **R21.** Which tools stop a release and which would only warn, and a limit on the
  record's age, are set in one place, so that changing any of them is a small edit. Today
  all five stop and the age limit is off.
- **R22.** A release is refused when the list has a hand step with no result in the
  record, or with a failed one that isn't waived.
- **R23.** The owner can waive a failed hand step in the record, beside its result. The
  waiver says what fails, what that means for a person using the window, who waived it,
  when, and the one bunki version it's for. It has no effect on any other version. A
  waiver missing any of these is refused.
- **R24.** The release workflow refuses before any tag or build exists, on dry runs too. The
  releaser's preflight script reports the same refusal earlier, on the commit being
  released, before a draft release exists.
- **R25.** Every refusal names the entry or the tool, the version recorded and the
  version needed, and what to run or edit.

### The rule

- **R26.** The contributor guide says that a change to a listed behaviour edits its entry
  in the same pull request, that a new thing the window offers gets an entry, and that an
  entry is retired by deleting it in the pull request that takes the behaviour away, whose
  description says why. The
  releaser's page says how to run the hand part, and that a failed step blocks a release
  unless the owner waives it.

### Non-functional

- **R27.** The hand part takes ten minutes at most, and stops itself at that limit.
- **R28.** The scripts and tools use only bash or Go's standard library, as the
  repository's others do, and each has a test that runs in continuous integration.
- **R29.** The feature changes nothing about what the window does or how it looks.

## Acceptance Criteria

The list:

- [ ] Walking each of R1's seven areas in the window (every control, menu, shortcut and
      notification), each thing found matches an entry's id or a line of Out of Scope.
- [ ] Every entry names an automated test, a hand step or the person's-eye mark, and
      every person's-eye entry says why.
- [ ] The list's text says the check can't notice a behaviour that changed while its test
      passes, a new thing nobody listed, a change in a helper a test calls, a fingerprint
      refreshed without rewording, or an entry deleted with its test.
- [ ] No entry describes something the window doesn't do today.

The check:

- [ ] On a branch where a held message no longer survives a restart of bunki, a job the
      release requires fails, and its output names the test an entry lists for it.
- [ ] The check passes on the repository as delivered.
- [ ] Removing an entry's only proof fails the check and names the entry.
- [ ] Two entries with the same id fail it.
- [ ] Renaming, deleting or unconditionally skipping a listed test fails it, and so does
      moving it to a file no continuous-integration step runs, or giving a second test in
      its file the same name.
- [ ] A listed test that skips only outside continuous integration passes it.
- [ ] Changing one line inside a listed test without editing the list fails it. The output
      holds the entry's wording, the exact refresh command, and what to do if behaviour
      changed.
- [ ] After that change, running the refresh command alone makes it pass, and the
      difference in the list is that fingerprint only.
- [ ] Rewording the entry and refreshing makes it pass.
- [ ] Changing a test no entry lists, in a file that also holds a listed one, doesn't fail.
- [ ] The check runs on a draft pull request.

The hand part:

- [ ] Run by a dispatched agent session with no screen, it ends within ten minutes.
- [ ] A run where every step passes, one where a step fails, and one with a tool missing
      end with three different exit statuses.
- [ ] A step that never finishes is stopped at the limit, its session is removed, and the
      run isn't a pass.
- [ ] Afterwards none of the sessions the command started is listed, and it asked niwa to
      message, stop or remove no other session.
- [ ] Interrupted with Ctrl-C or a terminate signal while its session is running a step, it
      still removes that session.
- [ ] When its session can't be removed, it prints the session's id and the command that
      removes it, and the exit status isn't the passing one.
- [ ] With the installed bunki running, the command uses another port, the installed page
      still answers afterwards, and the installed data folder holds nothing from the run.
- [ ] Its output holds the date, the five versions, the bunki commit and one result for
      each hand step, and goes into the record without retyping any of them.
- [ ] Each hand step in the list says what hosted tests can't show about it.
- [ ] The delivered record comes from a real run on the then-newest versions.

Stopping a release:

- [ ] For each of the five, a record one minor version behind makes the check fail, and
      its message names the tool and both versions. A record behind by a patch only
      passes.
- [ ] A record made for 0.12.0 lets 0.12.0 and 0.12.1 through, and not 0.13.0.
- [ ] For each of niwa, koto, shirabe and Claude Code, an unreadable newest version makes
      it fail and says which couldn't be read. So does a bunki version that isn't one.
- [ ] A draft or prerelease version isn't taken as the newest.
- [ ] A missing record, one that can't be parsed, a hand step with no result, and a failed
      step with no waiver each make it fail and name what's wrong.
- [ ] A complete waiver lets its own version through and no other. One without what fails,
      what it means for a person, who waived it, when, or the bunki version is refused.
- [ ] An entry marked for a person's eye doesn't make it fail.
- [ ] Every refusal says what to run or edit.
- [ ] Making one tool warn instead of stop, or turning on an age limit, is an edit to one
      place in one file.
- [ ] In the release workflow, the job that creates the tag waits on this check, a dry run
      runs it, and after a refusal there's no tag and no build.
- [ ] The preflight script, given a release commit, reads the record at that commit and
      fails with the same message.

The rule and the bounds:

- [ ] The contributor guide says to edit, add or retire the entry in the pull request that
      changes the behaviour. The releaser's page gives the hand part's command and says a
      failed step blocks a release unless the owner waives it.
- [ ] Each new script or tool uses only bash or Go's standard library, and a
      continuous-integration job runs its test.
- [ ] No file of the page, the desktop app or bunki-core that ships is changed.

## Out of Scope

- **Changes to the window.** A defect found while writing the list is reported, not fixed.
- **What doesn't work today.** The window forgets its size and place, and dragging the
  edge of the session list selects text. The list holds only what works.
- **Sessions bunki hosts itself.** The work that ships them adds their entries.
- **How things look.** Wording, colour and layout may change under an entry that holds.
- **Installing and updating bunki.** The install checks cover those.
- **Running the hand part in hosted checks.** They have no real Claude Code session.
- **Guarding against bad faith.** The check catches accidents. Someone who refreshes a
  fingerprint to hide a loss gets past it, and the reviewer sees the line change.

## Known Limitations

- A fingerprint says a test changed, not that a behaviour did. The reverse is worse: a
  behaviour can change while its test still passes, and nothing here notices.
- Each refresh is a small cost to contributors, pull requests already open included.
- The four tools release often, so a rule that stops on every minor version can ask for
  the hand part before most releases.
- The hand part can't start or remove a session through bunki itself when an agent
  session runs it. bunki-core doesn't pass on the variable by which niwa recognises the
  calling session, so niwa would refuse to remove a session started that way. The hand
  part starts and removes its session with niwa directly. Tests against a stand-in niwa
  cover bunki's own start and removal.
- While it runs, its session shows in the installed bunki's list, since both read niwa's.
- The whole-app tests run on Linux only.
- A prerelease tag is pushed by hand, past the release workflow, so nothing checks the
  record for it.
- Nothing here checks who wrote a waiver. Review of the pull request does.
- A hand step reworded after the record was made keeps its old result until the next run.

## Decisions and Trade-offs

- **An entry can carry both a test and a hand step.** One proof each would be simpler,
  but for about ten entries the test shows bunki's side and only a real session shows the
  rest. Dropping either would hide a gap.
- **Existing tests are the proof, not new ones.** All but three entries have a test that
  would fail if a person lost the behaviour. Two are being notified, and opening a session
  from a notification: tests cover the rule for when, but none shows a notification
  appearing. The third is the Mac's menu bar, which no test opens. They're marked for a
  person's eye rather than given a new end-to-end test.
- **The fingerprint covers one test, not its file.** One per file would trip on every edit
  to the few large test files that back many entries.
- **An agent session runs the hand part.** A walk that needs a person at a screen before
  each release wouldn't get done. That shapes the steps: they go through niwa and
  bunki-core's own routes, not the window.
- **All five tools stop a release.** The list promises that what a person relies on works
  on current tools, and each of the five can break it. R21 keeps the choice easy to
  revisit.
- **An unreadable version stops a release.** Passing would make a network failure look
  like proof.
- **The record needn't name the released commit.** Its own pull request moves the main
  branch past the commit that was tried, so that rule could never be met. A change to
  bunki after the hand part, within the same minor version, isn't noticed.
