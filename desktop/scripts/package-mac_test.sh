#!/usr/bin/env bash
# Tests package-mac.sh against a stand-in npm and hdiutil put first on PATH,
# in a scratch copy of desktop/, so it runs on Linux and packages nothing.
#
# The stand-in npm ends each run as the next word queued for it says: ok,
# dmgbuild (the image tool fails) or other (something else fails, with exit
# 7). For dmgbuild it has the installed builder-util, the part of
# electron-builder that starts the tool, run a dmgbuild that fails, and prints
# the error it gets. So an electron-builder upgrade that words that error
# another way fails here, not by quietly ending the repeats. That it's
# dmg-builder that starts the tool through builder-util is checked first. The
# "failedTask=" after the error is typed here: only the warning's text
# depends on it.
#
# Needs npm ci --ignore-scripts in desktop/ first.
#
# Usage: package-mac_test.sh
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
export BUILDER_UTIL="$scripts/../node_modules/builder-util"
if [ ! -d "$BUILDER_UTIL" ]; then
  echo "package-mac_test: builder-util isn't installed; run npm ci --ignore-scripts in desktop/ first" >&2
  exit 1
fi
dmg_builder="$scripts/../node_modules/dmg-builder/out/dmgUtil.js"
if ! grep -q 'path\.resolve(file, "dmgbuild")' "$dmg_builder" || ! grep -q 'exec)(dmgbuild, ' "$dmg_builder"; then
  echo "package-mac_test: dmg-builder no longer starts dmgbuild as this test does; see how it reports a failure now, and match that in package-mac.sh" >&2
  exit 1
fi
work=$(mktemp -d)
work=$(cd "$work" && pwd -P)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/tool"

# A dmgbuild that fails as the real one does when hdiutil create finds the
# image busy, with a % sign added, which an annotation must escape.
cat > "$work/tool/dmgbuild" << 'EOF'
#!/usr/bin/env bash
echo "hdiutil: create failed - Resource busy" >&2
echo "Traceback (most recent call last):" >&2
for line in 1 2 3 4 5; do echo "  File \"core.py\", line $line, in hdiutil" >&2; done
echo "plistlib.InvalidFileException: Invalid file, 100% invalid" >&2
exit 1
EOF

cat > "$work/bin/npm" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
echo "$*" >> "$STATE/npm"
run=$(wc -l < "$STATE/npm" | tr -d ' ')
mkdir -p release
ls -A release > "$STATE/before.$run"
case "$2" in
  package:mac:arm64) arch=arm64 folder=mac-arm64 ;;
  package:mac:x64) arch=x64 folder=mac ;;
esac
name="bunki-$BUNKI_VERSION-macos-$arch"
outcome=$(sed -n "${run}p" "$STATE/outcomes")
mkdir -p "release/$folder"
echo "run $run" > "release/$name.zip"
echo "run $run" > "release/$name.zip.blockmap"
case "$outcome" in
  ok) echo "run $run" > "release/$name.dmg" ;;
  dmgbuild)
    echo half > "release/$name.dmg"
    echo half > "release/.tempabc$name.dmg"
    node -e '
      require(process.env.BUILDER_UTIL).exec(process.argv[1], []).then(
        () => process.exit(9),
        (error) => {
          console.error(`  \u2a2f ${error.message}  failedTask=build stackTrace=${error.stack}`)
          process.exit(1)
        })' "$TOOL"
    ;;
  other)
    echo "  building with dmgbuild-bundle-arm64.tar.gz" >&2
    echo "codesign process failed 1" >&2
    exit 7
    ;;
esac
EOF

# hdiutil info prints $STATE/info, or fails when there's none; the other
# commands are logged, and exit with the code in $STATE/detach-code when there
# is one.
cat > "$work/bin/hdiutil" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [ "$1" = info ]; then
  cat "$STATE/info"
  exit
fi
echo "$*" >> "$STATE/hdiutil"
if [ -s "$STATE/detach-code" ]; then
  exit "$(cat "$STATE/detach-code")"
fi
EOF
chmod +x "$work/tool/dmgbuild" "$work/bin/npm" "$work/bin/hdiutil"
export TOOL="$work/tool/dmgbuild"
export PATH="$work/bin:$PATH"
export BUNKI_VERSION=abc1234

failures=0
fail() {
  echo "FAIL: $case_name: $*" >&2
  if [ -f "$STATE/log" ]; then sed 's/^/  | /' "$STATE/log" >&2; fi
  failures=$((failures + 1))
}

# start <case> <outcome>...: a fresh desktop/ and state folder, and how each
# run of npm ends.
start() {
  case_name=$1
  shift
  export STATE="$work/$case_name.state"
  desktop="$work/$case_name"
  mkdir -p "$STATE" "$desktop/scripts"
  cp "$scripts/package-mac.sh" "$scripts/hdiutil-retry.sh" "$desktop/scripts/"
  : > "$STATE/npm"
  : > "$STATE/hdiutil"
  : > "$STATE/info"
  printf '%s\n' "$@" > "$STATE/outcomes"
}
run() {
  code=0
  "$desktop/scripts/package-mac.sh" "$@" > "$STATE/log" 2>&1 || code=$?
}
# expect <exit code> <runs of npm> <warnings>
expect() {
  local runs warnings
  runs=$(wc -l < "$STATE/npm" | tr -d ' ')
  warnings=$(grep -c '^::warning' "$STATE/log" || true)
  [ "$code" -eq "$1" ] || fail "exit $code, not $1"
  [ "$runs" -eq "$2" ] || fail "npm ran $runs times, not $2"
  [ "$warnings" -eq "$3" ] || fail "$warnings warnings, not $3"
}
# expect_before_second_run <name>...: all that release/ held then, sorted.
expect_before_second_run() {
  if [ "$(cat "$STATE/before.2")" != "$(printf '%s\n' "$@")" ]; then
    fail "before the second run release/ held $(tr '\n' ' ' < "$STATE/before.2")and not $*"
  fi
}

start works ok
run arm64
expect 0 1 0

# The second run starts without anything of the first, and with the other
# architecture's packages still there. The arguments reach both runs.
start fails-once dmgbuild ok
mkdir -p "$desktop/release/mac"
touch "$desktop/release/bunki-abc1234-macos-x64.zip" "$desktop/release/bunki-abc1234-macos-x64.dmg"
run arm64 -c.extraMetadata.version=1.2.3
expect 0 2 1
expect_before_second_run bunki-abc1234-macos-x64.dmg bunki-abc1234-macos-x64.zip mac
if [ "$(cat "$desktop/release/bunki-abc1234-macos-arm64.dmg")" != "run 2" ]; then
  fail "the image isn't the second run's"
fi
if [ "$(sort -u "$STATE/npm")" != "run package:mac:arm64 -- -c.extraMetadata.version=1.2.3" ]; then
  fail "npm was called with: $(cat "$STATE/npm")"
fi
if ! grep -q '^::warning title=dmgbuild failed::[^%]*arm64[^%]*%0A[^%]*Command failed: [^%]*%0Ahdiutil: create failed - Resource busy%0ATraceback (most recent call last):%0Aplistlib.InvalidFileException: Invalid file, 100%25 invalid$' "$STATE/log"; then
  fail "the warning isn't dmgbuild's last lines, each once: $(grep '^::warning' "$STATE/log" || true)"
fi

# The same for Intel, whose app folder has no suffix.
start fails-once-x64 dmgbuild ok
mkdir -p "$desktop/release/mac-arm64"
run x64
expect 0 2 1
expect_before_second_run mac-arm64

start fails-twice dmgbuild dmgbuild ok
run arm64
expect 1 2 1

start other-failure other ok
run arm64
expect 7 1 0

# Another failure in the second run ends with that failure's code.
start then-other dmgbuild other ok
run arm64
expect 7 2 1

# attach <image>...: what hdiutil info says of images attached one per disk
# from disk5 on, laid out as the real one does it.
attach() {
  local disk=5 image
  echo "images          : $#" > "$STATE/info"
  for image in "$@"; do
    {
      echo "================================================"
      echo "image-path      : $image"
      echo "writeable       : true"
      printf '/dev/disk%s\tGUID_partition_scheme\t\n' "$disk"
      printf '/dev/disk%ss1\tApple_HFS\t/Volumes/bunki\n' "$disk"
    } >> "$STATE/info"
    disk=$((disk + 1))
  done
}

# Of the images attached, only this build's is detached, once: not one from
# elsewhere, even of the same name, nor the other architecture's.
start left-attached dmgbuild ok
attach "$work/bunki-abc1234-macos-arm64.dmg" "$desktop/release/.tempabcbunki-abc1234-macos-arm64.dmg" "$desktop/release/bunki-abc1234-macos-x64.dmg"
run arm64
expect 0 2 1
if [ "$(cat "$STATE/hdiutil")" != "detach -force /dev/disk6" ]; then
  fail "hdiutil was called with: $(cat "$STATE/hdiutil")"
fi

# An image that stays attached allows no clean start, so no second run.
start stays-attached dmgbuild ok
attach "$desktop/release/.tempabcbunki-abc1234-macos-arm64.dmg"
echo 1 > "$STATE/detach-code"
run arm64
expect 1 1 0
if ! grep -q "^::error title=dmgbuild failed::What it left couldn't be removed" "$STATE/log"; then
  fail "nothing says why there was no second run"
fi

# Neither does one that can't be looked for.
start info-fails dmgbuild ok
rm "$STATE/info"
run arm64
expect 1 1 0

# Refused before anything runs.
for arguments in "" "arm" "ARM64"; do
  start "refused-${arguments:-nothing}" ok
  # shellcheck disable=SC2086 # the empty one must be no argument at all
  run $arguments
  expect 2 0 0
done
start refused-no-version ok
code=0
BUNKI_VERSION='' "$desktop/scripts/package-mac.sh" arm64 > "$STATE/log" 2>&1 || code=$?
expect 2 0 0

if [ "$failures" -gt 0 ]; then
  echo "package-mac_test: $failures failures" >&2
  exit 1
fi
echo "package-mac_test: all cases pass"
