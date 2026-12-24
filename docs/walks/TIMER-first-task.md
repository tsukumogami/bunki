# Time a first-task walk

bunki is a desktop app for starting tasks with Claude Code, an AI coding tool, and following them. Its README says a newcomer can install it and start a first task. You're going to watch one person try, on a clean computer, and time them.

You're the **timer**. The other person is the **walker**. Follow this page from top to bottom. When you're done you send back one thing: the [record](#8-fill-in-the-record) at the end, filled in. Don't show the walker this page.

Read this as a web page, on GitHub, not as a plain text file: some of the commands are only right when copied from the web page.

## 1. What you need

- **A walker** who has never installed or used bunki and didn't write its README. After one walk they've installed bunki, so they can't do another: a walk on Ubuntu and a walk on macOS take two walkers.
- **You.** Anyone can be the timer, and the same timer can do both walks.
- **The walker's Claude Code account.** The walk uses it for one small request: Claude Code reads one file and answers in three sentences.
- **A computer to walk on**, described in the next step, with an internet connection.
- **A second computer** for you, to read this page, check links and keep notes, and a stopwatch. A phone will do for the stopwatch.
- **About an hour**, once the walk's computer is set up. The walk is meant to take under fifteen minutes and is stopped at thirty. The checks before it take the rest.

Before you go on, copy the blank [record](#8-fill-in-the-record) into a text file on your own computer. You'll fill it in as you go.

## 2. Choose the computer

One walk covers one system, Ubuntu 24.04 or macOS 15. The computer has to be clean, which means it has never had bunki or the tools bunki installs (niwa, koto and shirabe) where the walker's account can reach them.

| System | What counts as clean | Which computers |
|--------|----------------------|-----------------|
| Ubuntu 24.04 desktop | a clean install, or a new virtual machine | x86-64, which means an Intel or AMD processor. A virtual machine on an Apple silicon Mac is normally arm64, which bunki's install doesn't support. |
| macOS 15 | a clean install, or a fresh user account made for the walk | Apple silicon or Intel. A later macOS doesn't count for this walk. |

**Which Macs are tested.** Every bunki release has a build for Apple silicon and one for Intel, so either kind works for a walk. bunki's automatic tests run the install on Apple silicon only. On an Intel Mac, write down anything odd, however small.

**If you use a fresh user account on a Mac**, log every other account out first; switching users isn't enough. A bunki left open in another account stops this one from starting.

Then get the computer ready, in the account the walker will use:

1. Install git and curl. On Ubuntu, run `sudo apt-get update && sudo apt-get install -y git curl`. macOS has curl; for git, run `xcode-select --install` and wait until the window it opens says the software was installed. If it says the tools are already installed, there's nothing to wait for. If it asks for an administrator's name and password, the Mac's owner has to type them.
2. Install Claude Code, version 2.1.183 or later, from [its setup page](https://docs.anthropic.com/en/docs/claude-code/setup).
3. Close the terminal and open a new one, then have the walker sign in to Claude Code with `claude auth login`. The walker has to be there for this.
4. On Ubuntu, make sure the walker knows the computer's administrator password. The install asks for it.

The walker can take a break now, while you check the computer and open the links.

## 3. Check the computer

Open a terminal in the walker's account (on a Mac, the app called Terminal). Run each command in the table for your system and compare what it prints. To copy the commands, open this page in a private window of the browser on the computer you're checking, so the browser doesn't suggest it to the walker later.

- **A row that starts with "No bunki", "No tool" or "No plugin" doesn't match:** the computer isn't clean. Don't walk on it. Use another one, or another fresh account or virtual machine. Every account on a Mac sees a bunki in `/Applications` and a tool in `/opt/homebrew/bin` or `/usr/local/bin`, so for those you need another Mac.
- **"The system" doesn't match:** this computer can't be used for this walk. Use one from the table in step 2.
- **"bunki's port is free" doesn't match:** a bunki is still open in some account, and the walker's won't start. Log out every other account, restart the Mac and check again. If it still doesn't match, use another Mac.
- **Any other row doesn't match** (Claude Code, the sign-in, git and curl, an SSH key): put it right if step 2 says how. Otherwise write it in the record and go on.

Describe a difference in your own words. Don't paste what a command printed: it can hold the account's name.

Close the terminal and this page before the walker comes back.

### On Ubuntu 24.04

| What | Command | What it should print |
|------|---------|----------------------|
| The system | `. /etc/os-release; echo "$PRETTY_NAME"; uname -m` | `Ubuntu 24.04` with a patch number, then `x86_64` |
| Claude Code | `claude --version` | 2.1.183 or later |
| Signed in | `claude auth status >/dev/null 2>&1; echo $?` | `0` |
| git and curl | `git --version; curl --version \| head -1` | a version for each |
| No bunki package | `dpkg -s bunki` | that it isn't installed |
| No tools on the path | `bash -lic 'command -v bunki niwa koto shirabe'; echo $?` | nothing, then a number other than `0`; a line with a folder path means a tool is there |
| No tool folders | `ls -d ~/.niwa ~/.koto ~/.shirabe` | "No such file or directory" three times |
| No plugin | `grep -c shirabe ~/.claude/plugins/installed_plugins.json` | `0`, or that the file doesn't exist |
| No SSH key | `ls ~/.ssh` | no key file: nothing, or that the folder doesn't exist. A name starting `id_` is a key; if there is one, write that down |

### On macOS 15

| What | Command | What it should print |
|------|---------|----------------------|
| The system | `sw_vers -productVersion; uname -m` | `15` with a minor number, then `arm64` (Apple silicon) or `x86_64` (Intel) |
| Claude Code | `claude --version` | 2.1.183 or later |
| Signed in | `claude auth status >/dev/null 2>&1; echo $?` | `0` |
| git and curl | `xcode-select -p; git --version; curl --version \| head -1` | a folder, then a version for each |
| No bunki app | `ls -d ~/Applications/bunki.app /Applications/bunki.app` | "No such file or directory" twice |
| bunki's port is free | `nc -z 127.0.0.1 7471; echo $?` | a number other than `0` |
| No tools on the path | `SHELL_SESSIONS_DISABLE=1 zsh -lic 'command -v bunki niwa koto shirabe'; echo $?` | nothing, then a number other than `0`; a line with a folder path means a tool is there |
| No tools in shared folders | `ls /opt/homebrew/bin /usr/local/bin \| grep -E '^(bunki\|niwa\|koto\|shirabe)$'` | none of the four names; a message that a folder doesn't exist is fine |
| No tool folders | `ls -d ~/.niwa ~/.koto ~/.shirabe` | "No such file or directory" three times |
| No plugin | `grep -c shirabe ~/.claude/plugins/installed_plugins.json` | `0`, or that the file doesn't exist |
| No SSH key | `ls ~/.ssh` | no key file: nothing, or that the folder doesn't exist. A name starting `id_` is a key; if there is one, write that down |

## 4. Open the links

Do this on your own computer, so the clean one stays clean.

1. Open the project's page, `https://github.com/tsukumogami/bunki`. The text under the list of files is the README. Under "Status" it names a release, such as bunki 0.10.0.
2. Open `https://github.com/tsukumogami/bunki/releases/latest`. It should show the release the README names, or a later one that differs only in the last number. If it doesn't, or it can't be opened, stop here: the walk can't be done yet. Tell the person who gave you this page.
3. Go back to the README and open every link in it that leads to another page.
4. Open the address in the README's install command, `https://github.com/tsukumogami/bunki/releases/latest/download/install.sh`. It downloads a file. Don't run it, and delete it afterwards. If nothing downloads, stop here too, and tell the person who gave you this page.

Write in the record any link that doesn't open or isn't what the README says.

## 5. Tell the walker the rules

Read these to the walker before the clock starts:

- Start from the project's page on GitHub. Read the README there and do what it says, up to and including "Start your first task".
- Use nothing else: no install guide, no other page of the project, no search. You may follow the README's own link to a tool's setup page if you think you need it.
- Say out loud what you're unsure of.
- I can't help. You can stop whenever you'd give up.

Your own rules:

- Don't help, don't point at the screen and don't answer questions about bunki. When the walker asks something, say "do what you think the page means" and write the question down.
- Read step 6 through before the clock starts, so you know what to watch for.
- Each time the walker chooses between two readings of the page, or does something it doesn't say, that's a **guess**. Write down the step and what they did.
- Write down each **prompt the system shows**: a password request, or a question from the system in a window. On Ubuntu the README names one, the administrator password, which may be asked for more than once. On macOS it names none, so any prompt there matters.

**The task** is the README's own: the plain request under "Start your first task", in a workspace made from `https://github.com/tsukumogami/bunki`. The repository is public, so it needs no GitHub account and no GitHub sign-in.

## 6. Run the clock

Have the walker open `https://github.com/tsukumogami/bunki` on the clean computer. Start the stopwatch when the README is on their screen, and write down the time at each point. Don't stop the clock in between.

| Point | When to write the time |
|-------|------------------------|
| **README opened** (start, 0:00) | the README is on the walker's screen |
| Install finished | the terminal shows the line starting `bunki: next:` and the prompt is back |
| Window open | bunki's window asks "Which workspace should this window show?" |
| Workspace made | the **New session** form is back, with `first-task` chosen under **Workspace** |
| Start pressed | the walker presses **Start** |
| **Running** (stop) | a second window opens for the workspace, its list on the left shows the new session, and the session's mark is Working |

The list draws a mark as a small shape with no word beside it. Working is a ring with an arc turning round it; the arc stands still if the computer has animations turned off. The word itself is at the top of the conversation, which opens beside the list.

A short answer can be in before anyone looks. If the first mark you see is Your turn, a plain filled gold diamond, stop the clock then and write that down. A gold diamond with an exclamation mark in it is a different mark. If it's any other mark, write down its word and the time, keep the clock running, and stop it at Working or Your turn; the walker does what they think the page means.

Also write down how long the walker waited on the machine. There are four waits, so note the clock at the start of each one too:

- from pressing Enter on the install command to the install's end;
- from opening bunki to its window;
- from **Make** to the form coming back;
- from **Start** to Running.

The aim is under fifteen minutes in all, and under five of them waiting.

Once you've stopped the clock, the walk is over. Tell the walker; nobody has to wait for Claude Code's answer.

## 7. When to stop early

Stop the walk at the first of these, and write down which one and the step it happened on:

- thirty minutes have passed;
- the walker says they'd give up here;
- the same step has failed twice;
- the only way on is something the README doesn't give, such as an answer from you.

A walk stopped early is a result, and as useful as a finished one. Don't fix the machine and carry on. Fill in the record as far as the walk got.

## 8. Fill in the record

Copy this into a text file or a message and fill it in. Leave a line empty when there's nothing to say. Put each guess and each prompt in the row of the point the walker was working towards, even if the walk stopped before they reached it.

```markdown
- Date:
- System and version (Ubuntu 24.04 or macOS 15, with the full number):
- Kind of machine (clean install, fresh user account, or virtual machine):
- Processor (x86-64, Apple silicon or Intel Mac) and type of computer:
- Network (Wi-Fi or cable, and its speed if you know it):
- bunki release (the one the latest release page showed in step 4):
- Claude Code version:
- Checks in step 3 that differed:
- README links that didn't open or weren't what the README says:

| Point | Time | Guesses | Prompts the system showed |
|-------|------|---------|---------------------------|
| README opened | 0:00 | | |
| Install finished | | | |
| Window open | | | |
| Workspace made | | | |
| Start pressed | | | |
| Running | | | |

- First mark seen, if it wasn't Working:
- Waiting on the machine: install, window, workspace, Start to Running, and in all:
- Questions the walker asked:
- Anything else odd:
- macOS only: did macOS refuse to open the app as unverified, or ask to confirm it? (yes or no, and its exact words):
- Stopped early, at which step and why:
```

## 9. Send it back

Send the filled-in record to the person who gave you this page, and nothing else: no screenshots, no recordings, no copied terminal output.

It will be published in this project's public repository, so read it through first. It must hold no names, accounts, host names (the computer's own name) or home folder paths (such as `/Users/` or `/home/` followed by a name). Call the two of you "the walker" and "the timer".

Then, if the computer isn't the walker's, have them sign out of Claude Code with `claude auth logout`, and out of their Claude account in the browser. You can delete the user account or virtual machine you made for the walk.
