# bunki gone and remove walks (FV14)

This procedure walks the first-version roadmap's FV14 clauses: G1a to G3b in
the installed app on Ubuntu 24.04 or macOS, and G4 once from the
repository's merge record. It names no release: results go in that
release's results file (`walks-<version>.md` next to this one), one line per
clause in the format `app-walks.md` gives, with the same rule against
publishing ids, accounts, remotes, home paths or screenshots.

The quoted words are bunki's as its source has them now. A later release
whose words differ isn't wrong on that account: record what the screen
showed.

Install, version records and the toolkit check are `app-walks.md`'s setup
steps 1 to 4; walk them first if FV10 wasn't walked on this system.

## Setup: four throwaway sessions

The removals here act on real niwa and Claude Code state, so they happen
in a new throwaway workspace, never in one holding real work.

1. Make a workspace with a neutral name from bunki's "Make a workspace"
   form, cloning a repository nobody needs (the walk repository will do).
2. Start four sessions in it from New session, each a "Plain request" with
   a one-line request, named A, B, C and D. bunki starts sessions that stop
   when their turn ends; wait until each one's mark reads "Not running".
3. Run `niwa sessions --json` in the workspace and note each session's
   `session_id` and `instance_path`. List them by id again before each
   step below, act only on these four ids, and list again after.
4. **A, gone.** Remove A's Claude Code job: `claude rm <A's session_id>`. If
   that Claude Code has no `rm`, use the removal it has and record which.
5. **B, Not running.** Leave B as it is.
6. **C, unpushed work.** In C's instance, in the cloned repository, make a
   commit that adds a file and don't push it:

   ```bash
   echo walk > walk-unpushed.txt
   git add walk-unpushed.txt
   git commit -m 'walk: unpushed file'
   ```

   `git status -sb` then reads `[ahead 1]`. The commit has to change a
   file: niwa treats a commit that changes nothing, such as one made with
   `git commit --allow-empty`, as already on the remote's default branch,
   so it removes C instead of refusing it.
7. **D, nothing unpushed.** Leave D as it is.
8. Run `niwa sessions --json` again and confirm before opening bunki: A's
   `exists` reads `no`, and B's, C's and D's read `yes`. A setup that
   doesn't match is the setup's failure, not the app's; fix it before
   walking.

The section's setup notes say how each state was made.

## G1a: A gone session beside a Not running one

- **Setup:** A and B, as above.
- **Expect:** A's mark reads "Session gone", sorted after its live
  siblings, and B's reads "Not running".

## G1b: Opening the gone session

- **Do:** Open A.
- **Expect:** "This session was removed from Claude Code, so it can't be
  resumed or messaged." where the message box would be, and no Message box
  or Send button.

## G2a: Remove a session and confirm

- **Do:** Open D, press the three dots in its header and pick "Remove
  session...".
- **Expect:** the question "Remove this session?" over the conversation,
  with D's name, "It leaves the list and its folder is deleted. Its
  conversation can usually be brought back from a terminal until about 30
  days after it was last used. Sessions it started stay, and nothing is
  removed if it has work that isn't pushed.", and the buttons "Keep it" and
  "Remove session". Press "Remove session" and see "Removing the session…".

## G2b: The removed session leaves the list

- **Expect:** D is gone from the session list, and `niwa sessions --json`
  no longer lists D's id.

## G3a: niwa refuses a removal

- **Do:** Open C, pick "Remove session..." from the three dots in its
  header and confirm.
- **Expect:** "The session wasn't removed: it has work that isn't
  pushed." under the header, with niwa's detail
  line beneath it. The line quotes the refusal as shown.

## G3b: The refused session stays as it was

- **Expect:** C is still listed, with the mark it had before, its
  conversation as before and its message box in place. "Remove session..."
  is offered again.

## Cleaning up

Drop C's commit and the file it added once the walk is recorded
(`git reset --hard @{upstream}` in C's clone), remove the throwaway
workspace's remaining sessions and then the workspace itself, and close
bunki.

## G4: The design came before the build, from the merge record

G4 needs neither system. It holds when the pull request carrying the
gone-and-remove design merged before the one that built the removal, and
the design's status at the design pull request's merge commit is Accepted
or later (Planned, Current). For bunki those are #108 and #109:

```bash
gh pr view 108 --repo tsukumogami/bunki --json mergedAt,mergeCommit
gh pr view 109 --repo tsukumogami/bunki --json mergedAt,mergeCommit
git show <#108 merge commit>:docs/designs/DESIGN-bunki-gone-and-destroy.md | sed -n '/^## Status/,+2p'
```

The results file has one line under `## Design order (G4)`:

```text
- G4, record: <held|not held>. <both merge commits and times, and the design's status at #108's merge commit>
```
