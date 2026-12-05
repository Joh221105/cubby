# Architecture

How Cubby works, for someone about to read or change the code. [`DECISIONS.md`](../DECISIONS.md) records why each choice was made; [`Cubby.md`](../Cubby.md) is the original spec, including parts that aren't built.

- [The shape of it](#the-shape-of-it)
- [Process supervision](#process-supervision)
- [From source to installed app](#from-source-to-installed-app)
- [What's on disk](#whats-on-disk)
- [Trust boundaries](#trust-boundaries)

## The shape of it

All behavior lives in Go packages under [`internal/`](../internal). The desktop app ([`desktop/`](../desktop)) and the CLI ([`internal/cli`](../internal/cli)) are front ends over the same [`library.Library`](../internal/library/library.go), so anything the UI can do is testable without a window.

| Package | Responsibility |
| --- | --- |
| [`library`](../internal/library) | The core: import, review, install, set up, launch, stop, versions, exports |
| [`manifest`](../internal/manifest) | `cubby.toml` schema 1: parser, validator, `$CUBBY_*` expansion |
| [`scaffold`](../internal/scaffold) | Drafts a `cubby.toml` by inspecting a project (`cubby init`) |
| [`proc`](../internal/proc) | Starts a program so that its whole process tree can be stopped |
| [`staticserve`](../internal/staticserve) | Serves a static site on localhost |
| [`toolchain`](../internal/toolchain) | Downloads and caches Node, uv, and Python |
| [`snapshot`](../internal/snapshot) | Copies a folder while hashing it |
| [`archive`](../internal/archive) | Unpacks `.tar.gz` and `.zip` |
| [`bundle`](../internal/bundle) | Writes and reads `.cubby` files |
| [`github`](../internal/github) | References, the REST API, device-flow sign-in, the OS keychain |
| [`store`](../internal/store) | SQLite: apps, versions, sessions, collections, migrations |
| [`layout`](../internal/layout) | Where everything lives on each OS |

The UI is React in a system WebView. It calls Go methods through generated TypeScript bindings, which are committed; CI rebuilds them and fails if they differ. It never runs a command or opens a file itself. When the library changes, Go sends an event and the UI reloads ([`desktop/library.go`](../desktop/library.go)).

## Process supervision

Most small web apps are trees: `npm` starts `node`, which may start a bundler. Stopping the PID you launched leaves the rest running and holding the port. Walking the tree to kill each child races with new children being started. [`internal/proc`](../internal/proc) uses the grouping each OS offers instead, behind one small type, [`proc.Group`](../internal/proc/proc.go).

| | macOS ([`proc_unix.go`](../internal/proc/proc_unix.go)) | Windows ([`proc_windows.go`](../internal/proc/proc_windows.go)) |
| --- | --- | --- |
| Group | The app leads a new process group | The app is in a Job Object |
| Joining | Children inherit the group | Children join the job |
| The startup race | None: the group exists before the program runs | The process starts suspended, joins the job, then resumes through `NtResumeProcess`, so it can't start a child first |
| Polite stop | `SIGTERM` to the group | `WM_CLOSE` to the job's visible windows; a job with none is terminated at once |
| Forced stop, after 5 seconds | `SIGKILL` to the group | `TerminateJobObject` |
| If Cubby dies | The group keeps running; the next start finds it | Closing the job's last handle kills everything in it |

When the program exits by itself, whatever it left in its group is killed as well.

**Launching** ([`launch.go`](../internal/library/launch.go)). One instance per app: launching a running app returns its URL. Otherwise Cubby picks a port (the manifest's fixed `port`, else one derived from the app's ID so that browser storage survives relaunches, else any free one), puts the app's toolchains first on `PATH`, sets `CUBBY_PORT`, `CUBBY_DATA_DIR`, and `CUBBY_APP_ID`, and starts the command with its output going to a new log file. A web server is *starting* until its readiness URL answers with any HTTP status, and is stopped if it exits or times out first. Static sites have no process: Cubby serves them itself.

**Shells.** Commands run through `/bin/sh -c` or `cmd.exe /d /s /c`. Those disagree about variables, so Cubby fills in `$CUBBY_*` before the shell sees the command, and one manifest works on both ([`vars.go`](../internal/manifest/vars.go)). Native apps run directly, with no shell; for a macOS `.app`, Cubby runs the executable its `Info.plist` names, so it holds the app's real PID rather than `open`'s.

**How a launch ended.** Every launch is a row in `sessions`, closed as `stopped`, `exited`, `crashed`, or `lost`. A crash keeps the last 50 lines of stderr ([`sessions.go`](../internal/library/sessions.go)).

**After a hard quit.** Sessions still open when Cubby starts belong to a Cubby that died. PIDs get reused, so each session also stores the process's start time as the OS reported it, and [`KillLeftover`](../internal/proc/leftover_darwin.go) kills the group when both match. If the leader is gone but its group still exists, the group can only be the app's own leftovers, because a group ID isn't reused while the group exists. If the PID now leads someone else's group, it is left alone. On Windows the Job Object has normally done this already.

**App windows.** A web app opens in a *viewer*: Cubby's own executable started again as a separate process, with one window and no services ([`viewer.go`](../desktop/viewer.go)). Closing it stops the app, and stopping the app closes it.

**Tests.** [`proc_test.go`](../internal/proc/proc_test.go) uses the test binary as a parent that starts a child, and checks that both are gone. [`TestNoOrphansAfterStop`](../internal/library/gate1_test.go) launches a fixture app per runtime with real Node and Python, stops it, and checks that every process in its tree is gone. It needs `CUBBY_NETWORK_TESTS=1`, which CI sets on macOS and Windows.

**Limits.** On macOS, a program that moves itself to a new process group or session escapes the group. On Windows, console programs get no polite stop.

## From source to installed app

```mermaid
flowchart LR
    folder["Local folder"] --> validate
    gh["GitHub repository"] -->|"resolve to a commit, download"| staging
    file[".cubby file"] -->|"check every hash, unpack"| staging
    staging["staging/"] --> svalidate["Validate cubby.toml"]
    svalidate --> review{"Review"}
    review -->|"decline"| gone["Deleted"]
    review -->|"accept"| copy
    validate["Validate cubby.toml"] --> copy["Copy and hash"]
    copy --> rename["Rename into apps/"]
    rename --> record["Record version, make it current"]
    record --> setup["Setup, in the background"]
    setup --> ready["Ready or Setup failed"]
```

**The manifest.** [`internal/manifest`](../internal/manifest) decodes into a generic map and checks each key by hand, taking positions from the TOML syntax tree, so one run reports every schema problem with its line, its column, and a fix. The invalid fixtures in [`testdata/invalid`](../internal/manifest/testdata/invalid) mark the exact line each error belongs on.

**GitHub** ([`library/github.go`](../internal/library/github.go)). With no `@ref`, Cubby takes the latest release, or the default branch if there are none. Either way the reference is resolved to a commit SHA first, and that commit's archive is downloaded through the API, so no Git is needed. GitHub answers "not found" for both missing and private repositories; Cubby turns that into what to do about it.

**`.cubby` files** ([`bundle.go`](../internal/bundle/bundle.go)). A zip holding `cubby.json` (the app's ID, version, content hash, and every file's SHA-256) and the files. Reading refuses paths and links that leave the app, files that aren't listed, files that don't match, and more than 4 GB unpacked. The header's ID and version must also match the `cubby.toml` inside.

**The review** ([`Review`](../internal/library/github.go)) is built from the staged files themselves, not from a separate API read that could differ. It lists the source, the runtime, the declared network use, the setup steps, the launch command, and the environment variables. For an installed app it adds what changes ([`changes.go`](../internal/library/changes.go)) and says if the source is different from before. `Install` takes only the ID of a review that was prepared, and each ID works once. Downloads nobody reviewed are deleted after a day.

**Local folders skip the review.** A folder on your own machine is treated as yours.

**Copying** ([`snapshot.go`](../internal/snapshot/snapshot.go)) reads each file once, writing and hashing in the same pass, into a hidden folder next to its destination. The rename into place is the last step, so a half-finished copy never looks installed. The hash covers paths, contents, the executable bit, and link targets, but not timestamps, so re-importing unchanged code adds nothing. Links must stay inside the app.

**Setup** ([`setup.go`](../internal/library/setup.go)) installs the toolchains, builds the runtime's own environment through a small per-runtime adapter ([`runtimes.go`](../internal/library/runtimes.go)), then runs `[setup].run` in its own process group. Output goes to a log. Setup that was interrupted shows as failed on the next start.

**Toolchains** ([`internal/toolchain`](../internal/toolchain)). Node comes from nodejs.org and uv from its GitHub release, both checked against published SHA-256 sums and unpacked into a staging folder first. uv is pinned and told to use only Pythons it manages, so nothing depends on what's installed on the machine.

**Versions** ([`versions.go`](../internal/library/versions.go)). Every version keeps its own folder, including its environment. Rolling back changes which one is current and reinstalls nothing. All versions of an app share its data folder, which a rollback doesn't touch: if an update changed its data in a way the old version can't read, rolling back doesn't undo that.

## What's on disk

Under `~/Library/Application Support/Cubby` on macOS or `%LOCALAPPDATA%\Cubby` on Windows; `CUBBY_HOME` overrides it ([`layout.go`](../internal/layout/layout.go)).

```text
Cubby/
  cubby.db                       SQLite (WAL mode)
  apps/<app id>/
    0.4.0+a1b2c3d/               version + the start of its content hash
      cubby.toml, the app's files
      .cubby/files.json          every imported file and its hash
      .venv/, node_modules/, ... added by setup
  data/<app id>/                 CUBBY_DATA_DIR, shared by every version
  logs/<app id>/                 one file per setup and per launch
  toolchains/
    node/<version>/  python/  uv/<version>/  cache/
  staging/<review id>/           downloads waiting for a review
```

A version's imported files are treated as fixed, but nothing makes the folder read-only: setup writes into it, and so can the app. `.cubby/files.json` is what lets an export include exactly the imported files, never setup output. An export hashes each file again as it writes it, and fails if one has changed.

The current version is a database pointer rather than a symlink, which needs extra privileges on Windows. The schema version is SQLite's `user_version`; [migrations](../internal/store/migrations) are numbered SQL files, each applied in one transaction with its version bump, and a database from a newer Cubby is refused ([`migrate.go`](../internal/store/migrate.go)). A test upgrades from every earlier schema and compares the result with a fresh install ([`store_test.go`](../internal/store/store_test.go)).

## Trust boundaries

Cubby doesn't sandbox apps. [`SECURITY.md`](../SECURITY.md) has the full threat model; this is where the boundaries sit in the code.

```mermaid
flowchart TB
    subgraph outside["Written by someone else"]
        ghsrc["GitHub archive"]
        cubbyfile[".cubby file"]
        link["cubby:// link"]
        content["App images and README"]
        page["App's web page"]
    end
    subgraph cubby["Cubby, with the user's permissions"]
        checks["Unpack and validate"]
        review{"Install review"}
        window["Cubby's window"]
        services["Go services"]
        viewer["Viewer process, no services"]
    end
    app["Installed app, also with the user's permissions"]
    ghsrc --> checks
    cubbyfile --> checks
    link -->|"can only open a review"| review
    checks --> review
    review -->|"user accepts"| app
    content -->|"images only, no raw HTML"| window
    window --> services
    page --> viewer
    services -->|"start and stop"| app
```

1. **Getting in.** Links, opened files, dropped files, and typed references all end at the same review ([`sharing.go`](../desktop/sharing.go)); a link can't install anything.
2. **Unpacking.** Archive entries whose names or link targets point outside the destination are refused ([`archive.go`](../internal/archive/archive.go), [`bundle.go`](../internal/bundle/bundle.go)).
3. **Cubby's window** can call services that start programs, so nothing an app ships may run script there. Only image types are served from an app's folder, with `nosniff` and a sandboxing content security policy ([`files.go`](../desktop/files.go)). READMEs render without raw HTML and don't load remote images.
4. **App pages** get a separate process, because Wails doesn't check where a call to a service comes from. In a viewer there are no services to call.
5. **Secrets.** The GitHub token lives in the OS keychain ([`session.go`](../internal/github/session.go)). Sign-in uses the device flow with a GitHub App, so there is no client secret and no password.
6. **After the review there is no boundary.** An installed app runs as the user, with Cubby's environment.
