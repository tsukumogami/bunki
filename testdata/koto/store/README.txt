A koto store as koto 0.61.1 (5e9474c6) wrote it, and what koto printed while
writing it. TestKotoStoreMatchesTheRecording in core/tools/fixture holds the
store the fixture writes to this one, by path and by the shape of each file,
and other tests there hold the fake koto's wait and mode answers to the
printed ones. No test compares open.json. No test or script runs koto, and
bunki-core never reads these files.

sessions/ is koto's sessions folder. answers/ holds one command's standard
output per file.

How it was made
---------------

koto ran by hand, once, in an empty folder with a made-up home, a made-up
template of three states (report-check) and the machine name "fixture". The
two agent sessions, a1000000-0000-4000-8000-000000000001 (A) and
a2000000-0000-4000-8000-000000000002 (B), never existed. In order:

  1. A's and B's anchors were opened.
  2. B's mode was read, with none recorded (answers/mode-none.json), and A was
     launched in auto mode (mode-launch.json) and read (mode-get.json).
  3. report-check was started under A and given its first evidence. It
     recorded that it couldn't decide something, and raised it as a need,
     which is still open (open.json).
  4. A's wait on that need was recorded (wait-show.json).
  5. A lease on A was taken, renewed and released (lease-take.json,
     lease-renew.json, lease-release.json).
  6. A was closed and started again, which made anchor-A-closed and
     anchor-A-s2.
  7. A was set to interactive by hand, on anchor-A-s2 (mode-hand.json).

What was changed afterwards
---------------------------

- The paths of the folder koto ran in were rewritten to /home/u, /home/u/work
  and /home/u/templates. The sizes and hashes koto recorded, in each
  manifest.json and in the context_added events, are of the text before that,
  so they don't match the files that hold a path.
- Empty folders (ctx/koto/dispatched/) are left out, since git keeps none.
- What koto writes outside its sessions folder is left out.

The lease was released before the store was kept, so no mode file here holds
one. answers/lease-take.json has the lease's shape.

To record again for a newer koto, take the same steps with a home of its own
for koto, rewrite the paths the same way, and let the tests say what changed.
TestRecordingHoldsNothingReal fails on any text it doesn't know to be made up
or koto's own.
