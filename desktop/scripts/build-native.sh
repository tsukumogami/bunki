#!/usr/bin/env bash
# Builds bunki's native part for macOS, native/mac-notify.m, for one
# architecture into build/native/<arch>/mac-notify.node, where
# electron-builder.yml takes it from. The package:mac:<arch> npm scripts run it
# before they package. It needs clang (Apple's command line tools) and the
# headers that come with the Node running it, and installs nothing.
#
# With stand-in it builds the part for this Mac into
# build/native/stand-in/mac-notify.node, answering as its environment says
# instead of asking macOS, for test/macnotify.test.mjs.
#
# Usage: scripts/build-native.sh <arm64|x64|stand-in>
set -euo pipefail
cd "$(dirname "$0")/.."
flags=()
case "${1:-}" in
  arm64) mach=arm64 ;;
  x64) mach=x86_64 ;;
  stand-in)
    mach=$(uname -m)
    flags=(-DBUNKI_STAND_IN)
    ;;
  *)
    echo "usage: scripts/build-native.sh <arm64|x64|stand-in>" >&2
    exit 2
    ;;
esac
include=$(node -p 'require("node:path").join(require("node:fs").realpathSync(process.execPath), "../../include/node")')
if [ ! -f "$include/node_api.h" ]; then
  echo "build-native: this Node has no headers at $include; use one installed from nodejs.org or by setup-node" >&2
  exit 1
fi
out="build/native/$1"
mkdir -p "$out"
clang -arch "$mach" -mmacosx-version-min=15.0 -O2 -fobjc-arc -Wall -Wextra -Wno-unused-parameter -Werror \
  ${flags[@]+"${flags[@]}"} -DNAPI_VERSION=8 -I "$include" \
  -framework Foundation -framework UserNotifications \
  -bundle -undefined dynamic_lookup -o "$out/mac-notify.node" native/mac-notify.m
