# Install bunki from the apt repository

bunki's apt repository serves the same package each
[bunki release](https://github.com/tsukumogami/bunki/releases/) carries,
byte for byte, signed with the repository's own key. Once you've added the
key and the source, `sudo apt install bunki` installs it and
`sudo apt upgrade` takes each later release. bunki installed this way is the
same as [the .deb](deb.md): it lives under `/opt/bunki`, has an entry in the
app grid, and runs with Chromium's sandbox.

The repository only goes live once the project's owner switches publishing on
(the `APT_PUBLISH` setting in the release workflow). Until then there's no
repository to add, and `<address>` below has no real value yet: install
[the .deb](deb.md) or use [the install script](install-script.md) instead.
Once it's live, this page gives the address in place of `<address>`.
Prereleases never reach the repository; it offers only the latest final
release.

The recommended route is [the install script](install-script.md), which also
installs niwa, koto, shirabe and the shirabe plugin. This one installs bunki
alone.

## Supported systems

Ubuntu 24.04 desktop on x86-64.

## What bunki needs

bunki starts nothing until it finds each of these tools, at this version or
later. These are the minimums the app's `toolkit-minimums` file records:

| Tool | Minimum |
|------|---------|
| niwa | 0.71.0 |
| koto | 0.56.0 |
| shirabe | 0.66.0 |
| Claude Code (`claude`) | 2.1.183 |

If one is missing or older, bunki opens a page naming it and the version it
needs.

### Installing the tools

This route installs bunki alone, so the tools and the plugin are yours to
install. niwa, koto and shirabe each have an installer that also updates them.
Run the ones you need in a terminal:

```bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh
curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash
```

They install into `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin`, which
bunki searches whether or not your shell does. Each installer also adds a line
to your shell startup files;
[the install script's guide](install-script.md#what-the-script-changes) lists
which ones. For Claude Code, follow
[its setup page](https://docs.anthropic.com/en/docs/claude-code/setup). If
bunki is showing its tool-check page, press **Check again** once they're in;
there's no need to restart it.

### The shirabe plugin for Claude Code

A session runs shirabe's skills through shirabe's Claude Code plugin, and
installing the `shirabe` program doesn't add it. bunki's check looks for the
plugin too: without it, bunki shows its tool-check page, which names the
plugin and gives the two commands below, and starts nothing. Add the plugin
once, in a terminal:

```bash
claude plugin marketplace add "tsukumogami/shirabe" --scope user
claude plugin install shirabe@shirabe --scope user
```

The first command registers shirabe's plugin marketplace from GitHub. The
second installs the plugin for your user, which is the install bunki reads.
shirabe's own README installs it for one project with `--scope project`;
bunki's sessions start in many workspaces, so install it for your user
instead. Then open bunki, or press **Check again** if its tool-check page is
open.

## Install

Run these in a terminal, in this order:

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL <address>/bunki-archive-keyring.gpg | sudo tee /etc/apt/keyrings/bunki-archive-keyring.gpg > /dev/null
echo "deb [signed-by=/etc/apt/keyrings/bunki-archive-keyring.gpg arch=amd64] <address> stable main" | sudo tee /etc/apt/sources.list.d/bunki.list
sudo apt update
sudo apt install bunki
```

The first line makes the folder apt keeps added keys in. The second fetches
the repository's public key over HTTPS and saves it there. The third adds the
repository as a source that apt trusts only when it's signed with that key,
for amd64 only. The last two read the repository and install bunki.

You'll see, in this order:

1. **Your password.** `sudo` asks for it (`[sudo] password for <you>:`) the
   first time a command needs it, which is when you add the key. Type it and
   press Enter; nothing shows as you type. sudo remembers it for a few
   minutes, so adding the source and installing usually don't ask again; if
   you take longer, sudo asks again at that step.
2. **A yes-or-no confirmation, sometimes.** If bunki needs libraries your
   system doesn't have yet, `sudo apt install bunki` lists them and asks
   `Do you want to continue? [Y/n]`. Press Enter to accept. On a default
   Ubuntu 24.04 desktop they're usually there already and apt doesn't ask.

If `sudo apt update` prints a line starting `W:` or `E:` that names bunki's
address and a signature, the key you added doesn't match the one the
repository is signed with. Don't go on; see
[When the key changes](#when-the-key-changes).

## Open bunki

Open bunki from the app grid (Show Apps, then search for `bunki`). A bunki
window opens and asks "Which workspace should this window show?".

- If niwa already has workspaces, each one is a button. Press the one you want.
- On a computer where niwa has none yet, the window says
  "niwa lists no workspaces yet." The install worked; there's just nothing to
  list. Press **Make a workspace**. The README's
  [Start your first task](../../README.md#start-your-first-task) goes through
  the form that opens.

If the window says "Claude Code may not be signed in.", you can carry on: the
check behind it can be wrong, and it takes nothing away. If a session doesn't
start, or says it isn't signed in, run `claude auth login` in a terminal, then
press **Check again**.

Once you've chosen a workspace, the window shows its session list. Starting the
first session in a workspace you've just made opens a window on that workspace,
with the session listed.

## Upgrade

```bash
sudo apt update
sudo apt install --only-upgrade bunki
```

This upgrades bunki alone. `sudo` asks for your password. If bunki's newer
version needs libraries your system doesn't have yet, apt lists them and asks
`Do you want to continue? [Y/n]`; press Enter. If bunki is already the newest
version, apt says `bunki is already the newest version` and changes nothing.

`sudo apt upgrade` takes bunki's newer version too, but along with every other
package that has one, which on a system that hasn't been updated lately can
be a long list, a new kernel among it, and a restart afterwards.

## When the key changes

The repository's key has an expiry date, and the owner replaces or extends it
before then. Either way you need the new public key, since the one you saved
holds the old expiry. Once the key changes, `sudo apt update` prints a `W:`
or `E:` line naming bunki's address and the signature (`EXPKEYSIG` for an
expired key, `NO_PUBKEY` for a new one) and apt offers no newer bunki.

Fetch the key again over the old file, then read the repository again:

```bash
curl -fsSL <address>/bunki-archive-keyring.gpg | sudo tee /etc/apt/keyrings/bunki-archive-keyring.gpg > /dev/null
sudo apt update
```

`sudo` asks for your password. The source file stays as it is.

## Uninstall

1. Close bunki's window.
2. Remove the package. `sudo` asks for your password, and apt asks
   `Do you want to continue? [Y/n]`; press Enter:

   ```bash
   sudo apt remove bunki
   ```

   This removes `/opt/bunki`, the app-grid entry and the AppArmor profile.

3. To stop apt reading bunki's repository, remove the source and the key:

   ```bash
   sudo rm /etc/apt/sources.list.d/bunki.list /etc/apt/keyrings/bunki-archive-keyring.gpg
   sudo apt update
   ```

## Where bunki keeps its files

Removing the package leaves bunki's own data in `~/.config/bunki` (inside
`$XDG_CONFIG_HOME` when you've set it). Delete that folder if you want
nothing from bunki left:

```bash
rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/bunki"
```
