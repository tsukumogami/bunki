# Walk: sessions started from a terminal, and sessions outliving bunki

`scripts/hand-run.sh` now covers this walk's six steps: starting a session with `niwa dispatch`, building and starting bunki-core, reading the session in bunki and messaging it, stopping bunki-core, messaging the session with `niwa retask` while bunki-core is stopped, and removing the session. An agent session runs it before a release, and it writes what came of it to `docs/window-hand-run.md`. Two things differ. Here a terminal with no parent session starts it, there an agent session niwa dispatched. And here the dispatch is a plain one, while the command dispatches the way bunki does, with bunki's plugin, so a session without that plugin is still only tried by this walk. The procedure and the record below stay as they were.

You can use the window and your terminal on the same machine, and neither should lock you in or out. That rests on two things staying true:

- A session you start from a terminal with `niwa dispatch` shows in the window and can be driven there.
- With the window closed or bunki-core stopped, every session keeps going and can be driven from a terminal.

`TestEndToEndTerminalSession` in `core/cmd/bunki-core/terminal_test.go` checks bunki's side of both in CI. It runs against the built bunki-core and the fixture's fake niwa and koto. CI can't start a real Claude Code session, so the test stands in for what niwa and the harness leave behind for a dispatched session: a live process, its status record, its conversation record and niwa's listing row. Three things only a real session can show are left to this walk, which is run by hand, and to the command above:

- a real `niwa dispatch` starting the session;
- the session replying to a message bunki sends;
- the session answering a `niwa retask` after bunki-core has stopped.

## Known limits

The walk doesn't cover these two, and neither does the test. They're how bunki works today, not defects this walk looks for.

- The permission card only covers sessions bunki started. Its permission hook rides on the plugin bunki passes to the tasks it launches, so a session started from a terminal asks for permission in its own terminal. Its conversation shows the hand-off notice.
- A Claude Code session started without niwa isn't listed. bunki's list comes from `niwa sessions --json`, and niwa only knows the sessions it dispatched.

## Procedure

Use a workspace that bunki didn't start the session in. A small one is enough, such as a workspace with a single repository. Run each command from a terminal whose environment carries only your login shell's `PATH`, so niwa sees no parent session:

```bash
LPATH=$(env -i HOME="$HOME" SHELL=/bin/zsh /bin/zsh -l -i -c 'printf %s "$PATH"' | tail -1)
term() { env -i HOME="$HOME" USER="$USER" SHELL=/bin/zsh TERM=xterm LANG=en_US.UTF-8 PATH="$LPATH" "$@"; }
```

1. Start a session from that workspace's folder. Use a prompt that needs no tools and gives replies you can check:

   ```bash
   term niwa dispatch --detach --json --name walk-terminal -- \
     'Do not use any tools. Reply with exactly: READY. For each later message, reply with exactly GOT followed by a space and the message text.'
   ```

   Note the `dispatch_id` and `session_id` it prints.

2. Build bunki-core from the commit under test. Start it as the desktop app does, with its own data directory, which must be mode 0700, and its standard input held open:

   ```bash
   go build -o /tmp/walk/bunki-core ./core/cmd/bunki-core
   mkdir -m 700 /tmp/walk/data && mkfifo /tmp/walk/core.in
   term /tmp/walk/bunki-core --port 0 --data-dir /tmp/walk/data --exit-with-stdin </tmp/walk/core.in >/tmp/walk/core.out &
   exec 9>/tmp/walk/core.in
   ```

   Exchange the start code from the printed link for a credential with `POST /api/session`.

3. With bunki-core running, check that:
   - `GET /api/tasks` lists the session under its `dispatch_id`, marked `your_turn` once it has answered;
   - `GET /api/tasks/{id}/conversation` answers `ok` with the prompt and the reply;
   - `GET /api/tasks/{id}/steps` answers (`none` for a session that runs no workflow);
   - `GET /api/tasks/{id}/needs` answers `ok`.

   Then send `PING` with `POST /api/tasks/{id}/messages`, body `{"text":"PING","mode":"now"}`. It should answer `delivered`, and `GOT PING` should show in bunki's conversation.

4. Close bunki-core's standard input with `exec 9>&-`, as the app's quit does. bunki-core should exit 0 within 3 seconds and leave no process behind.

5. The session's process should still be running: its pid is the `<pid>.json` under `~/.claude/sessions/` whose `sessionId` is the session's. From the terminal, run `term niwa retask --json -- <session_id> PONG` from the workspace folder. It should answer with a `niwa.retask/v1` document, and the session's conversation record should gain `GOT PONG`.

6. Remove the session with `term niwa cleanup --json -- <session_id>` from the workspace folder.

## Record

### 2026-12-21, macOS

macOS 27.0 on Apple Silicon. niwa 0.65.0, koto 0.58.0 and Claude Code 2.1.353, all from the login shell's `PATH`. bunki-core was built from `main` at 6809b58. The installed bunki app was running on port 7471 the whole time and wasn't touched. Steps 1 to 5 held:

- `niwa dispatch` from the terminal started session `64a43497` in a one-repository workspace.
- bunki-core listed it under its dispatch id, in the right workspace, marked `your_turn`. It served the conversation (`ok`, the prompt and the replies), the step (`none`, since the session runs no workflow) and the needs (`ok`, none).
- The message sent through bunki answered `delivered`. The session's reply showed in bunki's conversation as a closing item about two seconds later.
- Closing bunki-core's standard input made it exit 0 at once, and no bunki-core process was left. The session's process was still running and idle.
- `niwa retask` from the terminal answered with a `niwa.retask/v1` document, and the session replied one second later.
- Step 6 wasn't run from the terminal. It was tried from an agent session instead, and niwa refused it with `unbound-session`, since `niwa cleanup` takes only a caller it can place. The session was left for a person to remove.

`niwa retask` stops the session's process and resumes it with the message (`stopped_first: true`). So the session id stays the same across a message while the harness pid changes. "Keeps running" means the session stays live and answers, not that one process lives on. The same result is posted on bunki#201.
