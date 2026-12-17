---
schema: design/v1
status: Draft
problem: |
  The FV9 walk on v0.6.0 has to become two files a reviewer and a later
  walker can use: a results file, desktop/test/walks-v0.6.0.md, written
  from walk notes held outside the repository, and a release-free J6
  section in desktop/test/app-walks.md. Both have to fit the shape the
  earlier walks set, carry three verdict values plus a new one for the
  owner's cuts, link defects in two repositories, and stay inside the
  walk record's privacy rule.
upstream: docs/prds/PRD-bunki-walk-fv9.md
---

# DESIGN: bunki FV9 walk on v0.6.0

## Status

Draft

## Context and Problem Statement

The walk itself is done. On 2026-12-17 a walker installed bunki v0.6.0 on an
Ubuntu 24.04 VM three ways (`tsuku install tsukumogami/bunki`, the .deb with
`sudo apt install`, and the install script piped from the release), opened
it from rofi each time, and read the prompts, the renderer's sandbox, the
tsuku notice, a 330-message conversation, the tool-check page with niwa
missing and too old, and the process list after each close. The notes sit
outside the repository. What's left is a documentation change, and the
technical problem is how to lay those notes down so they can be checked.

Two files change. `desktop/test/walks-v0.6.0.md` is new. Earlier results
files (`walks-v0.5.0.md`, `walks-v0.4.1.md`) set its shape: a `## Release`
digest table, a `## Ubuntu 24.04` section of setup prose then one result line
per sub-clause, a clause-by-clause section quoting each Evidence clause, and
`## Defects`. FV9 needs that shape stretched in three places it hasn't been
before. Each install route has to show what it asked in order beside what
its guide lists, so a reader can judge "asked for exactly what the steps
say". Routes and a whole system the owner cut (apt and Homebrew on
2026-12-17; macOS, and the .dmg with it, on 2026-12-16) need a value that
isn't held, not held or not walked. And two of the three defects are
tsuku's (tsuku#2871 and tsuku#2872, beside bunki#160), which
`app-walks.md`'s privacy rule doesn't allow linking today, since it allows
`github.com` links only to bunki's own issues and pull requests.

`desktop/test/app-walks.md` is the walk procedure. It holds J1 to J5 for
FV10 and FV15, names no release, and treats installing as setup rather than
a walked step. FV9 walks the install itself, so it needs its own section,
J6, with sub-clauses J6a to J6f, plus a fourth result value and a wider link
rule. Every addition has to name no version number of bunki or any tool, so
the section still fits any release; the toolkit minimums stay in
`docs/install/`, which J6 points to.

The PRD's requirements this design answers, stated here so the design
stands alone:

- The results file names the release, gives GitHub's sha256 for the
  tarball, the .deb, `install.sh` and `checksums.txt`, and says how each
  route checked its download (R1). Its setup names the machine, the display,
  the AppArmor sysctl and every tool's version, writing "not read" for any
  fact the walk didn't read (R2), how rofi stood in for the app grid (R3),
  and the reset between routes and the sudo password setting (R4).
- One line per walked route, J6a tsuku, J6b the .deb, J6c the install
  script, gives the command, the prompts in order with the answers, the
  guide's prompts, unlisted output and the opening time. A route holds only
  when every question it asked is one its guide lists. The tsuku line says
  no sudo ran and quotes the notice (R5). The .deb and script lines give
  four sandbox readings (no `--no-sandbox`, broker present, `Seccomp` 2, own
  namespaces); the tsuku line ties `--no-sandbox` to the sysctl (R6).
- J6d records the session list in bunki's own window and a conversation of
  at least 300 numbered messages scrolled first to last (R7). J6e records
  the tool-check page's niwa row with niwa missing and with an older niwa,
  and no bunki-core running (R8). J6f gives a close time and a no-process
  span of at least 2 seconds, sampled every half second, per route (R9).
- A clause section quotes the six Evidence clauses word for word, each with
  an Ubuntu line resting on named sub-clauses and a macOS line reading cut
  by the owner, 2026-12-16 (R10). apt and Homebrew read cut by the owner,
  2026-12-17, and the file notes their guides still say publishing is off
  (R11).
- `app-walks.md` gains J6 with actions, readings, expected sights and a
  result line per sub-clause, pointing to `docs/install/`, naming FV9 in
  its title and intro and no version number (R12); a fourth result value,
  `cut by the owner`, with the decision's date (R13); and a link rule that
  allows tsukumogami's public repositories (R15).
- The three defects are linked from the lines that mention their output and
  listed under `## Defects`, each filed for this walk and changing no
  verdict; the VM's needrestart scan is named as the VM's (R14). The
  results file has the four headings in order and lands in one docs pull
  request with the `app-walks.md` change and the chain's documents (R16).
- Only `.md` files under `docs/` and `desktop/test/` change (R17), and
  nothing committed holds a private name, a session id, a home path, the
  VM's user name, a token, a screenshot or a `wip/` reference; the results
  file says its times are UTC (R18).

## Decision Drivers

- A reviewer reads the results file side by side with the earlier walks, so
  it keeps their headings, line grammar and tone.
- Every verdict has to be checkable on the page: the guide's prompts sit
  next to what was asked, and each clause line names the sub-clauses it
  rests on.
- The owner's cuts must never read as failures or as gaps the walker left.
- `app-walks.md` stays release-free and the install guides stay the one
  source of route steps and toolkit minimums.
- Nothing private reaches a public repository: the VM's user name and home
  paths in the notes are rewritten as `~/` paths or dropped.
- The change is docs only, so CI checks nothing in it beyond the pull
  request body; the privacy and version greps are run by hand before the
  pull request opens.

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
