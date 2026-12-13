#!/usr/bin/env bash
# Checks bunki's tsuku recipe, .tsuku-recipes/bunki.toml, against
# docs/install/tsuku.md without running tsuku:
#
# - the notice's first line, the sentence about Chromium's sandbox, is a
#   whole line of the doc under "## The sandbox exception on Ubuntu" and a
#   whole line of the notice;
# - the notice's lines are the lines the doc shows after "Notice from bunki:",
#   the last of them the link to that heading;
# - the recipe holds no 64-digit hex string (no pinned checksum: every
#   download is checked against the release's checksums.txt);
# - every address in the recipe is the repository's home, a page of
#   docs/install on main, or a file under releases/download/v{version}/;
# - the recipe never turns the sandbox off itself (no no-sandbox,
#   no ELECTRON_DISABLE_SANDBOX): only bunki-launcher decides that.
#
# --self-test runs the same checks on copies with one violation planted in
# each and fails unless every copy is refused, so a check that stops catching
# things fails too. The self-test plants with GNU sed (a \n in a
# replacement), so it runs on Linux, as CI runs it.
#
# Usage: check-recipe.sh [--self-test]
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
heading='## The sandbox exception on Ubuntu'
sentence="bunki installed with tsuku runs without Chromium's sandbox on Ubuntu 24.04 and later, because the system restricts unprivileged user namespaces."
anchor='https://github.com/tsukumogami/bunki/blob/main/docs/install/tsuku.md#the-sandbox-exception-on-ubuntu'

# notice_text <recipe>: the lines of [metadata.notice]'s text, which the
# recipe writes as a """ block starting on the line after text = """.
notice_text() {
  awk '
    /^\[/ { section = $0 }
    section == "[metadata.notice]" && /^text = """$/ { inside = 1; next }
    inside && /^"""$/ { exit }
    inside { print }
  ' "$1"
}

# doc_section <doc>: the lines under the heading, up to the next ## heading.
doc_section() {
  awk -v h="$heading" '
    $0 == h { inside = 1; next }
    inside && /^## / { exit }
    inside { print }
  ' "$1"
}

# doc_notice <doc>: the lines the doc shows after "Notice from bunki:", up to
# the end of that code block.
doc_notice() {
  awk '
    $0 == "Notice from bunki:" { inside = 1; next }
    inside && /^```/ { exit }
    inside { print }
  ' "$1"
}

# check <recipe> <doc>: prints each problem and returns 1 if there was one.
check() {
  local recipe=$1 doc=$2 bad=0 notice section shown urls url
  notice=$(notice_text "$recipe")
  section=$(doc_section "$doc")
  shown=$(doc_notice "$doc")

  if [ -z "$section" ]; then
    echo "check-recipe: $doc has no \"$heading\" section"
    bad=1
  elif ! grep -Fxq -- "$sentence" <<< "$section"; then
    echo "check-recipe: the sandbox sentence isn't a whole line under \"$heading\" in $doc"
    bad=1
  fi
  if [ -z "$notice" ]; then
    echo "check-recipe: $recipe has no [metadata.notice] text block"
    bad=1
  else
    if [ "$(head -n 1 <<< "$notice")" != "$sentence" ]; then
      echo "check-recipe: the notice's first line isn't the sandbox sentence"
      bad=1
    fi
    if [ "$(tail -n 1 <<< "$notice")" != "Why: $anchor" ]; then
      echo "check-recipe: the notice's last line isn't \"Why: $anchor\""
      bad=1
    fi
    if [ "$notice" != "$shown" ]; then
      echo "check-recipe: the notice differs from the one $doc shows after \"Notice from bunki:\""
      bad=1
    fi
  fi
  if grep -Eq '[0-9A-Fa-f]{64}' "$recipe"; then
    echo "check-recipe: $recipe holds a 64-digit hex string; checksums come from the release's checksums.txt"
    bad=1
  fi
  urls=$(grep -Eo 'https?://[^"'"'"' ]+' "$recipe" || true)
  while IFS= read -r url; do
    [ -n "$url" ] || continue
    case "$url" in
      https://github.com/tsukumogami/bunki) ;;
      https://github.com/tsukumogami/bunki/blob/main/docs/install/*.md) ;;
      https://github.com/tsukumogami/bunki/blob/main/docs/install/*.md#*) ;;
      'https://github.com/tsukumogami/bunki/releases/download/v{version}/'*)
        case "${url#'https://github.com/tsukumogami/bunki/releases/download/v{version}/'}" in
          */*)
            echo "check-recipe: $url isn't a file of the release"
            bad=1
            ;;
        esac
        ;;
      *)
        echo "check-recipe: $url isn't under https://github.com/tsukumogami/bunki/releases/download/v{version}/"
        bad=1
        ;;
    esac
  done <<< "$urls"
  if grep -Eiq 'no-sandbox|ELECTRON_DISABLE_SANDBOX' "$recipe"; then
    echo "check-recipe: $recipe turns Chromium's sandbox off; only bunki-launcher may"
    bad=1
  fi
  return "$bad"
}

recipe="$repo/.tsuku-recipes/bunki.toml"
doc="$repo/docs/install/tsuku.md"

case "${1:-}" in
  "")
    if check "$recipe" "$doc"; then
      echo "check-recipe: $recipe and $doc agree"
    else
      exit 1
    fi
    ;;
  --self-test)
    scratch=$(mktemp -d)
    # shellcheck disable=SC2317,SC2329 # called only by the trap
    cleanup() { rm -rf "$scratch"; }
    trap cleanup EXIT
    check "$recipe" "$doc" > /dev/null || { echo "check-recipe: the real files fail; fix them before the self-test"; exit 1; }
    status=0
    # plant <name> <file: recipe|doc> <sed expression>
    plant() {
      local name=$1 which=$2 expr=$3 r="$scratch/$1.toml" d="$scratch/$1.md"
      cp "$recipe" "$r"
      cp "$doc" "$d"
      if [ "$which" = recipe ]; then
        sed -e "$expr" "$recipe" > "$r"
        if cmp -s "$recipe" "$r"; then echo "self-test: $name changed nothing"; status=1; return; fi
      else
        sed -e "$expr" "$doc" > "$d"
        if cmp -s "$doc" "$d"; then echo "self-test: $name changed nothing"; status=1; return; fi
      fi
      if check "$r" "$d" > /dev/null; then
        echo "self-test: $name wasn't caught"
        status=1
      else
        echo "self-test: $name caught"
      fi
    }
    plant sentence-split-in-doc doc 's/on Ubuntu 24.04 and later, because/on Ubuntu 24.04 and later,\nbecause/'
    plant sentence-moved-in-doc doc 's/^## The sandbox exception on Ubuntu$/## Another heading/'
    plant sentence-reworded-in-recipe recipe 's/runs without Chromium.s sandbox/runs without the sandbox/'
    plant link-dropped recipe 's/#the-sandbox-exception-on-ubuntu//'
    plant pinned-checksum recipe 's/^checksum_asset = "checksums.txt"$/checksum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"/'
    plant outside-url recipe 's|https://github.com/tsukumogami/bunki/releases/download/|https://example.com/bunki/releases/download/|'
    plant no-sandbox recipe 's/^exec = "bunki-launcher"$/exec = "bunki --no-sandbox"/'
    plant disable-sandbox recipe 's/^startup_wm_class = "bunki"$/startup_wm_class = "bunki"\nenv = ["ELECTRON_DISABLE_SANDBOX=1"]/'
    exit "$status"
    ;;
  *)
    echo "usage: check-recipe.sh [--self-test]" >&2
    exit 2
    ;;
esac
