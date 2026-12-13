#!/usr/bin/env bash
# Checks packaging/apt/build-repo.sh with a signing key made for this run and
# thrown away after it, reading the repository the way a person does: over
# HTTP, with the keyring fetched from the same address.
#
#   test-repo.sh [<deb>]
#
# With no deb it builds a small stand-in bunki deb. The repository it builds
# must verify with gpgv against the exported keyring and list the deb with its
# SHA-256. It's then served by python3's http.server on 127.0.0.1 at a free
# port, the keyring is fetched from there with curl, and apt reads it through
# the source line packaging/apt/README.md gives a user:
#
#   deb [signed-by=<keyring> arch=amd64] http://127.0.0.1:<port> stable main
#
# Run as this user against a scratch state folder, apt-get update reads it and
# apt-get download fetches the same deb back. A later version added keeps the
# first and apt picks it, a different file under a published name is refused,
# and apt refuses the repository when it trusts another key or when an index
# is changed after signing.
#
# BUNKI_TEST_APT=real (CI sets it) adds the checks that need root, run through
# sudo -n unless the script is root: the README's own commands write
# /etc/apt/keyrings/bunki-archive-keyring.gpg and
# /etc/apt/sources.list.d/bunki.list, apt-get update and apt-get install bunki
# install the deb, a later version is taken by apt-get install --only-upgrade,
# and with the other key's keyring in place apt-get update reports the
# signature and nothing is upgraded. On exit, success or failure, it runs
# apt-get remove -y bunki, deletes the two files and runs apt-get update. It
# refuses to start when bunki is already installed or either file exists.
# Without BUNKI_TEST_APT=real nothing outside a scratch folder is touched and
# the install checks are skipped, which the script says.
set -euo pipefail

fail() {
  echo "test-repo: $*" >&2
  exit 1
}

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
system_keyring=/etc/apt/keyrings/bunki-archive-keyring.gpg
system_source=/etc/apt/sources.list.d/bunki.list
real=0
[ "${BUNKI_TEST_APT:-}" = real ] && real=1

# What the run added to the system, so cleanup removes that and nothing else.
wrote_keyring=0
wrote_source=0
installed=0
server_pid=

as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  else
    sudo -n "$@"
  fi
}

# shellcheck disable=SC2016 # ${Status} and ${Version} are dpkg-query's fields
installed_status() { dpkg-query -W -f='${Status}' bunki 2> /dev/null || true; }
# shellcheck disable=SC2016
installed_version() { dpkg-query -W -f='${Version}' bunki 2> /dev/null || true; }

# shellcheck disable=SC2317,SC2329 # the EXIT trap below runs it (older shellcheck says SC2317, newer SC2329)
undo_system() {
  local ok=1
  if [ "$installed" -eq 1 ] && [[ "$(installed_status)" == install\ * ]]; then
    as_root env DEBIAN_FRONTEND=noninteractive apt-get remove -y -q bunki > "$work/remove.log" 2>&1 || {
      cat "$work/remove.log" >&2
      echo "test-repo: cleanup: apt-get remove -y bunki failed" >&2
      ok=0
    }
  fi
  if [ "$wrote_source" -eq 1 ]; then
    as_root rm -f "$system_source" || { echo "test-repo: cleanup: couldn't remove $system_source" >&2; ok=0; }
  fi
  if [ "$wrote_keyring" -eq 1 ]; then
    as_root rm -f "$system_keyring" || { echo "test-repo: cleanup: couldn't remove $system_keyring" >&2; ok=0; }
  fi
  if [ "$wrote_source" -eq 1 ] || [ "$wrote_keyring" -eq 1 ] || [ "$installed" -eq 1 ]; then
    as_root apt-get update -q > "$work/cleanup-update.log" 2>&1 || {
      cat "$work/cleanup-update.log" >&2
      echo "test-repo: cleanup: apt-get update failed" >&2
      ok=0
    }
    if [ "$ok" -eq 1 ]; then
      echo "test-repo: removed bunki, $system_source and $system_keyring, and ran apt-get update"
    fi
  fi
  [ "$ok" -eq 1 ]
}

# shellcheck disable=SC2317,SC2329 # the EXIT trap below runs it (older shellcheck says SC2317, newer SC2329)
cleanup() {
  local status=$? ok=1
  if [ -n "$server_pid" ]; then
    kill "$server_pid" 2> /dev/null || true
    wait "$server_pid" 2> /dev/null || true
  fi
  if [ "$real" -eq 1 ]; then
    undo_system || ok=0
  fi
  gpgconf --homedir "$work/gnupg" --kill all > /dev/null 2>&1 || true
  rm -rf "$work"
  if [ "$ok" -eq 0 ] && [ "$status" -eq 0 ]; then
    exit 1
  fi
}

work=$(mktemp -d)
trap cleanup EXIT
for tool in apt-ftparchive apt-get gpg gpgv dpkg-deb dpkg sha256sum python3 curl; do
  command -v "$tool" > /dev/null || fail "$tool isn't installed"
done

if [ "$real" -eq 1 ]; then
  for tool in dpkg-query install tee; do
    command -v "$tool" > /dev/null || fail "$tool isn't installed"
  done
  as_root true 2> /dev/null || fail "BUNKI_TEST_APT=real needs root or sudo that asks for no password"
  [ "$(installed_status)" != "install ok installed" ] || fail "the bunki package is already installed here; remove it before a BUNKI_TEST_APT=real run"
  [ ! -e "$system_source" ] || fail "$system_source already exists; this run won't replace it"
  [ ! -e "$system_keyring" ] || fail "$system_keyring already exists; this run won't replace it"
fi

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
gpg --batch --yes --export --output "$work/other.gpg" "$other"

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

# The repository over HTTP. Port 0 has the kernel pick a free port, which the
# server's first line names.
python3 -u -m http.server --bind 127.0.0.1 --directory "$repo" 0 > "$work/server.log" 2>&1 &
server_pid=$!
port=
for _ in $(seq 1 100); do
  port=$(sed -n 's/^Serving HTTP on 127\.0\.0\.1 port \([0-9][0-9]*\) .*/\1/p' "$work/server.log")
  [ -n "$port" ] && break
  kill -0 "$server_pid" 2> /dev/null || fail "the HTTP server exited: $(cat "$work/server.log")"
  sleep 0.1
done
[ -n "$port" ] || fail "the HTTP server named no port: $(cat "$work/server.log")"
address="http://127.0.0.1:$port"
echo "test-repo: serving the repository at $address"

keyring="$work/bunki-archive-keyring.gpg"
curl -fsSL "$address/bunki-archive-keyring.gpg" -o "$keyring" || fail "curl couldn't fetch $address/bunki-archive-keyring.gpg"
cmp -s "$keyring" "$repo/bunki-archive-keyring.gpg" || fail "the keyring fetched over HTTP differs from the built one"
echo "test-repo: fetched the keyring from $address/bunki-archive-keyring.gpg"

# apt as this user: its own state, cache and source list, no system ones.
apt_run() {
  local keyring=$1 state="$work/apt-$RANDOM" log
  shift
  mkdir -p "$state/lists/partial" "$state/cache/archives/partial" "$state/parts" "$state/prefs"
  : > "$state/status"
  printf 'deb [signed-by=%s arch=amd64] %s stable main\n' "$keyring" "$address" > "$state/sources.list"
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
  log=$(grep '^[WE]:' "$state/update.log" || true)
  if [ -n "$log" ]; then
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

# The machine's own apt, as root.
system_update() {
  as_root apt-get update -q > "$work/system-update.log" 2>&1 || { cat "$work/system-update.log" >&2; return 1; }
}
system_install() {
  as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y -q "$@" > "$work/system-install.log" 2>&1 || {
    cat "$work/system-install.log" >&2
    return 1
  }
}

mkdir "$work/fetched"
apt_run "$keyring" download "bunki=$version" > /dev/null || fail "apt couldn't read the repository or download bunki $version"
cmp -s "$deb" "$work/fetched/bunki_${version}_amd64.deb" || fail "apt downloaded a different deb"
echo "test-repo: apt read the repository over HTTP and downloaded bunki $version"

if [ "$real" -eq 1 ]; then
  # The commands packaging/apt/README.md gives a user, with this address.
  as_root install -d -m 0755 /etc/apt/keyrings || fail "couldn't make /etc/apt/keyrings"
  wrote_keyring=1
  curl -fsSL "$address/bunki-archive-keyring.gpg" | as_root tee "$system_keyring" > /dev/null || fail "couldn't write $system_keyring"
  wrote_source=1
  echo "deb [signed-by=$system_keyring arch=amd64] $address stable main" | as_root tee "$system_source" > /dev/null || fail "couldn't write $system_source"
  cmp -s "$system_keyring" "$repo/bunki-archive-keyring.gpg" || fail "$system_keyring differs from the built keyring"
  system_update || fail "apt-get update failed with the bunki source added"
  installed=1
  system_install bunki || fail "apt-get install bunki failed"
  [ "$(installed_version)" = "$version" ] || fail "apt installed bunki $(installed_version), not $version"
  echo "test-repo: apt-get install installed bunki $version from $address"
else
  echo "test-repo: skipped the install, upgrade and system refusal checks; BUNKI_TEST_APT=real runs them as root"
fi

# A later version joins the earlier one.
dpkg --compare-versions 99.0.0 gt "$version" || fail "the later stand-in 99.0.0 doesn't sort above $version"
later=$(stand_in 99.0.0)
"$here/build-repo.sh" "$repo" "$later" > /dev/null
[ "$(grep -c '^Package: bunki$' "$repo/dists/stable/main/binary-amd64/Packages")" -eq 2 ] || fail "the repository doesn't hold both versions"
rm -f "$work/fetched"/*.deb
apt_run "$keyring" download bunki > /dev/null || fail "apt couldn't download the newest bunki"
[ -f "$work/fetched/bunki_99.0.0_amd64.deb" ] || fail "apt's newest bunki isn't 99.0.0"
echo "test-repo: a second version kept the first, and apt picks the newest"

if [ "$real" -eq 1 ]; then
  system_update || fail "apt-get update failed after 99.0.0 was added"
  system_install --only-upgrade bunki || fail "apt-get install --only-upgrade bunki failed"
  [ "$(installed_version)" = 99.0.0 ] || fail "apt upgraded bunki to $(installed_version), not 99.0.0"
  echo "test-repo: apt-get install --only-upgrade took bunki from $version to 99.0.0"
fi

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
if apt_run "$work/other.gpg" 2> /dev/null; then
  fail "apt accepted the repository with another key"
fi
echo "test-repo: apt refused the repository under another key"

if [ "$real" -eq 1 ]; then
  # A newer version is published, but the system trusts another key: apt
  # reports the signature and bunki stays at 99.0.0.
  newest=$(stand_in 99.1.0)
  "$here/build-repo.sh" "$repo" "$newest" > /dev/null
  as_root install -m 0644 "$work/other.gpg" "$system_keyring"
  as_root apt-get update -q > "$work/refused-update.log" 2>&1 || true
  refusal=$(grep -E '^[WE]:' "$work/refused-update.log" | grep -F "$address" | grep -E 'GPG error|NO_PUBKEY|signature|not signed' || true)
  if [ -z "$refusal" ]; then
    cat "$work/refused-update.log" >&2
    fail "apt-get update under another key reported no signature problem for $address"
  fi
  system_install --only-upgrade bunki || fail "apt-get install --only-upgrade bunki failed under another key"
  [ "$(installed_version)" = 99.0.0 ] || fail "apt changed bunki to $(installed_version) under another key"
  echo "test-repo: apt-get update reported the signature under another key, and bunki stayed at 99.0.0"
fi

# An index changed after signing.
printf '\n' >> "$repo/dists/stable/main/binary-amd64/Packages"
rm -f "$repo/dists/stable/main/binary-amd64/Packages.gz"
if apt_run "$keyring" 2> /dev/null; then
  fail "apt accepted an index changed after signing"
fi
echo "test-repo: apt refused an index changed after signing"
echo "test-repo: every check passed"
