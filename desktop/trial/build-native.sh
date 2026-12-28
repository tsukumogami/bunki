#!/usr/bin/env bash
# Builds the trial's add-on and helper for one architecture into
# build/trial/<arch>/. It takes the headers that come with the Node running
# it, so it installs nothing.
#
# Usage: trial/build-native.sh <arm64|x64>
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
  arm64) arch=arm64 ;;
  x64) arch=x86_64 ;;
  *)
    echo "usage: trial/build-native.sh <arm64|x64>" >&2
    exit 2
    ;;
esac
out="build/trial/$1"
mkdir -p "$out"
include=$(node -p 'require("node:path").join(require("node:fs").realpathSync(process.execPath), "../../include/node")')
test -f "$include/node_api.h"
flags=(-arch "$arch" -mmacosx-version-min=15.0 -fobjc-arc -Wall -Wextra -Wno-unused-parameter -Werror -framework Foundation -framework UserNotifications)
clang "${flags[@]}" -DNAPI_VERSION=8 -I "$include" -bundle -undefined dynamic_lookup -o "$out/notify-status.node" trial/addon.m
clang "${flags[@]}" -o "$out/notify-status-helper" trial/helper.m
for file in "$out/notify-status.node" "$out/notify-status-helper"; do
  test "$(lipo -archs "$file")" = "$arch"
done
