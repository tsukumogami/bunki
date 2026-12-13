# bunki's apt repository

`build-repo.sh` builds a signed apt repository holding bunki's deb, and the
`apt` job in `.github/workflows/release.yml` runs it for each release. That
job does nothing until the repository's owner does the steps below. A
prerelease tag (one with a `-`) never reaches apt.

The repository holds one suite, `stable`, with one component, `main`, for
`amd64`:

```
pool/main/b/bunki/bunki_<version>_amd64.deb
dists/stable/InRelease, Release, Release.gpg
dists/stable/main/binary-amd64/Packages, Packages.gz
bunki-archive-keyring.gpg
```

Each release builds the repository new from its own deb, downloaded from
the GitHub release and checked against that release's `checksums.txt`, and
signs it. Nothing is read back from the bucket, so a file someone puts there
never gets signed. Earlier debs stay in the bucket, but no index names them:
apt offers only the latest release. (`build-repo.sh` can add to an existing
repository; the workflow doesn't use that.)

## Where it's hosted

The deb is about 100 MB, over GitHub Pages' file limit, so the repository
lives in an S3-compatible bucket served over HTTPS, such as Cloudflare R2
with a public custom domain or Amazon S3 behind CloudFront. The job uses the
AWS CLI on the runner with an endpoint URL, so any provider speaking the S3
API works.

## Owner steps

1. Make a signing key used only for this repository, with no passphrase,
   on a machine you trust:

   ```bash
   export GNUPGHOME="$(mktemp -d)"
   gpg --batch --passphrase '' --quick-gen-key 'bunki apt repository <you@example.com>' ed25519 sign 2y
   gpg --armor --export-secret-keys > bunki-apt-private.asc
   gpg --armor --export > bunki-apt-public.asc
   ```

   Keep `bunki-apt-private.asc` offline once it's stored as a secret, and
   note the expiry: the key has to be extended or replaced before then.

2. Make the bucket, serve it at a public HTTPS address, and make an access
   key that can list, read and write that bucket only.

3. In the repository's Settings, under Secrets and variables, Actions, add
   these secrets:

   - `APT_GPG_PRIVATE_KEY`: the contents of `bunki-apt-private.asc`
   - `APT_S3_ACCESS_KEY_ID` and `APT_S3_SECRET_ACCESS_KEY`: the bucket's
     access key

   and these variables:

   - `APT_S3_ENDPOINT`: the S3 API endpoint, for R2
     `https://<account id>.r2.cloudflarestorage.com`
   - `APT_S3_BUCKET`: the bucket's name
   - `APT_PUBLISH`: `true`, last, once everything else is in place

   With `APT_PUBLISH` set and anything else missing, the job warns and
   publishes nothing.

4. Push a release tag, or run the job again on the latest release, and check
   that `<public address>/dists/stable/InRelease` is there.

A user then adds the repository with:

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL <public address>/bunki-archive-keyring.gpg | sudo tee /etc/apt/keyrings/bunki-archive-keyring.gpg > /dev/null
echo "deb [signed-by=/etc/apt/keyrings/bunki-archive-keyring.gpg arch=amd64] <public address> stable main" | sudo tee /etc/apt/sources.list.d/bunki.list
sudo apt update
sudo apt install bunki
```

and takes later releases with `sudo apt update` and `sudo apt upgrade`.

## Testing

`test-repo.sh [<deb>]` makes a signing key for the run, builds a repository
with the deb (or a small stand-in) and checks the signatures with gpgv. It
then serves the repository with `python3 -m http.server` on 127.0.0.1 at a
free port, fetches `bunki-archive-keyring.gpg` from that address with curl
(it must match the built one byte for byte), and points apt at the address
with the same source line as above. Run as the current user, apt must read
the repository and download the same deb back, pick a later version once
one is added, and refuse the repository under another key or with an index
changed after signing.

With `BUNKI_TEST_APT=real`, which needs root or sudo without a password, it
also runs the commands above against the system's apt: it writes the keyring
and `/etc/apt/sources.list.d/bunki.list`, installs bunki with
`apt-get install`, upgrades it to a later stand-in with
`apt-get install --only-upgrade`, and with the other key's keyring in place
checks that `apt-get update` reports the signature and bunki isn't
upgraded. It won't start when bunki is installed or either file exists, and
on exit it removes bunki and both files and runs `apt-get update`. Without
the variable it touches nothing outside its scratch folder and says it
skipped those checks. CI runs it with the variable on the deb each pull
request builds.
