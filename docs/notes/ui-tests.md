# The page's tests

Read this before adding a page test, running one, or changing `ui/scripts/test.mjs`.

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
- `--test-timeout=<ms>`: how long one file may take, 600000 (ten minutes) unless
  given. This one is node's own.

node counts a file with no test that matches the name pattern as passed, so
look at the count of tests in a filtered run.

## Why a comparison of elements has a short error

When `assert.equal(a, b)` fails, node writes both values out with everything
they link to. An element of the tests' stand-in page (`ui/test/dom.ts`) links to
its parent, its children, the document and React's own tree. Writing that out grows by
more than a gigabyte a second. A failed comparison on a drawn page didn't come
to an end; it passed 4 GB in just over three seconds.

`ui/scripts/testsetup.mjs`, which the runner puts into every test file, names
elements by tag and class instead: `strictEqual: got <main class="main">,
expected <nav class="tasks">`. It covers `equal`, `strictEqual`, `deepEqual`,
`deepStrictEqual`, `partialDeepStrictEqual` and the `not` forms, for elements and
for lists and objects that hold them. What passes and what fails stays node's own
answer. Don't get the same effect by hiding an element's links: `deepEqual` would
then call two different elements equal.

The setup only covers node's `assert`. `inspect` or `console.log` of an element
still writes everything out. In a new test, compare elements with
`assert.ok(a === b)`, whose error holds neither of them.

## What the runner watches

Every two seconds `ui/scripts/testwatch.mjs` reads how much memory each test
process holds. One over the limit is ended, the output names its file, and the
run fails. A file's process that grew before it noted its name is ended too, and the
output says that the file isn't known.

The memory has to include what the system compressed or swapped out: the text of
a failed comparison compresses so well that the resident size stays small. On
macOS the figure is `top`'s MEM column, the footprint the kernel keeps for a
process; `ps` shows only the resident size. On Linux it's `VmRSS` plus `VmSwap`
from `/proc/<pid>/status`.

Processes are read by number only. Never have the runner, or a command by hand,
print process command lines or environments: they can hold secrets. Before the
runner ends a process it checks that the process is still a child of its own `node
--test`, because a number can go to another process once a file has ended.

A look has three seconds. After three that fail in a row the run ends with an
error, since nobody would see a file grow. On an interrupt the runner halts `node
--test`, lists what is under it and ends all of it. A runner ended with `kill -9`
can't do that: its test processes go on with nobody watching.

`ui/test/runnercopy.ts` runs a copy of the runner in a folder of its own, with
limits of its own. The tests of the runner use it (`testscript.test.ts`,
`testwatch.test.ts`, `shorterrors.test.ts`).
