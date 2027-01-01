#!/usr/bin/env bash
# Runs hdiutil with the arguments given, trying again while it says the image
# is busy. hdiutil exits 16 (EBUSY) when an image is still in use, which on a
# hosted macOS runner happens for a few seconds after a copy out of a mounted
# image or right after a detach. A busy try waits HDIUTIL_RETRY_WAIT seconds
# (3 unless set) and runs the same command again, up to HDIUTIL_RETRY_ATTEMPTS
# tries in all (5 unless set); a detach can differ, as below. Any other failure
# isn't retried.
#
# A busy detach can have unmounted the image and left its disk attached, and
# then the next try finds nothing at the mount point. So a detach, whose mount
# point has to be the last argument, first notes which image is mounted there.
# When hdiutil info lists that image right before a later try, on the same disk
# but not mounted there any more, that try detaches the disk, never with -force.
# A detach that still fails after a busy try is a success when hdiutil info
# lists neither the image nor its disk any more, and stderr says so. When
# hdiutil info can't be read, or listed no image there at the start, a detach
# is like any other command.
#
# Two forms are this script's own, for a caller that knows an image by its path.
# The path is absolute and resolved, as hdiutil info lists it:
#
#   detach-image <image path>
#     detaches with -force the disk hdiutil info lists for that image right
#     before each try, so a disk number that went to another image while this
#     waited is left alone. Only the moment between that look and the detach is
#     left, since hdiutil has no detach by path. When hdiutil info doesn't list
#     the image, before a try or after one that failed, nothing's left to detach,
#     and that's a success. When hdiutil info can't be read, or is busy once,
#     nothing more is detached, and that's a failure.
#   list-images
#     prints the path of each attached image, one per line, and fails when
#     hdiutil info can't be read. A busy one is tried again first.
#
# hdiutil info can be read when it succeeds and what it prints is complete: as
# many images as it says there are, or the two lines it prints with none. An
# image path with a tab in it can't be told apart here, so that isn't readable.
#
# hdiutil's output passes through unchanged, so `info=$(hdiutil-retry.sh info)`
# reads what hdiutil printed. When the command fails for good, this adds to
# stderr, after hdiutil's own message, which hdiutil command failed and its
# exit code, then what `hdiutil info` and `df -h` say at that moment, and
# exits with that code, so a step running under bash -e never ends without
# saying what failed and why.
#
# -quiet is refused: it closes hdiutil's stderr, and with it the only place
# hdiutil says why it failed. To drop its normal output, send stdout to
# /dev/null. That refusal, a missing argument and a malformed bound exit 2
# before hdiutil runs, and so do detach-image and list-images with arguments
# other than those above.
#
# Usage: hdiutil-retry.sh <hdiutil arguments>
#        hdiutil-retry.sh detach-image <image path>
#        hdiutil-retry.sh list-images
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: hdiutil-retry.sh <hdiutil arguments>" >&2
  exit 2
fi
for arg in "$@"; do
  if [ "$arg" = -quiet ]; then
    echo "hdiutil-retry: -quiet hides why hdiutil failed; send stdout to /dev/null instead" >&2
    exit 2
  fi
done
image=""
case "$1" in
  detach-image)
    image=${2:-}
    if [ "$#" -ne 2 ] || [ "${image#/}" = "$image" ]; then
      echo "usage: hdiutil-retry.sh detach-image <absolute image path>" >&2
      exit 2
    fi
    ;;
  list-images)
    if [ "$#" -ne 1 ]; then
      echo "usage: hdiutil-retry.sh list-images" >&2
      exit 2
    fi
    ;;
esac
attempts=${HDIUTIL_RETRY_ATTEMPTS:-5}
wait=${HDIUTIL_RETRY_WAIT:-3}
case "$attempts" in
  '' | *[!0-9]* | 0)
    echo "hdiutil-retry: HDIUTIL_RETRY_ATTEMPTS must be a whole number above 0, not '$attempts'" >&2
    exit 2
    ;;
esac
case "$wait" in
  '' | *[!0-9]*)
    echo "hdiutil-retry: HDIUTIL_RETRY_WAIT must be a whole number of seconds, not '$wait'" >&2
    exit 2
    ;;
esac

# What the machine looks like at a failure for good, all of it on stderr.
# Neither command may change the exit code, so each only says that it failed.
show_state() {
  local info_code=0 df_code=0
  echo "hdiutil-retry: hdiutil info says:" >&2
  hdiutil info >&2 || info_code=$?
  if [ "$info_code" -ne 0 ]; then
    echo "hdiutil-retry: hdiutil info failed with exit $info_code" >&2
  fi
  echo "hdiutil-retry: df -h says:" >&2
  df -h >&2 || df_code=$?
  if [ "$df_code" -ne 0 ]; then
    echo "hdiutil-retry: df -h failed with exit $df_code" >&2
  fi
}

# parse_images reads what hdiutil info said from stdin, and images runs it first.
# They print a line for each image it lists and each of its disks:
# the image's first disk, its path, the disk the line is about and where that
# is mounted, with a tab between them. Both fail when it doesn't list as many
# images as it says there are, each with a disk and a path without a tab, and
# images also when hdiutil info does.
# With no image attached hdiutil info gives no number of them, only its framework
# and driver lines, each with a number, which on an older macOS has dots.
parse_images() {
  awk -F '\t' -v OFS='\t' '
    /./ { lines++ }
    /^framework +: [0-9]+(\.[0-9]+)*$/ { framework = 1 }
    /^driver +: [0-9]+(\.[0-9]+)*$/ { driver = 1 }
    /^images +: / { says = $0; sub(/^images +: /, "", says); counted = 1 }
    /^image-path +: / {
      if (found && disk == "") bare = 1
      path = $0; sub(/^image-path +: /, "", path); disk = ""; found++
      if (path ~ /\t/) bare = 1
      print "", path, "", ""
    }
    /^\/dev\/disk[0-9]/ { if (disk == "") disk = $1; print disk, path, $1, $3 }
    END {
      if (found && disk == "") bare = 1
      if (counted) exit !(says ~ /^[0-9]+$/ && says + 0 == found + 0 && !bare)
      exit !(framework && driver && lines == 2)
    }
  '
}
images() {
  local said
  said=$(hdiutil info 2> /dev/null) || return 1
  parse_images <<< "$said"
}

# unreadable ends with a failure for want of what hdiutil info says.
unreadable() {
  echo "hdiutil-retry: hdiutil info can't be read, so $1" >&2
  show_state
  exit 1
}

# find_image sets disk to the first disk hdiutil info lists for $image, or to
# nothing when a complete one doesn't list the image. It fails when hdiutil info
# can't be read.
find_image() {
  local all
  all=$(images) || return 1
  disk=$(IMAGE=$image awk -F '\t' '$2 == ENVIRON["IMAGE"] && $1 != "" && !seen++ { print $1 }' <<< "$all")
}

# The image a plain detach is about, once it's known: its first disk, its path, and
# where it was mounted, in hdiutil info's own words. A detach by path has its
# path in $image instead, which is empty otherwise, and sets only disk of these.
disk=""
path=""
mounted=""
note_image() {
  local place=$1 real=$1 all noted
  # hdiutil info can name a mount point by its resolved path.
  if [ -d "$place" ]; then
    real=$(cd "$place" && pwd -P) || real=$place
  fi
  all=$(images) || return 0
  noted=$(PLACE=$place REAL=$real awk -F '\t' -v OFS='\t' '
    $4 != "" && ($4 == ENVIRON["PLACE"] || $4 == ENVIRON["REAL"]) && !seen++ { print $1, $2, $4 }
  ' <<< "$all")
  IFS=$'\t' read -r disk path mounted <<< "$noted" || true
}

# look_for_image says "unmounted" when the noted image is on the noted disk but
# not mounted where it was, "gone" when neither is listed, and "other" for
# everything else, such as another image on that disk.
look_for_image() {
  local all
  if [ -z "$disk" ] || ! all=$(images); then
    echo other
    return
  fi
  IMAGE_DISK=$disk IMAGE_PATH=$path MOUNTED=$mounted awk -F '\t' '
    $1 == ENVIRON["IMAGE_DISK"] && $2 == ENVIRON["IMAGE_PATH"] { both = 1 }
    $1 == ENVIRON["IMAGE_DISK"] || $3 == ENVIRON["IMAGE_DISK"] || $2 == ENVIRON["IMAGE_PATH"] { either = 1 }
    $4 == ENVIRON["MOUNTED"] { still = 1 }
    END { print (both && !still) ? "unmounted" : (either ? "other" : "gone") }
  ' <<< "$all"
}

# end_if_gone ends with success when a detach that failed left nothing. For an
# image named by its path that is the path alone: another image can have the disk.
end_if_gone() {
  if [ -n "$image" ]; then
    if find_image && [ -z "$disk" ]; then
      echo "hdiutil-retry: hdiutil info doesn't list $image any more, so it's detached" >&2
      exit 0
    fi
    return
  fi
  if [ "$(look_for_image)" = gone ]; then
    echo "hdiutil-retry: hdiutil info doesn't list $path any more, so it's detached" >&2
    exit 0
  fi
}

if [ "$1" = list-images ]; then
  # Through this script, for its tries and what it says when they fail.
  said=$("${BASH_SOURCE[0]}" info) || exit
  all=$(parse_images <<< "$said") || unreadable "it can't be told which images are attached"
  awk -F '\t' '$1 == "" { print $2 }' <<< "$all"
  exit 0
fi

if [ "$1" = detach ] && [ "$#" -gt 1 ]; then
  note_image "${!#}"
fi

given=("$@")
try=1
while :; do
  # Right before the try: a disk's number can go to another image.
  if [ -n "$image" ]; then
    find_image || unreadable "$image isn't detached"
    if [ -z "$disk" ]; then
      echo "hdiutil-retry: hdiutil info doesn't list $image, so there's nothing to detach" >&2
      exit 0
    fi
    set -- detach -force "$disk"
  elif [ "$try" -gt 1 ]; then
    if [ "$(look_for_image)" = unmounted ]; then
      echo "hdiutil-retry: $path is unmounted but still attached, so this try detaches $disk" >&2
      set -- detach "$disk"
    else
      set -- "${given[@]}"
    fi
  fi
  code=0
  hdiutil "$@" || code=$?
  if [ "$code" -eq 0 ]; then
    exit 0
  fi
  if [ "$code" -ne 16 ]; then
    # The first try can fail because the image went off since it was looked up.
    if [ -n "$image" ] || [ "$try" -gt 1 ]; then
      end_if_gone
    fi
    echo "hdiutil-retry: hdiutil $* failed with exit $code" >&2
    show_state
    exit "$code"
  fi
  if [ "$try" -ge "$attempts" ]; then
    end_if_gone
    echo "hdiutil-retry: hdiutil $* failed with exit 16 after $try tries, the image still busy" >&2
    show_state
    exit 16
  fi
  try=$((try + 1))
  sleep "$wait"
done
