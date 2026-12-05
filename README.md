# Cubby

A desktop launcher for macOS and Windows that turns scattered personal projects into one app library. Each app describes itself in a small `cubby.toml`. Cubby validates it, provisions the Node or Python it asks for, and launches, tracks, and stops it with one click. Apps can be shared privately, through a private GitHub repository or a single `.cubby` file, without hosting anything.

It is written in Go, with a React and TypeScript UI in a [Wails v3](https://github.com/wailsapp/wails) window, and a CLI over the same core.

**Where it stands:** importing, managed runtimes, process supervision, the library UI, GitHub installs with sign-in for private repositories, rollback, `.cubby` sharing, uninstall, Free up space, and signed self-updates are built (milestones M0 to M6, apart from the demo and write-up). Signed installers are not. [Limitations](#limitations) lists the rest. [`Cubby.md`](Cubby.md) is the spec and roadmap, and [`DECISIONS.md`](DECISIONS.md) records why things are built the way they are.

## Why it exists

AI-assisted coding makes small apps cheap to build, but each one lands in its own folder with its own setup and its own "how do I run this again?". They are also awkward to give to one other person: a hosted deployment is too much, and "install Node, clone this, run these four commands" is too little. Cubby makes an app something you install once, launch from a library, and hand to the people you choose.

## Architecture

```mermaid
flowchart TB
    ui["Desktop UI<br/>React + TypeScript"] -->|"generated bindings"| services["Wails services"]
    services --> core
    cli["cubby CLI"] --> core

    subgraph core["Go core"]
        library["library<br/>import, review, launch, versions"]
        manifest["manifest<br/>parse and validate"]
        proc["proc<br/>process trees"]
        toolchain["toolchain<br/>Node, uv, Python"]
        sources["github, bundle,<br/>archive, snapshot"]
        store["store<br/>SQLite"]
        library --> manifest
        library --> proc
        library --> toolchain
        library --> sources
        library --> store
    end

    proc -->|"process group or Job Object"| apps["Running apps"]
    services -->|"separate process, no services"| viewer["App windows"]
    viewer -->|"localhost"| apps
    sources --> gh["GitHub and .cubby files"]
    toolchain --> dl["nodejs.org, uv releases"]
    store --> db[("cubby.db")]
```

The UI never runs commands or touches files; it only calls Go services. [`docs/architecture.md`](docs/architecture.md) goes through process supervision, the import pipeline, the on-disk layout, and the trust boundaries.

## The hard parts

**Stop has to mean stopped, on two very different operating systems.** A web app is usually a tree (`npm` starts `node`, which may start a bundler), and killing one PID orphans the rest. On macOS each app leads its own process group. On Windows it is created suspended, put in a kill-on-close Job Object, and only then resumed, so it can't start a child outside the job. If Cubby itself is killed, Windows closes the job and ends its apps; on macOS they live on, so the next start finds them by PID *and* OS start time, which keeps a reused PID from being killed by mistake. A test launches an app of each runtime with real Node and Python and checks that no process survives Stop; CI runs it on both systems.
[`proc_unix.go`](internal/proc/proc_unix.go) · [`proc_windows.go`](internal/proc/proc_windows.go) · [`leftover_darwin.go`](internal/proc/leftover_darwin.go) · [`gate1_test.go`](internal/library/gate1_test.go)

**Installing other people's code without running it first.** GitHub apps and `.cubby` files are downloaded or unpacked into staging, validated, and shown for review: the source, the runtime, the declared network use, the setup steps, and the launch command. Nothing from the app runs until the user accepts, and an update shows what changed. GitHub versions are pinned to a commit. Reusing another app's ID from a different source is called out, so an app can't be quietly replaced.
[`library/github.go`](internal/library/github.go) · [`changes.go`](internal/library/changes.go) · [`github_test.go`](internal/library/github_test.go)

**A window that can start programs must not run an app's code.** Wails doesn't check where a service call comes from, so a web app in one of Cubby's own windows could launch or stop other apps. Each web app gets a viewer instead: Cubby's executable started again as a separate process with no services. App images are served by type, with a sandboxing content security policy, and READMEs render without raw HTML.
[`viewer.go`](desktop/viewer.go) · [`files.go`](desktop/files.go) · [`Readme.tsx`](desktop/frontend/src/components/Readme.tsx)

**A file format that carries its own contents list.** A `.cubby` file holds exactly the files that were imported, never setup output or the sharer's data, because each import records what it copied. Reading one checks every file's SHA-256 and refuses unlisted files, paths that leave the app, and more than 4 GB unpacked.
[`bundle.go`](internal/bundle/bundle.go) · [`snapshot.go`](internal/snapshot/snapshot.go) · [`bundle_test.go`](internal/bundle/bundle_test.go)

**Runtimes that don't depend on the machine.** Node comes from nodejs.org and Python from a pinned uv. Both downloads are checked against published checksums, cached, and unpacked through a staging folder so a half-finished install never looks real. Each installed version keeps its own environment, which is what makes rollback a pointer change.
[`internal/toolchain`](internal/toolchain) · [`runtimes.go`](internal/library/runtimes.go) · [`versions.go`](internal/library/versions.go)

**Errors a person can act on.** The validator reports every schema problem at once, each with its line and a suggested fix. The test fixtures mark the line where each error is expected, and a test fails any error that has no fix.
[`internal/manifest`](internal/manifest) · [`testdata/invalid`](internal/manifest/testdata/invalid)

```text
$ cubby validate ./textbook
textbook/cubby.toml:5:1: error: `app.id` must be a reverse-DNS id, got "Textbook"
    fix: use lowercase dot-separated names that stay the same forever, e.g. "dev.yourname.appname"

Invalid: 1 error, 0 warnings
```

## ML evaluation results

<!-- ML-EVAL:START. The integrator replaces everything between these markers with measured results: what was evaluated, on what data, how, and what it can't show. -->

> **Not filled in yet.** This section is reserved for measured results. Until they're here, Cubby makes no claims about any machine learning feature.

<!-- ML-EVAL:END -->

## Limitations

- **Apps aren't sandboxed.** An installed app runs with the user's permissions. The review shows the commands, not what the code behind them does. [`SECURITY.md`](SECURITY.md) has the threat model.
- **`network` is declared, not enforced.** Cubby shows what an app says it uses.
- **`.cubby` files are unsigned.** Hashes catch damage and inconsistent edits, but say nothing about who made the file.
- **Adding a local folder isn't reviewed.** Its setup starts straight away.
- **Cubby's own builds are unsigned**, so macOS and Windows warn about them the first time. Updates after that come from inside Cubby and are checked against its own update key.
- **Rollback doesn't roll back data.** All versions of an app share one data folder.
- **A macOS app that moves to a new process group or session escapes Stop.** On Windows, console programs are ended without a chance to clean up.
- **`cli` apps validate but can't be added**, because Cubby doesn't open a terminal for them.
- **macOS 13 or newer and Windows 10 or newer only.** The release workflow builds Windows for 64-bit Intel and AMD.

## The manifest

```toml
schema = 1

[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "1.0.0"
network = "none"

[runtime]
kind = "static"          # native | static | python | node

[launch]
type = "static-site"     # window | web-server | static-site | cli
root = "site"
```

[`examples/textbook`](examples/textbook) is a complete app. `cubby init` drafts a commented manifest from a project's files.

## Try it

```sh
go run ./cmd/cubby import examples/textbook   # copies it into your library
cd desktop && wails3 dev                       # then press Play
```

To add one of your own projects:

```sh
cubby init ~/dev/myapp       # drafts a commented cubby.toml from the project's files
cubby validate ~/dev/myapp   # check it
cubby import ~/dev/myapp     # copy it in and set it up (downloads its Node or Python)
```

From GitHub (the latest release, or the default branch; add `@tag`, `@branch`, or `@commit` to choose):

```sh
cubby import github:owner/repo   # shows what it will run, then asks
cubby login                      # for private repositories
```

Updating, rolling back, and sharing as a file:

```sh
cubby update dev.you.myapp          # from its folder, or a reviewed GitHub update
cubby versions dev.you.myapp
cubby rollback dev.you.myapp        # back to the version before
cubby export dev.you.myapp          # writes MyApp-1.0.0.cubby; anyone can `cubby import` it
cubby uninstall dev.you.myapp       # keeps its data; --delete-data removes that too
cubby clean --dry-run               # what Free up space would remove
```

Private repositories need the Cubby GitHub App installed on them, with each person who installs invited as a collaborator.

## Development

Requires Go 1.27 (the version in [`go.mod`](go.mod), or a newer patch), Node 24+, and the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```text
cmd/cubby/   the CLI's main
internal/    the core packages, described in docs/architecture.md
desktop/     the desktop app; its UI is in desktop/frontend
examples/    sample apps to import
```

```sh
# Go: tests, lint, CLI
go test ./cmd/... ./internal/... ./desktop
CUBBY_NETWORK_TESTS=1 go test -run 'Real|NoOrphans' ./internal/...   # downloads real Node, uv, and Python
golangci-lint run
go run ./cmd/cubby validate path/to/app
.github/scripts/fuzz-smoke.sh                            # every fuzz target, briefly
node .github/scripts/check-doc-links.mjs                 # links in the docs

# Desktop app
cd desktop
wails3 dev      # live-reloading app
wails3 build    # binary in desktop/bin
wails3 task darwin:package:universal:dmg   # macOS disk image, for both architectures
wails3 task windows:package ARCH=amd64     # Windows installer (needs NSIS)

# UI only, in a browser, with a sample library
cd desktop/frontend
npm install
npm run dev     # http://127.0.0.1:9245
npm test && npm run lint && npm run typecheck
```

`CUBBY_HOME` points Cubby at a different data folder, which is handy for testing without touching your real library.

GitHub sign-in uses the Cubby GitHub App ("Cubby Launcher"), whose public client ID is built into `internal/github`. To sign in with your own App instead, set `CUBBY_GITHUB_CLIENT_ID` when running; register it with Contents and Metadata read-only, no webhook, and "Enable Device Flow" on. `CUBBY_GITHUB_TOKEN` uses a token directly instead of signing in.

To click through the real app, with its Go side, in a browser (useful for automated UI checks), build it in Wails server mode: `go build -tags server,production -o /tmp/cubby-server ./desktop` after `npm run build`, then open http://localhost:8080. Native dialogs, like Add app's folder picker, need the desktop build.

[CI](.github/workflows/ci.yml) tests and builds on macOS and Windows, scans dependencies for known vulnerabilities, runs any fuzz targets briefly, and reports Go coverage. Pushing a `v*` tag runs the [release workflow](.github/workflows/release.yml), which builds unsigned installers, the CLI, and the update archives an installed Cubby downloads, signs the update archives on tag builds with the `release` environment's `CUBBY_UPDATE_SIGNING_KEY` secret, and leaves a draft release for a person to publish; started by hand, it is a dry run that only uploads the files. Release builds check GitHub Releases at startup and every 6 hours and offer an update in the status bar; local builds never update themselves (D-051).
