---
schema: brief/v1
status: Draft
problem: |
  bunki only runs today for someone who clones the repository, builds it, starts it
  in a terminal and opens a browser tab. A person who already has niwa, koto,
  shirabe and Claude Code installed can't install bunki and open it like any other
  desktop app, and nothing tells them when one of those tools is missing or too old.
outcome: |
  A person with the four tools installed downloads bunki for macOS or Ubuntu 24.04,
  installs it by a short written procedure that warns them of every question the
  system asks, opens it from their launcher, and reads their tasks in bunki's own
  window. A missing or outdated tool is named plainly, and closing the window ends bunki.
---

# BRIEF: bunki unsigned desktop package

## Status

Draft

## Problem Statement

bunki is meant to be a desktop app where a developer starts agent tasks and
follows each one through. What exists today is bunki-core, a local server that
shows a read-only page of the tasks niwa knows about and the conversation of the
one you pick. Getting to that page takes a clone, Node and Go toolchains, a build,
a terminal left open, and a browser tab pointed at a loopback address. That's fine
for the person writing bunki and a wall for anyone else.

The people bunki is for already have the toolkit: niwa, koto, shirabe and Claude
Code, installed the way each of those projects says. What they don't have is a way
to install bunki itself. There's no package to download, nothing shows up in the
macOS Launchpad or the Ubuntu app grid, and there's no window of its own; the page
lives in a browser tab among other tabs.

Installing an app that isn't signed by a known developer isn't a quiet operation
either. macOS refuses to open such an app until the person approves it in a place
they may never have looked, and Ubuntu 24.04 has its own prompts and its own
restriction on the sandbox that Chromium-based apps use. A person who meets those
without warning can't tell a normal step from something going wrong.

Opening an app from a launcher also isn't the same as running it in a terminal.
The launcher doesn't read the person's shell setup, so the places where the
toolkit is installed, and what a task needs to reach their git remotes and GitHub,
aren't there unless the app goes looking. When a tool is missing, or older than
bunki needs, nothing today says so; the page just shows no tasks, or an error that
doesn't name the cause.

Every later piece of bunki (starting a task, talking to it, answering it) is meant
to be tried in the installed app. Until bunki installs and opens as an app, none of
that can be tried the way a person would actually use it.

## User Outcome

A developer who already uses niwa, koto, shirabe and Claude Code gets bunki the way
they get other desktop software. They download one file for their system, follow
a short page of steps, and every question the system puts to them along the way is
one those steps told them to expect. After that, bunki sits in their launcher next
to their other apps.

When they open it, it comes up in its own window showing the same task list and
conversation page bunki already serves, with their own tasks in it. They can open
a long task and read it from the first message to the last.

If something bunki depends on isn't there, or is too old, the window says which
tool it is and what they need, instead of showing an empty list or a generic error,
and bunki doesn't go on to start anything. When they're done, closing the window
ends bunki completely; nothing of it keeps running in the background.

## User Journeys

### A Mac user installs bunki for the first time

A developer on macOS who has the toolkit installed hears bunki is ready to try.
They download the macOS package, follow the written steps, and when macOS says it
can't verify the developer, they approve the app the way the steps describe. bunki
then appears in their Applications folder and Launchpad. They open it from there,
it shows their tasks in its own window, and they read a long-running task's
conversation end to end. This path shows that an unsigned app can be installed
on macOS without surprises and that the launched app finds the tools the person
installed.

### An Ubuntu user installs bunki on 24.04

A developer on Ubuntu 24.04 with the toolkit installed downloads the Ubuntu
package and follows the steps for their system. Whatever the system asks, whether
an install prompt, a permission, or a step to let the app's sandbox run under
24.04's restrictions, is a step the procedure named. bunki then shows up in the app
grid, and opening it from there brings up their tasks in its own window. This
path shows the same promise holds on the second system, with its own prompts.

### A developer whose toolkit is incomplete opens bunki

A developer installed bunki before installing niwa, or has a niwa older than the
version bunki needs. They open bunki from the launcher. Instead of an empty task
list, the window tells them niwa is missing (or which version they have and which
they need) and what to do about it, and bunki starts nothing else. After they fix
it and reopen bunki, their tasks are there. This path shows the failure is named,
not hidden.

### A developer closes bunki at the end of the day

A developer who had bunki open all day closes its window. bunki quits, and nothing
of it is left running: no background server, no stray helper. The next morning
they open it from the launcher and it comes up the same way. This path shows that
the window is the app, and that reopening it after a close works.

## Scope Boundary

**In scope:**

- A downloadable, unsigned bunki package for macOS and one for Ubuntu 24.04, built
  by the project's automated builds so a reviewer can fetch one for any proposed
  change.
- A short written install procedure for each system that names every prompt or
  restriction an unsigned app meets there, and how to get past it.
- bunki appearing in the system launcher and opening in its own window, showing the
  task list and conversation page that already exists, unchanged in what it reads
  and shows.
- An app opened from the launcher finding the installed toolkit, and carrying the
  person's git and GitHub credentials through to what it runs.
- A stated minimum version for each tool bunki depends on, and a clear message
  naming a missing or too-old tool, with nothing started in that case.
- Closing the window quitting bunki entirely.
- Where the desktop app keeps its own files, and how a launcher-opened app finds the
  tools, decided in a form the next bunki feature (starting and talking to a task)
  can adopt as is.
- Long conversations, several hundred messages, readable from first to last in the
  window.

**Out of scope:**

- Code signing, notarization and automatic updates. They need certificates and
  release infrastructure this first package deliberately goes without.
- Ubuntu 22.04, other Linux distributions and Windows. One version of each system is
  enough to prove the package; more come later.
- Desktop notifications. A later feature decides what deserves one.
- Cutting a release. The package comes from the automated builds of each change;
  publishing a versioned release is a separate step.
- Starting tasks, the workflow step line and the permission card. Those are later
  bunki features; this one only installs and opens what exists. It must not rule
  out a stable local address the permission card can be reached at after a restart.
- Installing or upgrading niwa, koto, shirabe or Claude Code. bunki names what's
  missing; the person installs it with that tool's own instructions.
- Any change to what bunki-core reads or how it guards against writing. The desktop
  app wraps the page; it doesn't widen what the core may do.
