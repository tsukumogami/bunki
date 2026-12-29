# The page's tests

Read this before adding a page test, running one, or changing
`ui/scripts/test.mjs`.

## Start them only through the runner

Page tests start only with `npm test`, from `ui/`. Never bundle a test file
and run it with node yourself: a failing one can use up the whole computer's
memory, and only the runner stops it.

```bash
npm test                                            # every file
npm test -- rail.test.tsx                           # one file, or several
npm test -- rail.test.tsx --test-name-pattern=gone  # tests whose name matches
```

Keep the `--` before the arguments: npm otherwise takes a setting for its own
and drops it without a word. The runner refuses a file that isn't in `test/` and
any setting it doesn't know, before it builds anything. The settings:

- `--test-concurrency=<n>`: how many files run at once. Without it node picks
  the number.
- `--memory-limit=<MB>`: how much memory one file's process may hold, 8192
  unless given.
- `--test-timeout=<ms>`: how long one file may take, 1800000 (30 minutes) unless
  given. This one is node's own. The longest file takes about 2 minutes on an
  ordinary hosted run.

node counts a file with no test that matches the name pattern as passed, so
look at the count of tests in a filtered run.

## Keep files short enough to run side by side

node runs the files at once and the tests of one file one after the other, so
the suite takes at least as long as its longest file.

The tests of a misplaced click on a card are in `ui/test/misclick*.test.tsx`.
The page and layout they share are in `ui/test/misclick.tsx`, which holds no
test. A new misclick test goes in the file of its subject:

- `misclick`: a card that arrives.
- `misclickchanged`: the next card in an answered one's place; a card moved by a
  scroll, a longer text, a font or a refresh; the room left to a pointer close
  by; what a card that arrives does to an open one and to the message box.
- `misclickmoved`: a settled card moved under a resting pointer by the window's
  size, a font, or the page above or below it; what a card stops watching when
  it goes; the rules in `styles.css` that a card's place relies on.
- `misclickpress`: a card that moves during a press or just after one.
- `misclickfocus`: a card that moves with a key or mouse button still down: the
  focus afterwards, and which later click answers.
- `misclickscroll`: a permission card that the wheel or a key scrolls.
- `misclickquestion`: a question that arrives or moves up into a card's place; a
  window made narrower or wider with the pointer on a card's or question's button.
- `misclickchoice`: keys and clicks on a question's choices and own answer.
- `misclickquestionmoved`: a question that goes, or that a scroll or a request
  above it moves; what a conversation keeps in place while neither shows.
- `misclicknewest`: a card under the button to the newest end.
- `misclicklow`: a card in a low window.

## Why a comparison of elements has a short error

When `assert.equal(a, b)` fails, node writes both values out with everything
they link to. An element of the tests' stand-in page (`ui/test/dom.ts`) links to
its parent, its children, the document and React's own tree. Writing that out
grows by more than a gigabyte a second. A failed comparison on a drawn page
didn't come to an end; it passed 4 GB in just over three seconds.

`ui/scripts/testsetup.mjs`, which the runner puts into every test file, names
elements by tag and class instead: `strictEqual: got <main class="main">,
expected <nav class="tasks">`. It covers `equal`, `strictEqual`, `deepEqual`,
`deepStrictEqual`, `partialDeepStrictEqual` and the `not` forms, for elements
and for lists and objects that hold them. What passes and what fails stays
node's own answer. Don't get the same effect by hiding an element's links:
`deepEqual` would then call two different elements equal.

The setup covers only those comparisons, and only in files the runner built. An
`inspect` of an element with no limit on its depth still writes everything out.
In a new test, compare elements with `assert.ok(a === b)`: its error holds
neither of them, so it stays short without the setup.

## What the runner watches

Every two seconds `ui/scripts/testwatch.mjs` reads how much memory each test
process holds, and each process a test started. One over the limit is ended
together with its file, the output names the file, and the run fails. node's own
test runner is held to the same limit, and ends the whole run. A file's process
that grew before it noted its name is ended too, and the output says that the
file isn't known.

The memory has to include what the system compressed or swapped out: the text of
a failed comparison compresses so well that the resident size stays small. On
macOS the figure is `top`'s MEM column, the footprint the kernel keeps for a
process; `ps` shows only the resident size. On Linux it's `VmRSS` plus `VmSwap`
from `/proc/<pid>/status`.

Processes are read by number only. Never have the runner, or a command by hand,
print process command lines or environments: they can hold secrets. Before the
runner ends a process it checks that the process is still a child of its own
`node --test`, because a number can go to another process once a file has ended.

The limit is for each process, and several files run at once. On a small
computer lower it, or run fewer files.

On macOS each `ps` and `top` has three seconds to answer. After three looks that
fail in a row the run ends with an error, since nobody would see a file grow.

On an interrupt, or when `npm` itself was ended, the runner halts `node --test`,
lists what is under it and ends all of it. When it can't, because the list can't
be read or the runner itself was ended with `kill -9`, each test process ends
itself: a thread that `testsetup.mjs` starts looks every second whether the
runner is still there. A process that a test started isn't covered by that last
case, nor when it outlives its own test file.

`ui/test/runnercopy.ts` runs a copy of the runner in a folder of its own, with
limits of its own. The tests of the runner use it (`testscript.test.ts`,
`testwatch.test.ts`, `shorterrors.test.ts`).
