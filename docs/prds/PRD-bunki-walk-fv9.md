---
schema: prd/v1
status: In Progress
problem: |
  The reviewer deciding whether FV9 of bunki's first-version roadmap holds
  has no record of v0.6.0 installed by each written route on Ubuntu 24.04
  and opened from the launcher. The walk was done on 2026-12-17, but its
  notes sit outside the repository, and nothing there tells the owner's
  cuts (apt, Homebrew, macOS) apart from failures.
goals: |
  The repository holds one results file for the v0.6.0 FV9 walk, quoting
  each Evidence clause with an Ubuntu line and a macOS line, showing what
  each walked route asked beside what its guide says, marking the cut
  routes as cut by the owner, and linking every defect, plus a release-free
  procedure a later walker can repeat.
absorbed:
  - docs/briefs/BRIEF-bunki-walk-fv9.md
---

# PRD: bunki FV9 walk on v0.6.0

## Status

In Progress

Absorbed [BRIEF-bunki-walk-fv9](docs/briefs/BRIEF-bunki-walk-fv9.md); carried in Absorbed Brief.

## Absorbed Brief

The brief framed this as a gap in the record rather than in the product:
v0.6.0 was installed by each walked route on Ubuntu 24.04 and checked
against every FV9 Evidence clause, but the notes sit outside the
repository, so FV9 can't be closed or kept open on evidence. The outcome
it set: a reviewer who wasn't at the desktop reads one results file and
calls FV9 on Ubuntu clause by clause, telling the owner's cuts from
failures, with every defect leading to its issue. Its three journeys, the
owner calling FV9, a walker repeating a route and a maintainer following a
defect to its issue, are the User Stories below; its boundary, record the
three walked routes and mark apt, Homebrew, the .dmg and macOS as cut,
fixing nothing and changing no guide or package, is the Requirements and
Out of Scope below.

## Problem Statement

FV9 of bunki's first-version roadmap says a person installs bunki Desktop on
macOS or Ubuntu from an unsigned package and opens it from the launcher. Its
Evidence has six clauses:

> "A reviewer, on a Mac and on an Ubuntu 24.04 machine that didn't build the
> package, each with the four tools installed, downloads it, installs it by
> the written steps, and is asked for exactly what the steps say."

> "The reviewer does that once by each route its system has: tsuku, the
> .deb, apt and the install script on Ubuntu; tsuku, Homebrew, the install
> script and the .dmg on macOS. After each, bunki is in the launcher and
> opens from it. The tsuku route is the one command, with no sudo and no
> other terminal step."

> "On Ubuntu 24.04, the reviewer sees the app's renderer running sandboxed
> after the .deb, apt and install-script installs, and sees the notice at
> the end of the tsuku install."

> "The reviewer opens the app from the launcher, not a terminal, sees their
> tasks in its own window, opens a task whose conversation runs to several
> hundred messages, scrolls from its first message to its last, and sees
> every message drawn."

> "With niwa taken off the machine's path, and again with a niwa older than
> the stated minimum, the reviewer opens the app and sees it name the tool
> and what is needed, and start nothing."

> "The reviewer closes the window and sees no bunki process left running."

CI checks each package on hosted runners, against proxies and stand-ins,
with passwordless sudo and no launcher a person picks from. The install
guides under `docs/install/` list every prompt, but nobody has recorded a
released package installed by them and compared what was asked with what
was written.

On 2026-12-17 a walker did that on Ubuntu 24.04 against v0.6.0, by the tsuku
route, the .deb and the install script, and checked every clause. The notes
from that walk sit outside the repository, where the reviewer can't read them
and a later walker can't repeat them.

The roadmap has also narrowed since FV9 was written. The owner cut apt and
Homebrew from the first version on 2026-12-17, and cut macOS walks from this
roadmap on 2026-12-16, which takes the .dmg and every macOS route with them.
A record that leaves those blank, or calls them not held, would misstate why
they're missing. And `docs/install/apt.md` and `docs/install/homebrew.md`
still say only that publishing is off until the owner switches it on, so the
record is the place a reader learns of the cut.

## Goals

- A reviewer who wasn't at the desktop decides from one results file,
  clause by clause, whether FV9 holds on Ubuntu, without asking the walker.
- Each walked route shows what it asked, in order, beside what its guide
  says it asks, so "asked for exactly what the steps say" is judged on the
  page.
- The cut routes and macOS read as cut by the owner, with the date of the
  decision, and never as not held or not walked.
- Output a guide doesn't list, which asks the person for nothing, reads as
  a linked defect rather than as a change to the verdict.
- A later walker finds a release-free procedure for the FV9 walk and can
  repeat any route against a newer package.

## User Stories

- As the roadmap's owner deciding whether FV9 is done for the first
  version, I want each Evidence clause quoted with an Ubuntu line and a
  macOS line, so that I can close or keep open FV9 from the file alone.
- As a walker checking a later release on Ubuntu, I want the reset between
  routes, the launcher used and how the sandbox, the notice and the close
  were read written down without a release number, so that I can repeat
  the tsuku, .deb or install-script route the same way.
- As a bunki or tsuku maintainer, I want each line that mentions unlisted
  output to link its issue in the repository it belongs to, so that I can
  pick up the defect from the symptom the walk saw.

## Requirements

A route line is one result line per install route. A clause line is the
Ubuntu or macOS line under a quoted Evidence clause. "The setup" is the
setup paragraphs under the results file's `## Ubuntu 24.04` heading, before
its result lines. The procedure's sub-clauses are J6a to J6f, defined in
R12, and the results file's route and check lines use those names. "No
bunki process" means `ps` shows no process whose command is `bunki` or
`bunki-core`, leaving out `bunki-core hook` processes, which belong to a
task's session.

### Functional

- **R1. Release named.** The results file names v0.6.0, its publication
  time, and a digest table giving GitHub's sha256 for each asset the walk
  installed or ran (`bunki-0.6.0-linux-x64.tar.gz`, `bunki_0.6.0_amd64.deb`,
  `install.sh`) and for `checksums.txt`. It says how each route checked its
  download: tsuku against `checksums.txt` itself, the .deb by
  `sha256sum --check --ignore-missing checksums.txt` printing OK, and the
  install script by its own `checked ... against checksums.txt` line.
- **R2. The machine and the tools.** The setup names the VM's Ubuntu point
  release and kernel, the display (Xvfb with openbox), the value of
  `kernel.apparmor_restrict_unprivileged_userns`, and that the VM didn't
  build the package. It gives the version of each of the four tools (niwa,
  koto, shirabe, Claude Code) and of tsuku. Any fact this PRD asks for that
  the walk didn't read, a tool's version included, is written as not read,
  never filled in.
- **R3. Launcher.** The setup says bunki was opened through rofi's
  application list (`rofi -show drun`), started with only a launcher's
  environment (an empty environment with `PATH=/usr/bin:/bin`), because the
  VM has no GNOME app grid, and that the guides' "app grid" step was taken
  that way. Each route line names the entry rofi showed and the time it was
  opened.
- **R4. Reset between routes.** The setup says how the VM was cleared
  before the first route and between routes: no bunki process, the earlier
  package removed (or purged), `~/.config/bunki` removed, and the install
  folders, AppArmor profile and launcher entries checked absent. It says
  how sudo was set to ask for a password for the walk and that it was set
  back afterwards.
- **R5. Route lines.** For each walked route (J6a tsuku, J6b the .deb, J6c
  the install script) the results file has one line,
  `- <sub-clause>, Ubuntu: <held|not held|not walked>. <what was seen>`,
  giving the command run, every question and prompt in the order it came
  and what was answered, the guide's list of prompts for that route beside
  it, any output the guide doesn't list, the launcher entry, and the time
  the window opened. A route reads held only when every question it asked
  is one its guide lists; output the guide doesn't list that asks nothing
  doesn't change that, and output that asks something makes it not held.
  The tsuku line also says no sudo ran and the install command was the only
  terminal step, and quotes the notice it printed beside
  `docs/install/tsuku.md`'s notice.
- **R6. Sandbox and notice.** The .deb and install-script lines each give
  all four readings that showed the renderer sandboxed: no `--no-sandbox` on
  any bunki command line, the zygote or broker process present, the
  renderer's `Seccomp` field reading 2, and the renderer's own user, pid and
  network namespaces. The tsuku line says the renderer ran with
  `--no-sandbox` and that this is what `docs/install/tsuku.md` says the
  route does while `apparmor_restrict_unprivileged_userns` reads `1`.
- **R7. Long conversation.** A J6d line says bunki was opened from the
  launcher and the session list showed in bunki's own window, then names a
  session holding at least 300 numbered messages, how they're numbered, and
  how it was scrolled from the first message to the last (Earlier messages
  pressed until the record's start showed, then scrolled to the end), with
  any DevTools count of items and the missing numbers, or none. It names
  the routes it was checked on, at least one.
- **R8. Missing and too-old niwa.** A J6e line says how niwa was taken off
  the path and that it was checked absent from the login shell's path and
  every folder bunki searches, and how a niwa older than bunki's minimum
  was put in its place, naming that niwa's version. For each case it
  quotes the tool-check page's niwa row (the tool, what was found, the
  minimum) and says no bunki-core process ran. It says niwa was restored
  afterwards, and names the route it was checked on, at least one.
- **R9. No process after close.** A J6f line gives, for each walked route,
  the time the window was closed and the span over which no bunki process
  was found, sampled at least every half second for at least 2 seconds
  after the close.
- **R10. The clauses.** A section quotes each of the six Evidence clauses
  word for word, as the Problem Statement above quotes them, and gives
  under each an Ubuntu line and a macOS line. Each Ubuntu line names the
  sub-clauses it rests on: clauses 1 and 2 rest on J6a, J6b and J6c;
  clause 3 on J6a (the notice), J6b and J6c; clause 4 on J6d; clause 5 on
  J6e; clause 6 on J6f. It reads held when every sub-clause it rests on
  reads held, not held naming each sub-clause that doesn't, and names any
  part of the clause cut by the owner (apt in clauses 2 and 3). Every macOS
  line reads cut by the owner, with the date 2026-12-16.
- **R11. Cuts.** apt and Homebrew each have a route line reading cut by the
  owner with the date 2026-12-17; the .dmg has one reading cut by the owner
  with the date 2026-12-16, as macOS's routes do. None reads not held or
  not walked. The file says `docs/install/apt.md` and
  `docs/install/homebrew.md` still describe publishing as off until the
  owner switches it on.
- **R12. Procedure.** `desktop/test/app-walks.md` gains a J6 section for
  FV9 on Ubuntu, with J6a to J6f. Each sub-clause gives its actions, the
  readings that decide it, its expected sights and its result line, and
  points to `docs/install/` for the route steps and the toolkit minimums
  rather than copying them. Its title and intro name FV9 beside FV10 and
  FV15. The section names no version number of bunki or any tool.
- **R13. Result values.** app-walks.md's result-line rule adds a fourth
  value, `cut by the owner`, for a route or system the roadmap's owner cut,
  given with the date of the decision.
- **R14. Defects linked.** Each line that mentions output a guide doesn't
  list links that output's issue: the install script's debconf frontend
  lines ([bunki#160](https://github.com/tsukumogami/bunki/issues/160)),
  tsuku's "declares no upstream checksum" note that ignores
  `checksum_asset`
  ([tsuku#2871](https://github.com/tsukumogami/tsuku/issues/2871)), and
  tsuku's Linux warnings about the darwin-only `app_bundle` step and a
  missing bin dir
  ([tsuku#2872](https://github.com/tsukumogami/tsuku/issues/2872)). The
  .deb and install-script lines name the needrestart scan as the VM's, not
  bunki's. A `## Defects` section lists the three issues, each saying it
  was filed for this walk and that it changes no FV9 verdict.
- **R15. Link rule.** app-walks.md's privacy rule allows `github.com`
  links to issues and pull requests in tsukumogami's public repositories,
  not only bunki's, so the tsuku issues can be linked.
- **R16. Results home.** The results land in a new
  `desktop/test/walks-v0.6.0.md` with the headings `## Release`,
  `## Ubuntu 24.04`, `## FV9's Evidence, clause by clause` and
  `## Defects`, in that order, in one docs pull request together with the
  app-walks.md change and the documents this chain keeps under `docs/`.

### Non-functional

- **R17. Docs only.** The pull request changes only `.md` files under
  `docs/` and `desktop/test/`.
- **R18. Public record.** Nothing committed or in the pull request body
  names a private repository or a path in one, or holds a session id, a
  home-directory path (`~/` paths are fine), the VM's user name, a token or
  a screenshot, and no committed content references a `wip/` path. The
  results file says once, in its intro, that its times are UTC.

## Acceptance Criteria

Diffs below are against `origin/main` after `git fetch`, taken as
`origin/main...HEAD` on the pull request's branch.

- [ ] The results file names v0.6.0 and its publication time, and its
      digest table has one row each for `bunki-0.6.0-linux-x64.tar.gz`,
      `bunki_0.6.0_amd64.deb`, `install.sh` and `checksums.txt`, each digest
      equal to the one `gh release view v0.6.0 --repo tsukumogami/bunki
      --json assets` gives; it says how each route checked its download
      (R1).
- [ ] The setup names the Ubuntu point release, the kernel, Xvfb with
      openbox, `apparmor_restrict_unprivileged_userns` reading 1, and that
      the VM didn't build the package; it gives a version, or "not read",
      for niwa, koto, shirabe, Claude Code and tsuku (R2).
- [ ] The setup names rofi, the environment it was started with, and why
      rofi stands in for the app grid; each of J6a, J6b and J6c names the
      entry picked and an opening time (R3).
- [ ] The setup describes the reset before the first route and between
      routes, naming the checks for no process, no package, no config
      folder, no profile and no launcher entry, and how sudo asked for a
      password and was set back (R4).
- [ ] J6a, J6b and J6c each exist once, read held, not held or not walked,
      and each gives the command, the prompts in order with the answers,
      the guide's prompts, any unlisted output and the window's opening
      time; a line reading held lists no question its guide doesn't; J6a
      says no sudo ran and the install command was the only terminal step,
      and quotes the notice beside the guide's (R5).
- [ ] J6b and J6c each name all four sandbox readings: no `--no-sandbox`,
      the broker or zygote present, `Seccomp` 2, and the renderer's own
      user, pid and network namespaces; J6a names `--no-sandbox` and ties it
      to the sysctl value and `docs/install/tsuku.md` (R6).
- [ ] J6d says the session list showed in bunki's own window after opening
      from the launcher, names a session of 300 or more numbered messages,
      says how it was scrolled from first to last, gives the missing numbers
      or says none, and names at least one route (R7).
- [ ] J6e quotes the tool-check page's niwa row for the missing case and
      for the too-old case, each naming the tool, what was found and the
      minimum; names the older niwa's version; says niwa was checked absent
      from the login shell's path and bunki's search folders; says no
      bunki-core ran in either case and niwa was restored; and names at
      least one route (R8).
- [ ] J6f gives, for each of J6a, J6b and J6c's routes, a close time and a
      no-process span of at least 2 seconds sampled at least every half
      second (R9).
- [ ] The clause section has six blockquotes, each matching the Problem
      Statement's quote of that clause word for word, each followed by an
      Ubuntu line and a macOS line; each Ubuntu line names the sub-clauses
      R10 maps it to and reads held only if each of them reads held; the
      clause 2 and clause 3 Ubuntu lines name apt as cut by the owner; every
      macOS line reads cut by the owner with 2026-12-16 (R10).
- [ ] The apt and Homebrew route lines each contain "cut by the owner" and
      2026-12-17, and the .dmg's contains "cut by the owner" and
      2026-12-16; no result line or clause line about apt, Homebrew, the
      .dmg or macOS reads not held or not walked; a sentence names
      `docs/install/apt.md` and `docs/install/homebrew.md` and says they
      still describe publishing as off until the owner switches it on (R11).
- [ ] app-walks.md has a J6 section with J6a to J6f, each giving actions,
      readings, expected sights and a result line, with a link to
      `docs/install/`; its title and intro name FV9, FV10 and FV15; and
      `git diff origin/main...HEAD -- desktop/test/app-walks.md | grep -E
      '^\+.*[0-9]+\.[0-9]+\.[0-9]+'` prints nothing (R12).
- [ ] app-walks.md's result-line rule lists `cut by the owner` with the
      decision's date as a fourth value (R13).
- [ ] The J6a line links tsuku#2871 and tsuku#2872, the J6c line links
      bunki#160, and each of those lines names the output its issue is
      about; the J6b and J6c lines name the needrestart scan as the VM's;
      `## Defects` lists the three issues, each saying it was filed for
      this walk and changes no FV9 verdict (R14).
- [ ] app-walks.md's privacy rule allows issue and pull request links in
      tsukumogami's public repositories (R15).
- [ ] `desktop/test/walks-v0.6.0.md` has `## Release`, `## Ubuntu 24.04`,
      `## FV9's Evidence, clause by clause` and `## Defects` in that order,
      and `gh pr list --repo tsukumogami/bunki --head <branch>` shows one
      open pull request carrying it, the app-walks.md change and this
      chain's documents (R16).
- [ ] `git diff --name-only origin/main...HEAD` lists only `.md` files
      under `docs/` and `desktop/test/` (R17).
- [ ] Over the pull request's added lines and its body,
      `grep -nE '/home/|/Users/'`,
      `grep -nE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'`,
      `grep -nE '(ghp|gho|github_pat)_|\bsk-[A-Za-z0-9]{20,}'` and a grep
      for the VM's user name print nothing; no image is added; every
      `github.com/` link points into a tsukumogami public repository;
      `git grep -n 'wip/'` finds nothing outside rule text; and the results
      file's intro says its times are UTC (R18).

## Out of Scope

- Walking apt, Homebrew, the .dmg or any route on macOS: the owner cut
  them, and this record doesn't reopen that.
- Fixing the defects the walk found; each is its own issue.
- Changing the install guides, the packages, the tsuku recipe or tsuku.
- Updating the roadmap or FV9's status there; that's the owner's call
  from this record.
- A second walk, on this release or a later one.
- Any other first-version roadmap feature.
- Merging the pull request, tagging, closing issues or cutting a release.

## Known Limitations

- The VM's display is Xvfb with openbox, not a GNOME session, so the
  launcher is rofi's application list, not the app grid the guides name.
- sudo on the VM is passwordless by default; the walk set it to ask for a
  password so the prompts match a desktop's, which is close to a person's
  machine but not the same.
- The long conversation and the niwa checks were walked on some routes,
  not all three; FV9 asks each once, not once per route.
- The walker is an agent driving the VM; readings of process state come
  from `ps` and `/proc`, and the scroll from screenshots and DevTools.
- The acceptance criteria check that the record says what it must, not
  that what it says is true: the walker's notes stay outside the
  repository. A reviewer who doubts a line repeats that sub-clause from
  the J6 procedure.

## Decisions and Trade-offs

- **Procedure in app-walks.md.** FV10 and FV15 kept their procedure there
  and the results in a per-release file; the FV10 design rejected keeping
  steps only in the results file because a later walker can't repeat them.
  J6 points to `docs/install/` so the guides stay the one source of route
  steps.
- **A fourth result value.** "not walked" would read as a gap the walker
  left. The owner's cuts get their own value, `cut by the owner`, with the
  decision's date.
- **Wider link rule.** Two of the defects are tsuku's. Linking them needs
  app-walks.md's rule to allow tsukumogami's public repositories, not only
  bunki.
- **Unlisted output doesn't change a verdict.** The first clause asks that
  the person be asked for exactly what the steps say. The debconf lines,
  tsuku's note and warnings and the VM's needrestart scan ask nothing, so
  they're defects or the VM's own output, linked or named, not failures.
- **No invented versions.** The walk's notes don't hold koto's version;
  the results file reads it or says it wasn't read.
