#!/usr/bin/env bash
# Builds a signed apt repository holding bunki's deb.
#
#   build-repo.sh <repo dir> <deb>...
#
# Each deb is added to pool/main/b/bunki/ and the indexes are written and
# signed over everything in pool/, so whatever <repo dir> already holds gets
# signed too. Only give it a folder whose every deb you trust: the release
# workflow starts from an empty one holding just the release's deb. The
# result is
#
#   pool/main/b/bunki/bunki_<version>_amd64.deb
#   dists/stable/main/binary-amd64/Packages and Packages.gz
#   dists/stable/Release, InRelease (signed inline) and Release.gpg
#   bunki-archive-keyring.gpg, the public key users point Signed-By at
#
# The signing key is APT_GPG_KEY_ID, looked up in the GnuPG home gpg uses
# (GNUPGHOME). It must sign without a passphrase prompt. Needs apt-ftparchive
# (apt-utils), gpg and dpkg-deb.
set -euo pipefail

fail() {
  echo "build-repo: $*" >&2
  exit 1
}

[ "$#" -ge 2 ] || { echo "usage: build-repo.sh <repo dir> <deb>..." >&2; exit 2; }
repo=$1
shift
key=${APT_GPG_KEY_ID:-}
[ -n "$key" ] || fail "APT_GPG_KEY_ID names no signing key"
for tool in apt-ftparchive gpg dpkg-deb gzip; do
  command -v "$tool" > /dev/null || fail "$tool isn't installed"
done
gpg --batch --list-secret-keys "$key" > /dev/null 2>&1 || fail "gpg has no secret key $key"

suite=stable
component=main
arch=amd64
pool="pool/$component/b/bunki"
mkdir -p "$repo/$pool" "$repo/dists/$suite/$component/binary-$arch"

for deb in "$@"; do
  [ -f "$deb" ] || fail "no deb at $deb"
  package=$(dpkg-deb -f "$deb" Package)
  version=$(dpkg-deb -f "$deb" Version)
  architecture=$(dpkg-deb -f "$deb" Architecture)
  [ "$package" = bunki ] || fail "$deb is package '$package', not bunki"
  [ "$architecture" = "$arch" ] || fail "$deb is for '$architecture', not $arch"
  name="bunki_${version}_${arch}.deb"
  if [ -e "$repo/$pool/$name" ] && ! cmp -s "$deb" "$repo/$pool/$name"; then
    fail "the repository already holds a different $name; a published version can't change"
  fi
  cp "$deb" "$repo/$pool/$name"
  echo "build-repo: added $name"
done

cd "$repo"
packages="dists/$suite/$component/binary-$arch/Packages"
apt-ftparchive --arch "$arch" packages pool > "$packages"
gzip -9 -n -c "$packages" > "$packages.gz"
[ -s "$packages" ] || fail "apt-ftparchive wrote an empty Packages"

# Release lists the index files under dists/<suite>, so it's written beside
# them only once it's complete.
apt-ftparchive \
  -o APT::FTPArchive::Release::Origin=bunki \
  -o APT::FTPArchive::Release::Label=bunki \
  -o APT::FTPArchive::Release::Suite="$suite" \
  -o APT::FTPArchive::Release::Codename="$suite" \
  -o APT::FTPArchive::Release::Architectures="$arch" \
  -o APT::FTPArchive::Release::Components="$component" \
  -o APT::FTPArchive::Release::Description="bunki Desktop" \
  release "dists/$suite" > "dists/$suite/Release.new"
mv "dists/$suite/Release.new" "dists/$suite/Release"

gpg --batch --yes --local-user "$key" --digest-algo SHA512 --clearsign --output "dists/$suite/InRelease" "dists/$suite/Release"
gpg --batch --yes --local-user "$key" --digest-algo SHA512 --armor --detach-sign --output "dists/$suite/Release.gpg" "dists/$suite/Release"
gpg --batch --yes --export --output bunki-archive-keyring.gpg "$key"
[ -s bunki-archive-keyring.gpg ] || fail "gpg exported no public key for $key"

echo "build-repo: $(grep -c '^Package: ' "$packages") packages in $repo, signed by $key"
