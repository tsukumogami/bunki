#!/usr/bin/env bash
# Checks packaging/apt/build-repo.sh with a signing key made for this run and
# thrown away after it:
#
#   test-repo.sh [<deb>]
#
# With no deb it builds a small stand-in bunki deb. The repository it builds
# must verify with gpgv against the exported keyring, list the deb with its
# SHA-256, and work with apt itself, run as this user against a scratch
# state folder: apt-get update reads it, apt-get download fetches the same
# deb back. A second version added later keeps the first, a different file
# under a published name is refused, and apt refuses the repository when an
# index is changed after signing or when it trusts another key. Nothing
# outside a scratch folder is touched.
set -euo pipefail

fail() {
  echo "test-repo: $*" >&2
  exit 1
}

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work=$(mktemp -d)
cleanup() {
  gpgconf --homedir "$work/gnupg" --kill all > /dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
for tool in apt-ftparchive apt-get gpg gpgv dpkg-deb sha256sum; do
  command -v "$tool" > /dev/null || fail "$tool isn't installed"
done

# A throwaway signing key, and a second one apt must not accept.
export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
gpg --batch --quiet --passphrase '' --quick-gen-key 'bunki apt test <apt-test@example.invalid>' ed25519 sign 1d
gpg --batch --quiet --passphrase '' --quick-gen-key 'someone else <other@example.invalid>' ed25519 sign 1d
APT_GPG_KEY_ID=$(gpg --batch --with-colons --list-secret-keys apt-test@example.invalid | awk -F: '$1 == "fpr" { print $10; exit }')
other=$(gpg --batch --with-colons --list-secret-keys other@example.invalid | awk -F: '$1 == "fpr" { print $10; exit }')
export APT_GPG_KEY_ID
if [ -z "$APT_GPG_KEY_ID" ] || [ -z "$other" ]; then
  fail "gpg made no test keys"
fi

# A small bunki deb at the given version.
stand_in() {
  local version=$1 root="$work/stand-in-$1"
  mkdir -p "$root/DEBIAN" "$root/opt/bunki"
  printf 'stand-in %s\n' "$version" > "$root/opt/bunki/README"
  printf '%s\n' "Package: bunki" "Version: $version" "Architecture: amd64" \
    "Maintainer: test <test@example.invalid>" "Description: stand-in bunki" > "$root/DEBIAN/control"
  dpkg-deb --root-owner-group --build "$root" "$work/bunki_${version}_amd64.deb" > /dev/null
  printf '%s' "$work/bunki_${version}_amd64.deb"
}

if [ "$#" -ge 1 ]; then
  deb=$1
else
  deb=$(stand_in 0.0.1)
fi
version=$(dpkg-deb -f "$deb" Version)
repo="$work/repo"

"$here/build-repo.sh" "$repo" "$deb"

for file in dists/stable/Release dists/stable/InRelease dists/stable/Release.gpg \
  dists/stable/main/binary-amd64/Packages dists/stable/main/binary-amd64/Packages.gz \
  "pool/main/b/bunki/bunki_${version}_amd64.deb" bunki-archive-keyring.gpg; do
  [ -s "$repo/$file" ] || fail "the repository has no $file"
done

gpgv --keyring "$repo/bunki-archive-keyring.gpg" "$repo/dists/stable/InRelease" 2> /dev/null || fail "InRelease doesn't verify"
gpgv --keyring "$repo/bunki-archive-keyring.gpg" "$repo/dists/stable/Release.gpg" "$repo/dists/stable/Release" 2> /dev/null || fail "Release.gpg doesn't verify"
grep -q "^Filename: pool/main/b/bunki/bunki_${version}_amd64.deb$" "$repo/dists/stable/main/binary-amd64/Packages" || fail "Packages doesn't name the deb"
grep -q "^SHA256: $(sha256sum "$deb" | cut -d' ' -f1)$" "$repo/dists/stable/main/binary-amd64/Packages" || fail "Packages doesn't carry the deb's SHA-256"
grep -q '^Suite: stable$' "$repo/dists/stable/Release" || fail "Release names no suite"

# apt as this user: its own state, cache and source list, no system ones.
apt_run() {
  local keyring=$1 state="$work/apt-$RANDOM"
  shift
  mkdir -p "$state/lists/partial" "$state/cache/archives/partial" "$state/parts" "$state/prefs"
  : > "$state/status"
  printf 'deb [signed-by=%s arch=amd64] file:%s stable main\n' "$keyring" "$repo" > "$state/sources.list"
  apt-get -q \
    -o Dir::Etc::SourceList="$state/sources.list" \
    -o Dir::Etc::SourceParts="$state/parts" \
    -o Dir::Etc::PreferencesParts="$state/prefs" \
    -o Dir::State::Lists="$state/lists" \
    -o Dir::State::status="$state/status" \
    -o Dir::Cache="$state/cache" \
    -o Debug::NoLocking=1 \
    -o APT::Sandbox::User="$(id -un)" \
    update > "$state/update.log" 2>&1 || { cat "$state/update.log" >&2; return 1; }
  if grep -q '^[WE]:' "$state/update.log"; then
    cat "$state/update.log" >&2
    return 1
  fi
  [ "$#" -eq 0 ] && return 0
  (cd "$work/fetched" && apt-get -q \
    -o Dir::Etc::SourceList="$state/sources.list" \
    -o Dir::Etc::SourceParts="$state/parts" \
    -o Dir::Etc::PreferencesParts="$state/prefs" \
    -o Dir::State::Lists="$state/lists" \
    -o Dir::State::status="$state/status" \
    -o Dir::Cache="$state/cache" \
    -o Debug::NoLocking=1 \
    -o APT::Sandbox::User="$(id -un)" \
    "$@")
}

mkdir "$work/fetched"
apt_run "$repo/bunki-archive-keyring.gpg" download "bunki=$version" > /dev/null || fail "apt couldn't read the repository or download bunki $version"
cmp -s "$deb" "$work/fetched/bunki_${version}_amd64.deb" || fail "apt downloaded a different deb"
echo "test-repo: apt read the repository and downloaded bunki $version"

# A later version joins the earlier one.
later=$(stand_in 99.0.0)
"$here/build-repo.sh" "$repo" "$later" > /dev/null
[ "$(grep -c '^Package: bunki$' "$repo/dists/stable/main/binary-amd64/Packages")" -eq 2 ] || fail "the repository doesn't hold both versions"
rm -f "$work/fetched"/*.deb
apt_run "$repo/bunki-archive-keyring.gpg" download bunki > /dev/null || fail "apt couldn't download the newest bunki"
[ -f "$work/fetched/bunki_99.0.0_amd64.deb" ] || fail "apt's newest bunki isn't 99.0.0"
echo "test-repo: a second version kept the first, and apt picks the newest"

# A different file under a published name.
other_deb="$work/other/bunki_99.0.0_amd64.deb"
mkdir -p "$work/other"
cp "$(stand_in 99.0.0)" "$other_deb"
printf 'x' >> "$other_deb"
if "$here/build-repo.sh" "$repo" "$other_deb" > /dev/null 2> "$work/err"; then
  fail "a changed deb under a published name was accepted"
fi
grep -q "already holds a different bunki_99.0.0_amd64.deb" "$work/err" || fail "unexpected error: $(cat "$work/err")"

# apt trusting a different key refuses the repository.
gpg --batch --yes --export --output "$work/other.gpg" "$other"
if apt_run "$work/other.gpg" 2> /dev/null; then
  fail "apt accepted the repository with another key"
fi
echo "test-repo: apt refused the repository under another key"

# An index changed after signing.
printf '\n' >> "$repo/dists/stable/main/binary-amd64/Packages"
rm -f "$repo/dists/stable/main/binary-amd64/Packages.gz"
if apt_run "$repo/bunki-archive-keyring.gpg" 2> /dev/null; then
  fail "apt accepted an index changed after signing"
fi
echo "test-repo: apt refused an index changed after signing"
echo "test-repo: every check passed"
