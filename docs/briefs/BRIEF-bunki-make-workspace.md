---
schema: brief/v1
status: Accepted
problem: |
  To start a task on repositories they haven't set up yet, a person has to
  leave bunki's page for a terminal, run niwa's workspace command with the
  right flags, read its output to see which clone failed, and retry by hand.
  Only then can they come back and start the task.
outcome: |
  A person names a workspace and its repositories in the page, sees where it
  will go, watches each repository get made, retries one that failed without
  redoing the others, and lands in the new-task box with the new workspace
  chosen, ready to start a task in it.
---

# BRIEF: bunki make a workspace

## Status

Accepted

## Problem Statement

bunki's page is getting the ability to start a task in a workspace the
person already has (the start-and-talk feature, scoped in
tsukumogami/bunki#11). Every task runs in a niwa workspace, though, and the
page has no way to make one. A person who wants to work on a set of
repositories bunki doesn't know about yet has to go to a terminal, run
`niwa workspace make` with a name, a folder and a `--repo` flag per
repository, and wait.

That wait is where the detour hurts. Cloning several repositories takes from
seconds to many minutes. In a terminal the person sees niwa's short progress
lines and, at the end, a list of the repositories that didn't clone. When one
fails, because they lack access or the network dropped, they have to work out
which one, fix the cause, and run a separate retry command naming the
instance and the repository. Then they go back to the page, find the new
workspace in the list, and start their task.

So the path the page is meant to carry end to end, from "I want to work
on these repositories" to a running task, breaks at its first step. The
person needs a terminal for the one part that is slowest and most likely to
fail, and the page can't tell them anything about it.

Two quieter gaps sit inside this. The person doesn't decide, or even see,
where on the machine the workspace's files will go unless they choose a
folder themselves. And if they close the app while a workspace is half made,
nothing tells them later what state it was left in.

## User Outcome

A person who wants to work on repositories they haven't set up never opens
a terminal to do it. From the page they give the workspace a name and list
its repositories, and before anything happens they see the folder it will
be made in. Once they start, they watch each repository move from waiting to
cloning to cloned, and a repository that fails says why in words they can
act on. After fixing the cause, they retry that one repository from the same
place and watch it clone, while the ones already cloned are left alone. When
the workspace is ready, or when they decide to go on without a repository
that won't clone, the page puts them back in the new-task box with the new
workspace already chosen, and the next thing they type starts a task there.

If they close the app partway through, reopening it tells them the
workspace wasn't finished and lets them retry what's missing, rather than
showing it as ready.

## User Journeys

### A first workspace for new work

A person has bunki open and wants an agent to work across three
repositories they've never set up on this machine. In the new-task box they
choose to make a workspace, type a name and the three repository addresses,
and see the folder the workspace will be made in. They start it, watch the
three repositories clone one after another or side by side, and when the
last one finishes the page returns to the new-task box with the new
workspace chosen. They type their request and the task starts in it.

### A repository they can't reach yet

The same person lists a fourth repository they don't have access to. The
other three clone; the fourth shows as failed with a sentence saying it
couldn't be reached and niwa's explanation beneath it. They ask for access,
come back, retry that one repository, and watch it clone. The other three
aren't cloned again. They go on to start their task.

### Going on without one repository

A person lists a repository whose host is down for the afternoon. It fails
with a network reason, and a retry fails the same way. They decide to start
work without it, choose to go on, and land in the new-task box with the
workspace chosen. The page still knows that repository isn't cloned and
offers its retry later.

### The app closes mid-make

A person starts making a workspace and closes the app (or the machine
sleeps and bunki is ended) while repositories are still cloning. When they
open the app again, the page shows that workspace as not finished, never as
ready, and offers to retry the repositories that aren't known to be cloned.

### niwa refuses

A person types a workspace name that's already registered to another
folder, or picks a folder that isn't empty. niwa refuses before cloning
anything. The page shows bunki's sentence for that refusal with niwa's
explanation, and the name and repositories they typed are still there to
fix.

## Scope Boundary

**In:**

- Making a workspace from the page, through niwa, from a name and one or
  more repositories given the way niwa accepts them.
- Showing the folder the workspace will be made in before it's made, with a
  default the person can change.
- Showing niwa's steps and, per repository, waiting, cloning, cloned or
  failed, as niwa reports them while it runs.
- Retrying one failed repository through niwa, with the same per-repository
  progress.
- Returning to the new-task box with the new workspace chosen, whether every
  repository cloned or the person chose to go on without some.
- Showing niwa's refusals the way the start-and-talk feature shows them,
  keeping what the person typed.
- Telling the person, after bunki or the page was closed mid-make, that the
  workspace isn't finished and offering the retry of what's missing.
- Reusing what the start-and-talk feature puts in place for acting from the
  page: its guard on who may act, its place for the app's files and tools,
  its way of running niwa, and its new-task box.

**Out:**

- Starting a task and talking to it. That's the start-and-talk feature
  (tsukumogami/bunki#11); this feature ends where its new-task box begins.
- Opening an existing folder or repository as a workspace, adding a
  repository to a workspace that already exists, or changing a workspace's
  configuration after it's made.
- Removing or destroying a workspace, including one left half made. The page
  says what state it's in; cleaning it up stays a niwa command the person
  runs.
- Running a repository's own setup scripts. niwa's make turns them off, and
  this feature doesn't turn them back on.
- Choosing groups, branches or other per-repository options beyond what one
  repository entry in niwa's syntax already carries.
- Desktop notifications when a make finishes. The page is the only signal.
- Fixing niwa's progress stream so a repository is reported while its
  download runs (tsukumogami/niwa#805). This feature is written for the
  fixed behaviour and works, with coarser progress, on niwa v0.49.0.
- Packaging, the permission card and the workflow step line, which are
  separate features.
- Anything that needs an unreleased niwa, koto, shirabe or harness.
