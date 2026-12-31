# Window hand run

Written by scripts/hand-run.sh. Only a `waived` block is added by hand.

- date: 2026-12-31T12:29:20Z
- bunki: 0.17.0
- bunki commit: f2a65ae9664ef85787e16c82993e56b222ed4955
- niwa: 0.76.1
- koto: 0.66.0
- shirabe: 0.85.0
- claude code: 2.1.358
- removal: removed

The question left to the terminal was ended by this run itself, with niwa retask and the text NEXT. bunki had no part in that.
The removal had to wait for a program that was still using the session's instance.

## Commands

Each niwa command the run gave, or asked its bunki-core to run, once. What names a folder, a session or a text of its own has a placeholder.

- `niwa authority check --json --session <session id> -C <folder>`
- `niwa workspace list --json`
- `niwa --version`
- `niwa sessions --json`
- `niwa lineage list --json`
- `niwa dispatch --detach --json --interactive --keep-alive=false --permission-mode default --environment - --model opus --name <session name> -- <first prompt>`
- `niwa retask --json -- <session id> NEXT`
- `niwa retask --json -- <session id> RUN 1`
- `niwa retask --json -- <session id> PING1`
- `niwa retask --json -- <session id> RUN 2`
- `niwa retask --json -- <session id> PING2`
- `niwa retask --json -- <session id> RUN 3`
- `niwa retask --json --interrupt -- <session id> PING3`
- `niwa retask --json -- <session id> RUN 4`
- `niwa retask --json -- <session id> PING4`
- `niwa retask --json -- <session id> PONG`
- `niwa stop --json -- <session id>`
- `niwa cleanup --json -- <session id>`

## Results

- start-a-session: pass
- see-workspace-sessions: pass
- answer-a-question: pass
- answer-in-the-terminal: pass
- choose-how-it-runs: pass
- tell-session-state: pass
- answer-a-permission-request: pass
- hold-a-message: pass
- send-a-message: pass
- read-a-conversation: pass
- interrupt-a-session: pass
- decline-with-a-message: pass
- follow-workflow-steps: pass
- keep-sessions-after-quitting: pass
