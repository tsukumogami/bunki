---
schema: plan/v2
status: Active
execution_mode: multi-pr
split_mode_source: intent
split_rationale: |
  Hard Constraint. The work lands in three repositories, koto, niwa and bunki, and
  bunki may only drop its timers once a released koto announces every change.
tracking_level: none
upstream: docs/designs/DESIGN-bunki-window-signals.md
milestone: "Changes that reach bunki's window when they happen"
step_count: 14
---

# PLAN: Changes that reach bunki's window when they happen

## Status

Active

## Scope Summary

A question raised for the person, a wait, a session's mode and a workflow's step reach
bunki's window within two seconds of the command that changed them, and a quiet window
starts no koto to look for them. koto appends a line to one file after each change, bunki
follows that file and reads only what the line names, and niwa passes a mode on to koto
as soon as it's set. When bunki can't tell that it hears every change, the window says so
and bunki asks once a minute.

The plan covers the design's seven phases in koto, niwa and bunki. It doesn't cover the
store the window reads from, which is the record's plan (bunki#300), and it drafts what
koto's and niwa's maintainers are asked for but doesn't file it.

## Decomposition Strategy

Walking skeleton. Step 1 takes one raised question from the koto command, through the
line, to a reader outside koto that asks about the right tree and gets the new answer.
Step 2 puts bunki-core in that reader's place. The steps after it add the other kinds of
change, koto's promise, niwa's part and bunki's own checks, all beside today's timers.
The timers go last, once a day of real use has shown no change that koto didn't announce.

Each step is one pull request in one repository.

## Steps

### Step 1: a question raised with koto leaves a line that leads a reader to it

**Goal**: When a session raises, answers, settles, withdraws or passes up a
question, a program outside koto learns it from a new line in
`<sessions dir>/.changes.jsonl` and knows which trees to ask koto about. This
crosses the koto command, the line and a reader outside koto, on one question
raised for the person by a session in a small tree in a throwaway home. Before any
code, koto's reads are timed on a throwaway store of realistic size, and a
maintainer accepts the issue in koto that holds the timings and the ask. It lands
as one pull request in tsukumogami/koto, covers questions only and promises
nothing yet.

**Acceptance Criteria**:

- [ ] The issue in tsukumogami/koto shows how long koto's reads of questions,
  waits, modes and steps took on the throwaway store and how that store was made,
  and it states the ask for any reader. A maintainer's comment accepting it is
  older than the pull request's first code commit, and the pull request links it.
  Neither the issue nor the pull request, its code included, says "bunki" outside
  a line that says who asked.
- [ ] After each of a raise, an answer, a settle, a withdrawal and a pass-up
  returns, the file holds a complete JSON line that wasn't there before, with `v`
  1 and an `id` no other line has. Its `changes` name the raiser with kind
  `question`, the anchors that hold it and its execution folder (null when it has
  none). When the command recorded its entry in another session, that session is
  named too. `koto decisions content write`, which can store a question's options
  after the raise, leaves such a line as well.
- [ ] A reader that was already following the file, and runs
  `koto decisions open --at <anchor>` as soon as the line appears, gets the new
  answer on its first ask for each of the five commands. The order is tested
  without a race: a test holds each of them, and `koto decisions content write`,
  just before its last write to the store. The file has no new line while the
  command is held and has it once the command goes on. A command killed while it's
  held leaves none.
- [ ] When the raiser's anchor was dispatched from another anchor, itself
  dispatched from a third, the line gives the raiser's own anchor in `anchors` and
  both others in `above`. In tests of their own, `above` also holds an anchor
  whose run took over the raiser's, and the anchors of a session in another tree
  that the question waits on. On a file that already holds a line, none of these
  lines has `more` set, for any of the five commands. In any other tree shape,
  each anchor whose `koto decisions open --at` answer the command changed is in
  one of the two, or the line has `more` set to true. An anchor of an unrelated
  tree in the same store is in neither.
- [ ] A command that's refused before it writes, such as an answer to a decision
  id the raiser doesn't hold or a raise with an untaken recipient name, exits as
  it did before this change and leaves the file byte for byte the same, or still
  missing. So do `koto decisions open`, `show`, `list` and `content read`.
- [ ] With a folder, a read-only file or a named pipe nobody reads at the file's
  path, each of the five commands returns without waiting, with the exit code and
  stdout it gives when the line can be written (ids and times aside), and
  `koto decisions open` shows its change.
- [ ] After a run with a distinct made-up word in each question, text, option,
  reason and answer, a search of the file for those words finds none, while the
  raiser's session name is found.
- [ ] A file koto creates there can be read and written by its owner alone. With a
  symbolic link at the path, the link's target keeps its content, or stays
  missing, and the command still succeeds.
- [ ] `koto session dir --json` prints the same fields as before this change, with
  no `changes` field, and creates no file.

**Check**: Walk through it with the built koto, `jq` and two shells. In both,
unset every `KOTO_*` variable, which clears all the `KOTO_SESSION_*` settings, and
`CLAUDECODE` and `CLAUDE_CODE_SESSION_ID`. Then point `HOME` and `KOTO_HOME` at
the same new, empty folder and change into it. Save any small template whose first
state waits for evidence as `work.md`, and this as `need.json`:

```json
{"need_kind": "ask", "context": "The cache sits before the store.",
 "problem": "Two stores fit.",
 "options": [
   {"label": "sqlite", "meaning": "confirmed", "reason": "One file."},
   {"label": "postgres", "meaning": "declined", "reason": "Runs already."}]}
```

In the second shell, build the tree and record the attempt that koto wants before
a question may go to a person:

```bash
koto session anchor open --harness-session top --source startup
koto session anchor open --harness-session child --source startup \
  --dispatched-by anchor-top
KOTO_ANCHOR=anchor-child koto init worker --template ./work.md
try=$(koto decisions record worker --kind judgment --outcome settled \
  --subject what="which cache" --subject result=undecided \
  --by session | jq -r .id)
```

In the first shell, start the reader. Its only koto call is the one that follows a
new line:

```bash
f="$KOTO_HOME/sessions/.changes.jsonl"
seen=$(cat "$f" 2>/dev/null | wc -c)
while sleep 1; do
  size=$(cat "$f" 2>/dev/null | wc -c)
  [ "$size" -gt "$seen" ] || continue
  tail -c "+$((seen + 1))" "$f" | head -c "$((size - seen))" |
    jq -r '.changes[] | (.anchors[], .above[]?)' | sort -u |
    while read -r anchor; do
      koto decisions open --at "$anchor" |
        jq -r '"\(.at): \([.questions[].question] | join(", "))"'
    done
  seen=$size
done
```

It prints nothing while nothing happens. In the second shell, raise the question,
look at the first shell, then withdraw it:

```bash
q=$(koto decisions record worker --kind escalate --outcome escalated \
  --subject question="Which cache?" --subject text="Which cache?" \
  --subject recipient=person:owner --need-file need.json \
  --basis "worker:$try" --by session | jq -r .id)
koto decisions answer worker "$q" --in worker --outcome withdrawn \
  --reason "no longer needed" --by session
```

After the raise the reader prints `anchor-child: Which cache?` and
`anchor-top: Which cache?`. After the withdrawal it prints both names again with
no question. Then `grep -c "Which cache" "$f"` in the first shell, once the loop
is stopped, prints `0`.

**Dependencies**: None

**Files**: `src/engine/changes.rs`, `src/main.rs`, `src/decisions/store.rs`

### Step 2: a question koto announces is in bunki's record within two seconds

**Goal**: bunki-core follows the file koto announces changes in, and reads the
needs of the trees a line names at once, beside today's cycle of 5 to 7 seconds,
which stays as it is. It acts on questions only: a line about another kind of
change starts nothing yet. koto doesn't say where the file is yet, so tests work
the place out from the sessions folder that `koto session dir --json` prints, and
the released app follows nothing until step 8 of this plan. This step needs steps
7 and 8 of the record's plan (bunki#300) merged, and the lines koto writes since
step 1.

Every criterion below that isn't about the cycle itself is tested with the cycle
set to a minute, so the cycle can't do the follower's work.

**Acceptance Criteria**:

- [ ] With 20 trees shown and a scripted koto that takes half a second a read, a
  question announced between two cycles is in the record within 2 seconds. One
  that's answered leaves the record as fast. It holds for whichever tree the test
  picks. The same change with no line isn't in the record in that time, and
  arrives with the next cycle.
- [ ] A question line starts one needs read for each shown tree whose top or
  member is in its `anchors` or `above`, and koto's log shows no read of any other
  tree. A line whose anchors all belong to trees bunki doesn't show starts none,
  and neither does a complete line that holds only waits, modes, steps, sessions
  or activity.
- [ ] When lines naming a tree come while that tree is being read, koto's log
  shows no second read of it until the first ends, then exactly one more, started
  as soon as the first ended, however many lines came. The record ends on the
  later read's answer. The pause bunki keeps after a slow needs read doesn't hold
  that read back.
- [ ] A question line with no anchor, a line with `more`, one that isn't JSON, one
  over 4096 bytes and one with an unknown version or kind each have every shown
  tree read within 6 seconds when koto answers at once. With one that takes half a
  second a read, never more than two run at a time. With a scripted koto that
  answers at once and 100 such lines in 10 seconds, no tree is read more than 3
  times, the cycle's own reads aside.
- [ ] With a scripted koto that takes 4 seconds a read, a question announced just
  after a read of all 20 trees was queued is in the record within 9 seconds, ahead
  of trees still waiting. With one that takes a quarter of a second, while lines
  naming two of the trees keep coming, each during that tree's read, the other 18
  queued trees are all read within 12 seconds, since every second free slot goes
  to the read that's been due the longest.
- [ ] With a scripted koto that answers at once, every shown tree is read once
  within 6 seconds of a start, and of the file being cut, cut and grown past its
  old size, removed, replaced by another file, or grown by more than 256 KiB
  between two looks. A question announced after that still meets the 2 seconds. A
  line found half written starts nothing at that look, and is followed once its
  end is there.
- [ ] With a link, a folder, a named pipe or a file others may write to in the
  file's place, question lines put there or in the link's target start no read, no
  look hangs, and the cycle goes on finding questions. In these cases and in
  ordinary following, every file and folder in koto's sessions folder keeps its
  content, mode and modification time, but for what the test itself changed.
- [ ] Over a minute of ticks in which the file doesn't move, bunki-core looks at
  its stat once a tick and opens it no times. One appended line leads to one open
  at the next tick, and to none at the ticks after it.
- [ ] A line whose session name or anchor holds a slash, `..`, a newline, a
  control character or 10,000 letters leaves none of that text in the record, in
  what a route answers, in bunki-core's log or in koto's arguments, and bunki-core
  opens no path made from it. A question a well-formed line announces after it is
  still in the record within 2 seconds.
- [ ] bunki's tests from before this step pass with no edit to them, on a scripted
  koto that doesn't announce, and so do `core/tools/readonlycheck` and its
  self-tests. The built bunki-core, run beside a koto that announces, never opens
  the file, never runs `koto session dir`, and finds a question at its cycle as
  before.

**Check**: Run
`go test -count=1 -run '^TestAnnouncedQuestion$' -v ./core/internal/watch`, which
uses the scripted koto, and look for `--- PASS: TestAnnouncedQuestion` and its
subtests' lines, among them `/before_the_next_cycle`, `/only_the_named_tree`,
`/during_a_read` and `/link_in_its_place`. Then build koto from step 1's change,
set `BUNKI_TEST_KOTO` to that binary's path and run
`go test -count=1 -run '^TestAnnouncedQuestionRealKoto$' -v ./core/internal/watch`.
That test makes a throwaway home, clears every `KOTO_*` setting, raises a question
with the real koto and answers it, and prints how long after each command returned
the record followed. It shows several trees, starts from a file that already holds
a line, sets the cycle to a minute, and once the reads of the start have ended
fails if bunki-core asked koto about a tree the line didn't name. Look for
`--- PASS: TestAnnouncedQuestionRealKoto` and two times under 2 seconds. Without
the variable it prints `--- SKIP` and names `BUNKI_TEST_KOTO`, as the test against
a shirabe checkout does with its own variable, so a skip doesn't count as this
check. Last, run `go test -race ./...` and `go run ./core/tools/readonlycheck`,
and see both exit 0.

**Dependencies**: Step 1

**Files**: `core/internal/kotosigns/`, `core/internal/watch/signs.go`, `core/internal/watch/koto.go`, `core/internal/watch/watch.go`, `core/internal/fsread/fsread.go`, `core/tools/fixture/signs.go`, `docs/notes/core-koto-reads.md`, `docs/notes/core-guards.md`, `docs/notes/core-tests.md`

### Step 3: a wait and a mode leave a line when they change

In koto, a wait set, cleared or ended by its session going on, and a mode set, leased or released, each leave a line naming the sessions whose answer they turn, and a renewed lease leaves none.

### Step 4: a workflow's start, move and end leave a line

In koto, a session created, moved, finished, renamed, replaced, removed, pruned or pulled from a shared store leaves a line with its anchors and its folder.

### Step 5: the line stays dependable on a busy or broken store

In koto, lines written by many commands at once stay whole, the file is cut at its limit with the next line saying so, a long command sends a line before a gate runs, and a file that can't be written changes no command's output or exit code.

### Step 6: koto says where it announces

`koto session dir --json` prints the file's place and format version, koto's guides state the promise, and koto's own tests fail when a new write path leaves no line.

### Step 7: niwa mode set reaches koto at once

In niwa, a mode set with `niwa mode set` is in koto's own answer as soon as the command returns, and the guide states that the state file is always replaced whole.

### Step 8: waits, modes and steps follow koto's lines in the window

In bunki, an announced wait, mode or workflow step changes what the window shows within two seconds, still beside the timers, once bunki has found the place from koto's own command.

### Step 9: bunki catches up after losing its place

In bunki, waking from a sleep reads everything shown once, and so does each lost place that step 2 handles for questions, now for waits, modes and steps as well, at most once in five seconds for each tree and folder.

### Step 10: bunki counts the changes no line explained

bunki-core's log says, for each answer that changed with no line to explain it, which kind it was and how many there have been, so a day of real use can be judged.

### Step 11: the window can say it may be out of date

In bunki, with an older koto, an unusable file or an unexplained change the window shows its line and each thing is read once a minute until it's put right, shown in tests while the entry is still held back in real use.

### Step 12: nothing in the window rests on repeated reads

In bunki, still beside the timers, a wait or a mode that time alone turns changes at its moment, a question's age goes on counting between reads, and its notification is sent whichever read found it.

### Step 13: a quiet window starts no koto

In bunki, the timers are gone: ten quiet minutes start no koto for questions, waits, modes or steps, everything shown is read once after 30 minutes, the window's line is live, and the two older requirement documents name the bounds this replaced.

### Step 14: the released tools hold the two seconds together

With the released koto and niwa in a throwaway home, a timed run shows each question, wait, mode and step in the window within two seconds of its command returning.

## Implementation Sequence

The steps run in order, and some can run beside each other:

- After step 1: steps 2, 3 and 4. Step 2 is in bunki, and 3 and 4 are in koto.
- After step 3: step 7, in niwa, beside steps 4 to 6.
- After step 8: step 12, beside steps 9 to 11.

Step 5 waits for steps 3 and 4, step 6 for 5, step 8 for 2 and 6, and steps 9, 10 and 11
each for the one before. Step 13 waits for steps 7, 11 and 12, and step 14 for 13. The
longest chain is 1, 3 or 4, 5, 6, 8, 9, 10, 11, 13, 14.

Four things outside this plan hold steps back:

- A koto maintainer accepts the issue before step 1's code, and a niwa maintainer accepts
  theirs before step 7's. If koto refuses, the feature goes back to its requirements. If
  niwa refuses, step 7 is dropped and a mode set with niwa shows when niwa next asks.
- Step 2 needs steps 7 and 8 of the record's plan (bunki#300). Steps 8 and 11 need its
  stream and the page views that read from it, and step 13 its step line and the removal
  of the window's own polling.
- Step 13 needs a koto release that holds steps 1 and 3 to 6.
- Step 13 also needs a day of real use with that release in which step 10's count stays
  at none.
