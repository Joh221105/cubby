# Security

## Reporting a vulnerability

Please report privately through GitHub: [open a private vulnerability report](https://github.com/Joh221105/cubby/security/advisories/new), or use **Report a vulnerability** on the repository's Security tab. If that isn't available to you, open an issue that only asks for a private way to get in touch, with no details.

Say what you did, what happened, which commit or release, and which OS. A `cubby.toml` or `.cubby` file that reproduces it helps most. This is a one-person project with no response-time promise.

Only the latest commit on the default branch is maintained; there are no supported older versions.

## The threat model, plainly

**An app you install runs with your permissions.** Cubby does not sandbox apps. Once you install one, its setup and launch commands can read your files, use your network, and start other programs, the same as if you had cloned its repository and run the commands yourself.

**The install review is the control.** For apps from GitHub and from `.cubby` files, Cubby downloads or unpacks the app into a staging folder, validates it, and shows where it came from, its runtime, the network use it declares, its setup steps, its launch command, and its environment variables. Nothing from the app runs until you accept. Updates get the same review, plus what changed. The review decides whether code runs at all; it doesn't limit what the code does afterwards.

What the review does not do:

- **It shows commands, not code.** `npm ci && npm run build` looks the same whatever the app's scripts, or its dependencies' install scripts, do. Read the source of anything you don't trust.
- **`network` is a declaration.** Cubby shows it; nothing enforces it.
- **A `.cubby` file has no verified author.** Its hashes show that the file is internally consistent, not who made it. Anyone who edits a file can write new hashes to match.
- **A GitHub publisher is an account name**, reported by GitHub. Cubby can't tell whether the account was compromised.
- **Adding a local folder isn't reviewed.** Choosing a folder, dropping one on the window, or `cubby import <folder>` starts its setup straight away, on the assumption that a folder on your machine is yours. `cubby import --yes` skips the review for GitHub and `.cubby` files too.

## What Cubby does try to guarantee

These are the boundaries where a bug is a vulnerability worth reporting:

| Boundary | Intended behavior | Code |
| --- | --- | --- |
| Before the review is accepted | Nothing from a GitHub app or `.cubby` file runs, whichever way the install was started (link, file, drop, or command) | [`internal/library/github.go`](internal/library/github.go), [`internal/library/files.go`](internal/library/files.go) |
| Unpacking | An archive can't write outside its destination folder | [`internal/archive`](internal/archive), [`internal/bundle`](internal/bundle), [`internal/snapshot`](internal/snapshot) |
| `.cubby` contents | Every file is listed and matches its SHA-256; nothing unlisted is accepted | [`internal/bundle/bundle.go`](internal/bundle/bundle.go) |
| Replacing an installed app | Installing an app ID that came from a different source says so in the review | [`internal/library/github.go`](internal/library/github.go) |
| Cubby's window | An app's images and README can't run script in it; remote README images aren't loaded | [`desktop/files.go`](desktop/files.go), [`Readme.tsx`](desktop/frontend/src/components/Readme.tsx) |
| App windows | An app's page runs in a separate process that exposes none of Cubby's services | [`desktop/viewer.go`](desktop/viewer.go) |
| GitHub sign-in | The token is kept in the macOS Keychain or Windows Credential Manager, never in Cubby's database | [`internal/github/session.go`](internal/github/session.go) |
| Toolchain downloads | Node and uv archives must match their published SHA-256 | [`internal/toolchain/download.go`](internal/toolchain/download.go) |
| Updating Cubby | An installed Cubby only installs an update signed with the Ed25519 key it was built with; an unsigned update, or one signed with another key, is refused | [`desktop/selfupdate.go`](desktop/selfupdate.go), [`internal/updatesig`](internal/updatesig) |

## Known limits

- The toolchain checksums come from the same servers as the downloads, so they catch corruption, not a compromised server.
- Apps inherit the environment Cubby was started with. If you set `CUBBY_GITHUB_TOKEN`, or keep other secrets in your environment, apps can read them.
- A signed-in user's keychain entry is readable by programs running as that user, as the OS allows. An installed app is such a program.
- Release builds are unsigned: macOS builds are only ad-hoc signed and not notarized, and Windows builds have no signature. The first download is only as trustworthy as GitHub; updates after it are checked against Cubby's own update key.
- Whoever holds the update signing key (the `CUBBY_UPDATE_SIGNING_KEY` secret of the `release` environment) can ship an update every installed Cubby accepts.
