#!/usr/bin/env bash
# Tests hdiutil-retry.sh, and check-dmg.sh's attach and detach through it,
# against a stand-in hdiutil and a stand-in df put first on PATH, so it runs
# on Linux with no disk image. Each stand-in logs its call and exits with the
# next code queued for it (one code per line in <state>/<subcommand>.codes,
# or df.codes), or 0 once the queue is empty. Exit 16 is what hdiutil returns
# for a busy image. A failing stand-in says why on stderr. The stand-in's info
# prints <state>/info.1, then info.2 and so on, and the last one from then on,
# with the last attach's mount point where they say @mount@; with none it prints
# a line that isn't hdiutil's.
#
# Usage: check-dmg_test.sh
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"
cat > "$work/bin/hdiutil" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
sub=$1
echo "$*" >> "$FAKE_HDIUTIL_STATE/calls"
queue="$FAKE_HDIUTIL_STATE/$sub.codes"
code=0
if [ -s "$queue" ]; then
  code=$(head -n 1 "$queue")
  tail -n +2 "$queue" > "$queue.next"
  mv "$queue.next" "$queue"
fi
if [ "$code" -ne 0 ]; then
  echo "hdiutil: $sub failed - stand-in reason" >&2
elif [ "$sub" = info ]; then
  said=("$FAKE_HDIUTIL_STATE"/info.[0-9])
  if [ -e "${said[0]}" ]; then
    mount=$(cat "$FAKE_HDIUTIL_STATE/mount" 2> /dev/null || true)
    sed "s|@mount@|$mount|" "${said[0]}"
    if [ "${#said[@]}" -gt 1 ]; then
      rm "${said[0]}"
    fi
  else
    echo "stand-in hdiutil info"
  fi
elif [ "$sub" = detach ]; then
  echo '"disk4" ejected.'
elif [ "$sub" = attach ]; then
  while [ "$#" -gt 1 ]; do
    if [ "$1" = -mountpoint ]; then echo "$2" > "$FAKE_HDIUTIL_STATE/mount"; fi
    shift
  done
fi
exit "$code"
EOF
cat > "$work/bin/df" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
echo "df $*" >> "$FAKE_HDIUTIL_STATE/calls"
queue="$FAKE_HDIUTIL_STATE/df.codes"
code=0
if [ -s "$queue" ]; then
  code=$(head -n 1 "$queue")
  tail -n +2 "$queue" > "$queue.next"
  mv "$queue.next" "$queue"
fi
if [ "$code" -ne 0 ]; then
  echo "df: stand-in reason" >&2
else
  echo "stand-in df"
fi
exit "$code"
EOF
chmod +x "$work/bin/hdiutil" "$work/bin/df"
export PATH="$work/bin:$PATH"
# No waiting between tries here; the bound on tries is what's tested.
export HDIUTIL_RETRY_WAIT=0
printf 'not an image\n' > "$work/fake.dmg"

failures=0
fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

# A fresh state folder for each case; queue gives the codes for one
# subcommand.
reset() {
  export FAKE_HDIUTIL_STATE="$work/state.$1"
  mkdir "$FAKE_HDIUTIL_STATE"
  : > "$FAKE_HDIUTIL_STATE/calls"
}
queue() {
  local sub=$1
  shift
  printf '%s\n' "$@" > "$FAKE_HDIUTIL_STATE/$sub.codes"
}
# How often the stand-ins were called: for one subcommand (or df), or in all.
calls() {
  grep -c "^${1:-}" "$FAKE_HDIUTIL_STATE/calls" || true
}
# What a failure for good must leave in $work/err: hdiutil's own words for the
# subcommand, then what hdiutil info and df said, each of them once.
expect_reason() {
  local sub=$1 what=$2 line
  if ! grep -qx "hdiutil: $sub failed - stand-in reason" "$work/err"; then
    fail "$what: hdiutil's own message isn't in the log"
    cat "$work/err" >&2
  fi
  for line in "stand-in hdiutil info" "stand-in df"; do
    if [ "$(grep -cx "$line" "$work/err" || true)" -ne 1 ]; then
      fail "$what: the log doesn't hold '$line' once"
      cat "$work/err" >&2
    fi
  done
}

# check-dmg.sh on an image whose first attach finds it busy. The stand-in
# image holds nothing, so the script still fails, but on the missing
# bunki.app, not on the attach.
reset busy-attach
queue attach 16
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if grep -q "doesn't attach" "$work/err"; then
  fail "check-dmg.sh gave up on an attach that returned exit code 16 (busy) instead of trying again"
  cat "$work/err" >&2
elif [ "$code" -ne 1 ] || ! grep -q "doesn't hold bunki.app" "$work/err"; then
  fail "check-dmg.sh after a busy attach exited $code without reporting the missing bunki.app"
  cat "$work/err" >&2
fi

# check-dmg.sh on an image that is busy for its first two detaches.
reset busy-detach
queue detach 16 16
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if grep -q 'still attached' "$work/err"; then
  fail "check-dmg.sh gave up on a detach that returned exit code 16 (busy) instead of trying again"
  cat "$work/err" >&2
elif [ "$code" -ne 1 ] || ! grep -q "doesn't hold bunki.app" "$work/err"; then
  fail "check-dmg.sh after a busy detach exited $code without reporting the missing bunki.app"
  cat "$work/err" >&2
fi

# check-dmg.sh when hdiutil attach fails for another reason: the script
# says which hdiutil command failed and with what code, and doesn't retry.
reset attach-fails
queue attach 1
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if [ "$code" -ne 1 ] || ! grep -q 'hdiutil attach .* failed with exit 1$' "$work/err"; then
  fail "check-dmg.sh exited $code on a failed attach without naming hdiutil attach and its exit 1"
  cat "$work/err" >&2
fi
if [ "$(calls attach)" -ne 1 ]; then
  fail "a failed attach (exit 1) was tried $(calls attach) times, not once"
fi
expect_reason attach "check-dmg.sh on a failed attach"

# check-dmg.sh when the detach fails for good and the forced one after it
# works: the log says why the first one failed.
reset detach-fails
queue detach 1
out=$("$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err") || true
expect_reason detach "check-dmg.sh on a failed detach"
if grep -q 'still attached' "$work/err" || [ "$(calls detach)" -ne 2 ]; then
  fail "check-dmg.sh after one failed detach didn't force the image off with a second one"
  cat "$work/err" >&2
fi
if [ -n "$out" ]; then
  fail "check-dmg.sh let hdiutil's output through to its own stdout: $out"
fi

# hdiutil-retry.sh passes hdiutil's output through on a first-try success.
reset first-try
out=$("$scripts/hdiutil-retry.sh" info 2> "$work/err") || fail "hdiutil-retry.sh info failed where hdiutil passed"
if [ "$out" != "stand-in hdiutil info" ]; then
  fail "hdiutil-retry.sh info printed '$out', not hdiutil's output"
fi
if [ -s "$work/err" ]; then
  fail "hdiutil-retry.sh printed to stderr on a first-try success"
fi

# Busy twice, then free: three tries and a success.
reset busy-twice
queue detach 16 16
if ! "$scripts/hdiutil-retry.sh" detach /some/mount > /dev/null 2> "$work/err"; then
  fail "hdiutil-retry.sh failed a detach that was busy twice, then succeeded"
  cat "$work/err" >&2
fi
if [ "$(calls detach)" -ne 3 ]; then
  fail "a detach busy twice was tried $(calls detach) times, not 3"
fi

# says writes what the stand-in's info prints at look <n>, laid out as on a
# hosted macOS runner: a system image, then the images given, each as its
# path, its disk and its mount point, "" for one that isn't mounted. IMAGES
# changes how many it says there are.
says() {
  local file="$FAKE_HDIUTIL_STATE/info.$1"
  shift
  {
    printf 'framework       : 683\ndriver          : 683\nimages          : %s\n' "${IMAGES:-$(($# / 3 + 1))}"
    printf '%s\n' ================================================ 'image-path      : /System/a.dmg' 'image-type      : <unknown>'
    printf '/dev/disk3\t\t\n/dev/disk5\tEF57347C\t\n/dev/disk5s1\t41504653\t/System/a\n'
    while [ "$#" -gt 0 ]; do
      printf '%s\n' ================================================ "image-path      : $1" 'image-type      : read/write'
      printf '/dev/%s\tGUID_partition_scheme\t\n/dev/%ss1\t48465300\t%s\n' "$2" "$2" "$3"
      shift 3
    done
  } > "$file"
}
# expect_detach detaches /some/mount, or AT when that's set, with -force when
# FORCE is set, and wants this exit code and these detach calls. Only a success
# may say that the image isn't listed any more.
expect_detach() {
  local what=$1 want=$2 code=0
  shift 2
  "$scripts/hdiutil-retry.sh" detach ${FORCE:+-force} "${AT:-/some/mount}" > /dev/null 2> "$work/err" || code=$?
  if [ "$code" -ne "$want" ] || [ "$(grep '^detach' "$FAKE_HDIUTIL_STATE/calls")" != "$(printf 'detach %s\n' "$@")" ]; then
    fail "$what: exit $code instead of $want, or other detach calls than these: $*"
    cat "$FAKE_HDIUTIL_STATE/calls" "$work/err" >&2
  fi
  if [ "$want" -ne 0 ] && { grep -q 'any more' "$work/err" || ! grep -q "failed with exit $want" "$work/err"; }; then
    fail "$what: stderr doesn't say that it failed, or says that the image is gone"
    cat "$work/err" >&2
  fi
}
ours=(/some/image.dmg disk4)
other=(/some/other.dmg disk40)

# The busy try only unmounted the image: the next one detaches its disk, not
# that of the other image, whose name starts the same way.
reset detach-unmounted
queue detach 16
says 1 "${other[@]}" /other/mount "${ours[@]}" /some/mount
says 2 "${other[@]}" /other/mount "${ours[@]}" ""
expect_detach "a detach whose busy try unmounted the image" 0 /some/mount /dev/disk4

# The same with a mount point that hdiutil info lists by its resolved path, as
# a Mac does for a temporary folder: /private/var/... for /var/...
mkdir "$work/resolved"
ln -s resolved "$work/link"
reset detach-resolved
queue detach 16
says 1 "${ours[@]}" "$(cd "$work/resolved" && pwd -P)"
says 2 "${ours[@]}" ""
AT=$work/link expect_detach "a detach whose mount point is listed by its resolved path" 0 "$work/link" /dev/disk4

# A plain detach never goes on to the disk with -force, also when the mount
# point was detached with it.
reset detach-forced
queue detach 16 16
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" ""
FORCE=yes expect_detach "a forced detach whose busy try unmounted the image" 0 "-force /some/mount" /dev/disk4 /dev/disk4

# While the image is still mounted, a try is the one asked for, force and all.
reset detach-still-mounted
queue detach 16 16
says 1 "${ours[@]}" /some/mount
FORCE=yes expect_detach "a forced detach of an image that stays mounted" 0 "-force /some/mount" "-force /some/mount" "-force /some/mount"

# The same for one listed at its resolved path: still mounted there, though not
# at the place as it was given.
reset detach-still-mounted-resolved
queue detach 16
says 1 "${ours[@]}" "$(cd "$work/resolved" && pwd -P)"
AT=$work/link FORCE=yes expect_detach "a forced detach of an image that stays mounted at its resolved path" 0 "-force $work/link" "-force $work/link"

# A detach that names a device is run again as it is: nothing is mounted at
# that place, so no image is noted.
reset detach-device
queue detach 16
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" ""
AT=/dev/disk4 FORCE=yes expect_detach "a forced detach that names a device" 0 "-force /dev/disk4" "-force /dev/disk4"

# The last try allowed was busy, and took the image off.
reset detach-gone-at-last
queue detach 16 16
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" /some/mount
says 3
HDIUTIL_RETRY_ATTEMPTS=2 expect_detach "a detach whose last busy try took the image off" 0 /some/mount /some/mount

# The busy try took the image off: the next one finds nothing, and that's a
# success. The other image doesn't count as ours.
reset detach-gone
queue detach 16 1
says 1 "${other[@]}" /other/mount "${ours[@]}" /some/mount
says 2 "${other[@]}" /other/mount
expect_detach "a detach whose busy try took the image off" 0 /some/mount /some/mount
if ! grep -q "doesn't list /some/image.dmg any more" "$work/err"; then
  fail "a detach that succeeded because the image was gone didn't say so"
  cat "$work/err" >&2
fi

# The image is still attached after a later try that failed.
reset detach-stays
queue detach 16 1
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" ""
expect_detach "a detach that left the image attached" 1 /some/mount /dev/disk4

# Busy on every try, by disk too.
reset detach-busy
queue detach 16 16 16
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" ""
HDIUTIL_RETRY_ATTEMPTS=3 expect_detach "a detach busy on every try" 16 /some/mount /dev/disk4 /dev/disk4

# A first try that isn't busy fails at once, whether the image is gone or not.
reset detach-first-try
queue detach 1
says 1 "${ours[@]}" /some/mount
says 2
expect_detach "a detach whose first try failed" 1 /some/mount

# No image was mounted there at the start, so nothing shows that one is gone.
reset detach-not-there
queue detach 16 1
says 1 "${other[@]}" /other/mount
expect_detach "a detach with no image at that place" 1 /some/mount /some/mount

# Another image is on the disk after the first try, or only after a try that
# named the disk. It isn't detached, and doesn't show that ours is gone.
reset detach-disk-taken
queue detach 16 1
says 1 "${ours[@]}" /some/mount
says 2 /some/other.dmg disk4 /other/mount
expect_detach "a detach whose disk another image has" 1 /some/mount /some/mount
reset detach-disk-taken-later
queue detach 16 16 1
says 1 "${ours[@]}" /some/mount
says 2 "${ours[@]}" ""
says 3 /some/other.dmg disk4 /other/mount
expect_detach "a detach whose disk another image got between two tries" 1 /some/mount /dev/disk4 /some/mount

# Our image is listed on another disk after the first try, so it isn't gone.
reset detach-other-disk
queue detach 16 1
says 1 "${ours[@]}" /some/mount
says 2 /some/image.dmg disk7 ""
expect_detach "a detach whose image is on another disk now" 1 /some/mount /some/mount

# With no image attached at all, hdiutil info prints these two lines and no
# number of images. After the last try that means the image is gone. Before the
# first one it means that no image is known, so a failure stays one.
none=$'framework       : 704\ndriver          : 704'
reset detach-gone-none-left
queue detach 16 1
says 1 "${ours[@]}" /some/mount
echo "$none" > "$FAKE_HDIUTIL_STATE/info.2"
expect_detach "a detach that took off the only image" 0 /some/mount /some/mount
if ! grep -q "doesn't list /some/image.dmg any more" "$work/err"; then
  fail "a detach that took off the only image didn't say so"
  cat "$work/err" >&2
fi
# An older macOS gives the two numbers with dots.
reset detach-gone-dotted
queue detach 16 1
says 1 "${ours[@]}" /some/mount
printf 'framework       : 624.40.26\ndriver          : 13.0\n' > "$FAKE_HDIUTIL_STATE/info.2"
expect_detach "a detach that took off the only image on an older macOS" 0 /some/mount /some/mount
reset detach-none-at-first
queue detach 16 1
echo "$none" > "$FAKE_HDIUTIL_STATE/info.1"
expect_detach "a detach with no image attached at the start" 1 /some/mount /some/mount

# Output that is only nearly that one can't be read, so it doesn't mean that
# the image is gone.
near=('driver          : 704' 'framework       : 704' $'framework       : 704\ndriv' $'fram\ndriver          : 704' "$none"$'\nimage-path      : /some/other.dmg' "$none"$'\n/dev/disk9\t\t' "$none"$'\nimages          : ' "$none"$'\nimag')
# A value that isn't a number.
near+=($'framework       : 704\ndriver          : ' $'framework       : \ndriver          : 704' $'framework       : 704\ndriver          : unknown' $'framework       : 70x\ndriver          : 704' $'framework       : 704.\ndriver          : 704')
# Cut off inside the path of the last image, or of one before it.
near+=("$none"$'\nimages          : 1\nimage-path      : /some/ima')
near+=("$none"$'\nimages          : 2\nimage-path      : /some/ima\nimage-path      : /System/a.dmg\n/dev/disk3\t\t')
for n in "${!near[@]}"; do
  said=${near[n]}
  reset "detach-near-$n"
  queue detach 16 1
  says 1 "${ours[@]}" /some/mount
  echo "$said" > "$FAKE_HDIUTIL_STATE/info.2"
  expect_detach "a detach after which hdiutil info prints only '$said'" 1 /some/mount /some/mount
done

# hdiutil info that fails, prints nothing or lists fewer images than it says
# there are never means that the image is gone, neither at the look before the
# first try nor at the third one, after the last try.
for how in fails nothing fewer; do
  reset "detach-info-first-$how"
  queue detach 16 1
  says 1 "${ours[@]}" /some/mount
  says 2
  case $how in
    fails) queue info 5 ;;
    nothing) : > "$FAKE_HDIUTIL_STATE/info.1" ;;
    fewer) IMAGES=9 says 1 "${ours[@]}" /some/mount ;;
  esac
  expect_detach "a detach before which hdiutil info $how" 1 /some/mount /some/mount

  reset "detach-info-last-$how"
  queue detach 16 1
  says 1 "${ours[@]}" /some/mount
  says 2
  says 3
  case $how in
    fails) queue info 0 0 5 ;;
    nothing) : > "$FAKE_HDIUTIL_STATE/info.3" ;;
    fewer) IMAGES=9 says 3 ;;
  esac
  expect_detach "a detach after which hdiutil info $how" 1 /some/mount /some/mount
done

# expect_image detaches an image by its path, IMAGE or that of ours, and wants
# this exit code and forced detaches of these disks alone.
expect_image() {
  local what=$1 want=$2 code=0 calls=""
  shift 2
  if [ "$#" -gt 0 ]; then
    calls=$(printf 'detach -force /dev/%s\n' "$@")
  fi
  "$scripts/hdiutil-retry.sh" detach-image "${IMAGE:-${ours[0]}}" > /dev/null 2> "$work/err" || code=$?
  if [ "$code" -ne "$want" ] || [ "$(grep '^detach' "$FAKE_HDIUTIL_STATE/calls" || true)" != "$calls" ]; then
    fail "$what: exit $code instead of $want, or other forced detaches than of: $*"
    cat "$FAKE_HDIUTIL_STATE/calls" "$work/err" >&2
  fi
  if [ "$want" -ne 0 ] && grep -q 'any more\|nothing to detach' "$work/err"; then
    fail "$what: it failed, but stderr says that the image is gone"
    cat "$work/err" >&2
  fi
}

# An image named by its path is detached by the disk it has right before each
# try. Another image that got the number in between isn't, and ours is found on
# the disk it has by then.
reset image-disk-taken
queue detach 16
says 1 "${ours[@]}" /some/mount
says 2 /some/other.dmg disk4 /other/mount
expect_image "a detach by image whose disk another image got" 0 disk4
reset image-disk-moved
queue detach 16
says 1 "${ours[@]}" /some/mount
says 2 /some/other.dmg disk4 /other/mount "${ours[0]}" disk9 ""
expect_image "a detach by image whose image moved to another disk" 0 disk4 disk9
reset image-disk-taken-at-last
queue detach 16
says 1 "${ours[@]}" /some/mount
says 2 /some/other.dmg disk4 /other/mount
HDIUTIL_RETRY_ATTEMPTS=1 expect_image "a detach by image whose last busy try took it off" 0 disk4

# The image went off by itself between the look and the first try.
reset image-gone-at-first
queue detach 1
says 1 "${ours[@]}" /some/mount
says 2 /some/other.dmg disk4 /other/mount
expect_image "a detach by image that failed since the image was gone" 0 disk4

# One that stays attached is a failure, busy or not.
reset image-busy
queue detach 16 16 16
says 1 "${ours[@]}" /some/mount
HDIUTIL_RETRY_ATTEMPTS=3 expect_image "a detach by image busy on every try" 16 disk4 disk4 disk4
reset image-stays
queue detach 1
says 1 "${ours[@]}" /some/mount
expect_image "a detach by image that failed" 1 disk4

# An image that a complete hdiutil info doesn't list leaves nothing to detach.
reset image-not-listed
says 1 "${other[@]}" /other/mount
expect_image "a detach by image of one that isn't attached" 0
reset image-none-attached
echo "$none" > "$FAKE_HDIUTIL_STATE/info.1"
expect_image "a detach by image with none attached" 0

# When hdiutil info fails, prints nothing or lists fewer images than it says
# there are, nothing more is detached, and it's a failure: at the first look,
# between two tries and after the last one.
for how in fails nothing fewer; do
  for look in 1 2 3; do
    reset "image-info-$how-$look"
    queue detach 16 16
    says 1 "${ours[@]}" /some/mount
    says 2 "${ours[@]}" /some/mount
    says 3
    case $how in
      fails)
        case $look in
          1) queue info 5 ;;
          2) queue info 0 5 ;;
          3) queue info 0 0 5 ;;
        esac
        ;;
      nothing) : > "$FAKE_HDIUTIL_STATE/info.$look" ;;
      fewer) IMAGES=9 says "$look" ;;
    esac
    what="a detach by image when look $look at hdiutil info $how"
    case $look in
      1) expect_image "$what" 1 ;;
      2) expect_image "$what" 1 disk4 ;;
      3) HDIUTIL_RETRY_ATTEMPTS=2 expect_image "$what" 16 disk4 disk4 ;;
    esac
    if [ "$look" -lt 3 ] && ! grep -q "hdiutil info can't be read" "$work/err"; then
      fail "$what: stderr doesn't say that hdiutil info can't be read"
    fi
  done
done

# Paths that are easy to take apart: with spaces, with a colon, and two of which
# one is the beginning of the other, whichever is listed first.
for image in '/some/my new image.dmg' '/some/image-path : 2.dmg' /some/image /some/image.dmg.old; do
  reset "path-mount-${image##*/}"
  queue detach 16
  says 1 "${ours[@]}" /other/mount "$image" disk7 /some/mount
  says 2 "${ours[@]}" /other/mount "$image" disk7 ""
  expect_detach "a detach of $image beside ${ours[0]}" 0 /some/mount /dev/disk7
  reset "path-gone-${image##*/}"
  queue detach 16 1
  says 1 "${ours[@]}" /other/mount "$image" disk7 /some/mount
  says 2 "${ours[@]}" /other/mount
  expect_detach "a detach that took off $image beside ${ours[0]}" 0 /some/mount /some/mount
  reset "path-image-${image##*/}"
  says 1 "${ours[@]}" /other/mount "$image" disk7 /some/mount
  IMAGE=$image expect_image "a detach by image of $image beside ${ours[0]}" 0 disk7
  reset "path-list-${image##*/}"
  says 1 "$image" disk7 /some/mount "${ours[@]}" ""
  if [ "$("$scripts/hdiutil-retry.sh" list-images)" != "$(printf '%s\n' /System/a.dmg "$image" "${ours[0]}")" ]; then
    fail "list-images doesn't list $image and ${ours[0]}, each once"
  fi
done

# A path with a tab in it would be cut there, so the image counts neither as
# listed nor as gone.
reset image-tab
says 1 $'/some/my\timage.dmg' disk4 /some/mount
IMAGE=$'/some/my\timage.dmg' expect_image "a detach by image of a path with a tab" 1

# list-images prints nothing when none is attached, and fails when hdiutil info
# can't be read. A busy one is tried again.
reset list-none
echo "$none" > "$FAKE_HDIUTIL_STATE/info.1"
queue info 16
out=$("$scripts/hdiutil-retry.sh" list-images 2> "$work/err") || fail "list-images failed with no image attached"
if [ -n "$out" ]; then fail "list-images with no image attached printed: $out"; fi
for how in fails nothing fewer; do
  reset "list-$how"
  says 1 "${ours[@]}" /some/mount
  case $how in
    fails) queue info 5 ;;
    nothing) : > "$FAKE_HDIUTIL_STATE/info.1" ;;
    fewer) IMAGES=9 says 1 "${ours[@]}" /some/mount ;;
  esac
  if out=$("$scripts/hdiutil-retry.sh" list-images 2> "$work/err") || [ -n "$out" ]; then
    fail "list-images passed or printed images when hdiutil info $how: $out"
  fi
done

# A form without its image, or with more than that, is refused before hdiutil
# runs. So is a path that isn't absolute: hdiutil info never lists one like
# that, and the image would count as gone.
for arguments in detach-image "detach-image /a.dmg /b.dmg" "detach-image a.dmg" "detach-image -force /a.dmg" "list-images /a.dmg"; do
  reset "refused-${arguments//\//}"
  code=0
  # shellcheck disable=SC2086 # each word is an argument
  "$scripts/hdiutil-retry.sh" $arguments > /dev/null 2> "$work/err" || code=$?
  if [ "$code" -ne 2 ] || [ "$(calls)" -ne 0 ]; then
    fail "'$arguments' exited $code after $(calls) calls, not 2 after none"
  fi
done

# check-dmg.sh when every try of the first detach is busy after the image was
# unmounted: the forced one finds nothing at the mount point, and the last one
# reaches the image's disk by its path, given here as a relative link to it. When
# another image has that disk by then, it's left alone, and when hdiutil info
# can't be read, then or after the attach, or it listed the image by another
# path after the attach, the image counts as still attached.
listed="$(cd "$work" && pwd -P)/fake.dmg"
ln -s fake.dmg "$work/link.dmg"
for then in ours taken unreadable elsewhere unlisted; do
  reset "unmounted-$then"
  queue detach 16 16 1 0
  says 1 "$listed" disk4 @mount@
  says 2 "$listed" disk4 @mount@
  # The first look is after the attach and the second before the first try. The
  # others before the last detach: before the second try and after it, what the
  # failure shows, before the forced one, and what that failure shows.
  for look in 3 4 5 6 7 8; do says "$look" "$listed" disk4 ""; done
  case $then in
    taken) says 8 "${other[0]}" disk4 /other/mount ;;
    unreadable) : > "$FAKE_HDIUTIL_STATE/info.8" ;;
    elsewhere) says 1 "/elsewhere$listed" disk4 @mount@ ;;
    unlisted)
      # What that failure shows is one look more, before the first try's.
      : > "$FAKE_HDIUTIL_STATE/info.1"
      says 3 "$listed" disk4 @mount@
      ;;
  esac
  (cd "$work" && HDIUTIL_RETRY_ATTEMPTS=2 "$scripts/check-dmg.sh" link.dmg arm64 0000000) > /dev/null 2> "$work/err" || true
  mount=$(cat "$FAKE_HDIUTIL_STATE/mount")
  want=("detach $mount" "detach /dev/disk4" "detach -force $mount")
  if [ "$then" = ours ]; then want+=("detach -force /dev/disk4"); fi
  if [ "$(grep '^detach' "$FAKE_HDIUTIL_STATE/calls")" != "$(printf '%s\n' "${want[@]}")" ]; then
    fail "check-dmg.sh on an image that is only unmounted ($then) made other detach calls than: ${want[*]}"
    cat "$FAKE_HDIUTIL_STATE/calls" "$work/err" >&2
  fi
  still=$(grep -c '^check-dmg: .* still attached' "$work/err" || true)
  case $then in
    unreadable | elsewhere | unlisted)
      if [ "$still" -eq 0 ]; then fail "check-dmg.sh doesn't say that the image is still attached ($then)"; fi
      ;;
    *)
      if [ "$still" -ne 0 ]; then fail "check-dmg.sh says that the image is still attached ($then)"; fi
      ;;
  esac
  if [ "$then" = elsewhere ] && ! grep -q "doesn't list .* after the attach" "$work/err"; then
    fail "check-dmg.sh doesn't say that the image is listed by another path"
  fi
  if [ "$then" = unlisted ] && ! grep -q "hdiutil info can't be read after the attach" "$work/err"; then
    fail "check-dmg.sh doesn't say that hdiutil info can't be read after the attach"
  fi
done

# A caller reading hdiutil's output gets that alone, also after a busy try.
reset busy-info
queue info 16
out=$("$scripts/hdiutil-retry.sh" info 2> "$work/err") || fail "hdiutil-retry.sh info failed after one busy try"
if [ "$out" != "stand-in hdiutil info" ]; then
  fail "hdiutil-retry.sh info after a busy try printed '$out', not hdiutil's output alone"
fi

# Busy on every try: the tries stop at the bound and the failure names the
# command, the exit code and the tries.
reset busy-always
queue create 16 16 16 16 16 16
code=0
HDIUTIL_RETRY_ATTEMPTS=3 "$scripts/hdiutil-retry.sh" create /some/broken.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 16 ]; then
  fail "hdiutil-retry.sh exited $code, not 16, on an image busy on every try"
fi
if [ "$(calls create)" -ne 3 ]; then
  fail "HDIUTIL_RETRY_ATTEMPTS=3 tried a busy create $(calls create) times, not 3"
fi
expect_reason create "a create busy on every try"
if ! grep -q 'hdiutil create /some/broken.dmg failed with exit 16 after 3 tries' "$work/err"; then
  fail "a create busy on every try didn't name the command, exit 16 and the 3 tries"
  cat "$work/err" >&2
fi

# Any other failure isn't retried.
reset other-failure
queue attach 1 0
code=0
"$scripts/hdiutil-retry.sh" attach /some/image.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 1 ] || [ "$(calls attach)" -ne 1 ]; then
  fail "an attach failing with exit 1 exited $code after $(calls attach) tries, not 1 after 1"
fi
if ! grep -q 'hdiutil attach /some/image.dmg failed with exit 1$' "$work/err"; then
  fail "an attach failing with exit 1 didn't name the command and its exit code"
  cat "$work/err" >&2
fi

# A failure for good says why on stderr, and stdout stays hdiutil's alone.
reset says-why
queue convert 1
code=0
out=$("$scripts/hdiutil-retry.sh" convert /some/image.dmg 2> "$work/err") || code=$?
expect_reason convert "a convert failing with exit 1"
if [ "$code" -ne 1 ] || [ "$(calls convert)" -ne 1 ]; then
  fail "a convert failing with exit 1 exited $code after $(calls convert) tries, not 1 after 1"
fi
if [ -n "$out" ]; then
  fail "a convert failing with exit 1 printed '$out' to stdout, where a caller reads hdiutil's output"
fi

# hdiutil info and df failing as well don't change the exit code, and each
# says so.
reset all-fail
queue convert 3
queue info 5
queue df 6
code=0
"$scripts/hdiutil-retry.sh" convert /some/image.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 3 ]; then
  fail "a convert failing with exit 3 exited $code when hdiutil info and df failed too"
fi
for line in 'hdiutil: convert failed - stand-in reason' 'hdiutil: info failed - stand-in reason' 'df: stand-in reason' \
  'hdiutil-retry: hdiutil info failed with exit 5' 'hdiutil-retry: df -h failed with exit 6'; do
  if ! grep -qxF "$line" "$work/err"; then
    fail "with hdiutil info and df failing too, the log doesn't hold '$line'"
    cat "$work/err" >&2
  fi
done

# -quiet closes hdiutil's stderr, so it's refused before hdiutil runs.
reset quiet
queue create 1
code=0
"$scripts/hdiutil-retry.sh" create -quiet /some/broken.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 2 ] || [ "$(calls)" -ne 0 ]; then
  fail "a create with -quiet exited $code after $(calls) calls, not 2 after none, so a failure would leave hdiutil's own message out of the log"
  cat "$work/err" >&2
fi

# A caller that passes -quiet would only fail in the macOS job, so this looks
# for one here, line by line, in check-dmg.sh, package-mac.sh and the
# workflows, the only places that call hdiutil-retry.sh.
if grep -nE 'hdiutil(-retry\.sh"?)? [a-z]+ .*-quiet' "$scripts"/check-dmg.sh "$scripts"/package-mac.sh "$scripts"/../../.github/workflows/*.yml >&2; then
  fail "a command above passes hdiutil -quiet, which leaves hdiutil's own message out of the log"
fi

# With no bound set, a busy image gets five tries.
reset default-bound
queue detach 16 16 16 16 16 16
code=0
"$scripts/hdiutil-retry.sh" detach /some/mount 2> "$work/err" || code=$?
if [ "$code" -ne 16 ] || [ "$(calls detach)" -ne 5 ]; then
  fail "a detach that stayed busy exited $code after $(calls detach) tries, not 16 after 5"
  cat "$work/err" >&2
fi

# A malformed bound is refused rather than read as no tries.
reset bad-bound
code=0
HDIUTIL_RETRY_ATTEMPTS=none "$scripts/hdiutil-retry.sh" info > /dev/null 2> "$work/err" || code=$?
if [ "$code" -ne 2 ] || [ "$(calls)" -ne 0 ]; then
  fail "HDIUTIL_RETRY_ATTEMPTS=none exited $code after $(calls) calls, not 2 after none"
fi

if [ "$failures" -ne 0 ]; then
  echo "check-dmg_test: $failures failures" >&2
  exit 1
fi
echo "check-dmg_test: all cases pass"
