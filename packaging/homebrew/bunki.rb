# Homebrew cask template for bunki Desktop. It isn't published anywhere:
# packaging/homebrew/update-cask.sh fills the version and the two zips'
# SHA-256 from a release's checksums.txt, and the result is what a tap would
# carry. The app is ad-hoc signed, not notarized.
cask "bunki" do
  version "@VERSION@"

  on_arm do
    sha256 "@SHA256_ARM64@"

    url "https://github.com/tsukumogami/bunki/releases/download/v#{version}/bunki-#{version}-macos-arm64.zip"
  end
  on_intel do
    sha256 "@SHA256_X64@"

    url "https://github.com/tsukumogami/bunki/releases/download/v#{version}/bunki-#{version}-macos-x64.zip"
  end

  name "bunki"
  desc "Desktop app for starting agent tasks and following each one through"
  homepage "https://github.com/tsukumogami/bunki"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on macos: ">= :sequoia"

  app "bunki.app"

  zap trash: [
    "~/Library/Application Support/bunki",
    "~/Library/Logs/bunki",
    "~/Library/Preferences/dev.tsukumogami.bunki.plist",
    "~/Library/Saved Application State/dev.tsukumogami.bunki.savedState",
  ]
end
