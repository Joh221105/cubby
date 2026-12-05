#!/usr/bin/env bash
# Prints the fixed part of a release's notes. GitHub appends the changes.
#
#   .github/scripts/release-notes.sh <version> <attested: true|false> <owner/repo>
set -euo pipefail
version="$1" attested="$2" repo="$3"

cat <<NOTES
## Downloads

| File | For |
| --- | --- |
| \`Cubby-$version-macos-universal.dmg\` | macOS 13 or newer, Apple silicon and Intel |
| \`Cubby-$version-windows-amd64-installer.exe\` | Windows 10 or newer, 64-bit Intel/AMD |
| \`cubby-cli-$version-macos-universal.tar.gz\` | The \`cubby\` command on macOS |
| \`cubby-cli-$version-windows-amd64.zip\` | The \`cubby\` command on Windows |
| \`Cubby-$version-*-update.zip\` and \`.sig\` | Used by Cubby to update itself; you don't need to download them |

## These builds are unsigned

Cubby has no Apple Developer ID or Windows code-signing certificate. The macOS app is only ad-hoc signed and isn't notarized, and the Windows installer has no signature. macOS and Windows will warn about an unverified publisher, and they're right: neither can tell you who made these files. Check a download before deciding whether to trust it.

Updates from inside Cubby are different: each update archive is signed with Cubby's own update key, and an installed Cubby refuses an update whose signature doesn't match the key it was built with.

## Checking a download

\`\`\`sh
shasum -a 256 <file>              # macOS
certutil -hashfile <file> SHA256  # Windows
\`\`\`

The result must match the file's line in \`SHA256SUMS\`. That catches a damaged download; it can't catch someone who replaced both files.
NOTES

if [ "$attested" = true ]; then
  cat <<NOTES

Each file also has a build provenance attestation, which shows that this repository's release workflow built it:

\`\`\`sh
gh attestation verify <file> --repo $repo
\`\`\`
NOTES
else
  cat <<NOTES

There is no build provenance attestation for this release, because the repository was private when it was built.
NOTES
fi
