#!/usr/bin/env bash
# Checks readme-command.sh: it prints the command under the heading asked
# for, and fails on a README that has none there.
#
# Usage: test-readme-command.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/readme-command.XXXXXX")
trap 'rm -rf "$work"' EXIT
status=0

fail() {
  echo "test-readme-command: $*" >&2
  status=1
}

# prints <what> <expected>: the README on stdin gives <expected>.
prints() {
  local got
  cat > "$work/README.md"
  if ! got=$("$here/readme-command.sh" "$work/README.md" "### Ubuntu"); then
    fail "$1: it failed"
  elif [ "$got" != "$2" ]; then
    fail "$1: it printed '$got'"
  fi
}

# refuses <what>: the README on stdin has no command.
refuses() {
  local got code=0
  cat > "$work/README.md"
  got=$("$here/readme-command.sh" "$work/README.md" "### Ubuntu" 2> /dev/null) || code=$?
  [ "$code" -eq 1 ] || fail "$1: it exited $code, not 1"
  [ -z "$got" ] || fail "$1: it printed '$got'"
}

prints "the first block under the heading" 'curl one | bash' << 'EOF'
### macOS
```bash
curl other | bash
```
### Ubuntu
Run:
```bash
curl one | bash
```
```bash
curl two | bash
```
EOF

prints "a comment in the block isn't a heading" $'# first\ncurl one | bash' << 'EOF'
### Ubuntu
```bash
# first
curl one | bash
```
EOF

refuses "no such heading" << 'EOF'
### macOS
```bash
curl other | bash
```
EOF

refuses "the command is under the next heading" << 'EOF'
### Ubuntu
Nothing here.
### macOS
```bash
curl other | bash
```
EOF

refuses "an empty block" << 'EOF'
### Ubuntu
```bash

```
EOF

refuses "a block that never ends" << 'EOF'
### Ubuntu
```bash
curl one | bash
EOF

refuses "an empty README" < /dev/null

[ "$status" -ne 0 ] || echo "test-readme-command: every check passed"
exit "$status"
