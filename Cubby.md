# Cubby: App Launcher Spec

Oct 31, 2026 · @John

## Overview

Cubby is a desktop launcher for macOS and Windows that turns scattered personal projects into one Steam-style library. Each app describes itself in a small `cubby.toml` manifest; Cubby copies it into a managed library, provisions its runtime (Python, Node, or none), and launches, tracks, and stops it with one click.

The problem: AI-assisted coding makes it cheap to build small apps, but each one ends up in its own folder with its own entry point, its own setup steps, and its own "how do I run this again?" moment. Nothing ties them together, and nothing makes them easy to hand to someone else.

Cubby is for local-first apps: everything an app needs to run ships in its folder or repo, and it never depends on a server someone has to host. That is what makes sharing cheap. A friend installs John's interactive textbook from its GitHub link and gets the same app, offline, with no hosting bill.

**Differentiator: private sharing.** An app can go to the people John chooses, one or many, without being public on the internet: through a private GitHub repo they've been invited to, or as a single `.cubby` file sent any way you like. No public listing, no server, no hosting. v1 starts with John's own apps, imported from local folders or GitHub, and private sharing is the first thing it does for other people. "Cubby" is a working name.

## Prior art

Pinokio is the closest existing product and the one to study. Cubby's difference is a personal library of your own apps, described by a declarative manifest, rather than a catalog of popular AI tools installed by scripts.

| Product | What it does | Where Cubby differs |
| --- | --- | --- |
| [Pinokio](https://thegtmdirectory.com/tools/pinokio) | One-click install and launch of open-source AI apps from GitHub; bundles Python, Node, Git, uv, and Conda; opens each app's web UI | Built around a public catalog of AI tools and imperative install scripts, not a library of apps you made |
| [Stability Matrix](https://github.com/LykosAI/StabilityMatrix) | Package manager and launcher for Stable Diffusion UIs, with bundled Git and Python | One domain, curated packages |
| [Google Play personal library](https://9to5google.com/2026/10/13/google-play-vibe-coded/) | Launch your own vibe-coded Android apps across devices; private sharing with a security review is coming | Android only, tied to Google's tools |
| [lost.js](https://github.com/grothkopp/lost.js) | Framework for zero-backend, shareable vibe-coded web apps | A way to build apps, not to run and organize them; a good fit for Cubby's static runtime |
| Lovable, Bolt, and similar builders | Share apps by deploying them to hosting | Needs hosting and accounts; Cubby apps run locally |

Takeaways for Cubby: Pinokio confirms that "paste a GitHub repo, get a running app" with bundled toolchains is workable on real users' machines. Its model is a public catalog, while Cubby's bet is sharing desktop apps with chosen people before (or instead of) going public. Google Play adding private sharing for vibe-coded Android apps suggests that demand is real. A declarative manifest also matters here: it is easier to review before running than an install script.

## Goals and non-goals

**Goals for v1**

- Any local-first app (web, Python, Node, native) can be added from a local folder or a GitHub repo, as long as it has a `cubby.toml` at its root.
- Any app can be shared with a chosen group, from one person to a whole class, without being public: through a private GitHub repo they can access, or as a single .cubby file. Public repos work too, so going public later is just flipping the repo's visibility.
- Launch any app with one click or one keystroke, on macOS and Windows, with no manual setup on a fresh machine.
- Each app runs in an isolated, Cubby-managed environment; no app can break another by changing a shared Python or Node install.
- Running apps are visible, stoppable, and web apps open in the browser on the right port automatically.
- The library is pleasant to browse: collections, recents, rich app pages, fast search.
- The on-disk package format is stable and versioned so it can later be zipped and signed.

**Non-goals for v1**

- Apps that need a hosted backend. An app may call public services (declared as `network = "required"`), but nothing in Cubby assumes a server John runs.
- Accounts, cloud sync, or any Cubby server component. GitHub sign-in is the only account, and it is optional.
- A public catalog or discovery page (stretch milestone M8).
- Signed bundles. v1 `.cubby` files are unsigned and say so on the review screen (stretch milestone M7).
- Sandboxing. Shared apps run with the user's permissions; v1 relies on a review screen before anything runs (see Risks).
- Live editing in place. Imported apps are snapshots; "Update from source" re-imports.
- Linux support.

## Decisions so far

| Question | Decision | Consequence |
| --- | --- | --- |
| Audience | John first, then private sharing with specific people | No auth or server; untrusted code arrives in v1, so a review screen is required |
| App scope | Local-first apps only | No "remote" launch type; manifests declare network use |
| Sources | Local folders, GitHub repos (public or private), .cubby files | One import pipeline with three front doors |
| App types | Web, Python, Node/Electron, native | Four runtime adapters behind one interface |
| Onboarding | Manifest file per app | `cubby.toml` is the contract; a validator is core infrastructure |
| Platforms | macOS and Windows | Every process, path, and signing behavior is tested on both |
| Dependencies | Fully managed | Cubby owns Python and Node toolchains and per-app environments |
| Running apps | Track and stop | Supervisor tracks process trees, ports, and readiness; no log viewer in v1 |
| Library | Collections, recents, app pages, search | Local database plus a command palette |
| Sharing | Private first (the differentiator), public later | Private repos and .cubby files in v1; signing and a public catalog are stretch |
| App storage | Copy into library | Import snapshots source; GitHub versions pin a commit SHA |
| Stack | Go + Wails v3 (changed from Tauri 2 + Rust; see D-001 in DECISIONS.md) | Go core shared by the desktop app and CLI (see Recommended stack) |
| Goal | Portfolio piece | Tests, CI, signed builds, and a write-up are part of the scope |
| Timeline | Milestones, not dates | Ambitious scope, cut by milestone |

## Recommended stack

Build Cubby with Go and Wails v3: a Go core that owns files, processes, and toolchains, and a React + TypeScript UI in the system WebView. The hard parts of this project are process supervision, filesystem work, and cross-platform packaging, and those belong in the Go core rather than in the UI layer.

| Layer | Choice | Why |
| --- | --- | --- |
| App shell | Wails v3 | Native WebView on macOS and Windows, with built-in signing, installers, and an updater backed by GitHub Releases |
| Core | Go | Process groups and Windows Job Objects through `golang.org/x/sys`, file copying, hashing; easy to read and explain |
| UI | React + TypeScript + Vite | Fast to iterate; a command palette and grid are easy here |
| Storage | SQLite via `modernc.org/sqlite` (pure Go) | One local database for library, sessions, tags, and stats; no cgo, so the CLI cross-compiles cleanly |
| Python runtimes | [uv](https://docs.astral.sh/uv/concepts/python-versions/), bundled alongside the app | Installs any Python version on demand and creates per-app venvs on macOS and Windows |
| Node runtimes | Official Node builds, downloaded and cached per major version | No dependency on whatever Node the machine has |
| CLI | `cubby` binary built from the same Go core | Validate manifests and import from a terminal or script |

One implementation note: all spawning happens in Go. The UI only calls Cubby's own service methods (`Launch`, `Stop`, `Import`) and never runs a command or touches a file itself, so commands that come from manifests never pass through the WebView.

**Alternatives considered.** Tauri 2 with a Rust core was the original pick. It's equally capable, but Rust is a steep language to learn and defend in interviews (D-001). Electron is faster to start since it's all TypeScript, but it ships a heavier app and is weakest at stopping process trees on Windows. A Python Qt app makes Python envs easy but has a weaker packaging and signing story on both platforms.

## Architecture

All behavior lives in the Go core packages; the desktop UI and the CLI are thin front ends over them.

&#91;embedded content: architecture · 2 front ends, 4 core modules, 4 resources\]

The UI never spawns processes or touches files itself: every action is a call to a Wails service backed by the core, which the CLI imports directly. That keeps the core testable without a window and makes scripting imports trivial.

## Manifest format (cubby.toml)

The manifest is the contract between an app and Cubby: if it validates, Cubby can install, run, and later package the app. It lives at the root of the app's folder and carries a `schema` number so the format can evolve without breaking old apps.

A full example, for a Vite web game:

```toml
schema = 1

[app]
id = "dev.john.serve"          # reverse-DNS, stable forever
name = "Serve"
version = "0.4.0"
summary = "Cooking roguelike with a match-3 core"
icon = "assets/icon.png"
screenshots = ["assets/shot-1.png", "assets/shot-2.png"]
readme = "README.md"
repo = "https://github.com/john/serve"
tags = ["games"]

[runtime]
kind = "node"                  # native | static | python | node
version = "20"

[setup]
run = "npm ci && npm run build"

[launch]
type = "web-server"            # window | web-server | static-site | cli
run = "npm run preview -- --port $CUBBY_PORT"
ready = { http = "/", timeout_secs = 30 }
open = "browser"

[package]
exclude = ["node_modules", ".git", "dist"]
```

An app whose settings have their own names maps Cubby's values onto them with `env`, and an app that needs a second toolchain asks for it with `tools` (D-021, D-022):

```toml
# A Python API with a Node-built frontend
[runtime]
kind = "python"
version = "3.12"
tools = { node = "24" }

[setup]
requirements = "backend/requirements.txt"
run = "cd frontend && npm ci && npm run build"

[launch]
type = "web-server"
run = "cd backend && python -m uvicorn app.main:app --port $CUBBY_PORT"
env = { COURSE_DB = "$CUBBY_DATA_DIR/course.db" }
```

`cubby init` drafts a commented manifest like these by looking at a project's files (D-020).

Shorter examples for the other runtimes:

```toml
# Streamlit dashboard
[runtime]
kind = "python"
version = "3.12"

[setup]
requirements = "requirements.txt"   # or pyproject.toml

[launch]
type = "web-server"
run = "streamlit run app.py --server.port $CUBBY_PORT --server.headless true"
open = "browser"
```

```toml
# Plain HTML/JS, no build step
[runtime]
kind = "static"

[launch]
type = "static-site"
root = "public"      # Cubby serves this folder itself
```

```toml
# Godot export, different binary per OS
[runtime]
kind = "native"

[launch.macos]
type = "window"
run = "Serve.app"

[launch.windows]
type = "window"
run = "Serve.exe"
```

**Contract rules**

- Cubby injects `CUBBY_PORT` (a free port), `CUBBY_DATA_DIR` (per-app storage that survives updates), and `CUBBY_APP_ID` into every setup and launch. Commands and `env` values can use them as `$NAME` on every platform; Cubby fills them in itself (D-015), and the validator flags any other `$CUBBY_` name as a typo.
- `[launch].env` sets extra variables for setup and launch. It can't set `CUBBY_*` or `PATH`, and platform tables merge into it variable by variable.
- `[runtime].tools` names extra toolchains (`node`, `python`) by version; they're on `PATH` for setup and launch.
- `[launch].open` is `"window"` (the default: a window of the app's own, shown by a separate viewer process with no access to Cubby's services), `"browser"`, or `"none"` (D-037).
- Apps write user data only to `CUBBY_DATA_DIR`. The install folder may be replaced on every update.
- `[app].network` is `"none"`, `"optional"`, or `"required"` and is shown before install. It is a declaration, not enforcement, in v1.
- `[launch.macos]` and `[launch.windows]` override `[launch]` field by field.
- `[package].exclude` controls what is copied on import; build outputs and dependency folders are rebuilt, never copied.
- `cubby validate` reports every error with file, line, and a suggested fix, and runs on every import.

## Sharing

Private sharing is Cubby's differentiator: John can share an app with the people he picks, whether that's one friend or a group, while it stays off the public internet. Two channels cover the cases, and both end at the same review screen and import pipeline. When an app is ready for everyone, making its repo public is the whole migration: installed copies keep updating from the same source.

|  | Private GitHub repo | .cubby file |
| --- | --- | --- |
| Best for | Both people use GitHub | The recipient doesn't use GitHub |
| Who can install | Everyone invited to the repo, as many as needed | Whoever receives the file, such as a group chat |
| Accounts | GitHub sign-in in Cubby | None |
| Updates | Automatic checks against releases or the default branch | A newer file installs as an update |
| Revoking access | Remove a collaborator; their installed copy stops updating | Not possible once sent |
| Milestone | M5 | M6 |

### From GitHub (public or private)

Any repo with a `cubby.toml` at its root installs from its URL. Public repos need nothing else. For a private repo, the owner adds the recipient as a collaborator, and the recipient signs in to GitHub once inside Cubby.

**Import flow**

1. Paste `github.com/owner/repo` (optionally with `@tag`, `@branch`, or `@sha`), click a `cubby://install?repo=owner/repo` link, or run `cubby import github:owner/repo`.
2. Cubby resolves the ref to a commit SHA and downloads that commit's source archive. No git install is needed on the machine.
3. Cubby validates the manifest and shows a review screen: name, publisher (the repo owner), runtime, network use, and the exact setup and launch commands.
4. Nothing runs until the user clicks Install. From there the normal pipeline takes over: snapshot, hash, setup.

**Rules**

- Sign in with GitHub uses the device flow: Cubby shows a code, the user approves it in the browser, and Cubby never sees a password. The token lives in the macOS Keychain or Windows Credential Manager, never in `cubby.db`.
- Every GitHub version is pinned to a commit SHA, so a version number always means the same code.
- Updates follow the latest GitHub release when the repo has releases, otherwise the default branch. Cubby shows an "Update available" badge and never updates on its own.
- Before an update installs, Cubby shows what changed in the manifest: new commands, new network use, a new runtime.
- If access to a private repo is revoked, the installed version keeps working and stops receiving updates. The app page says why.
- Apps from repos the user doesn't own carry a "From GitHub: owner" badge, with a lock icon for private repos.
- The Share button copies the `cubby://` link and the GitHub URL, and for a private repo reminds the sharer to invite the recipient.

### From a .cubby file

For people who don't use GitHub, an app travels as one file.

1. The sharer clicks Export on the app page. Cubby writes `<name>-<version>.cubby`: a zip of the installed version's source (no environments, no build output), its manifest, and a list of file hashes.
2. They send it any way they like: AirDrop, Discord, email, a Drive link.
3. The recipient double-clicks it (Cubby registers the file type on both platforms) or drags it onto the window, and the same review screen appears.

**Rules**

- The file carries the app `id` and version, so a newer file for an installed app installs as an update, with the same manifest diff.
- A file is a snapshot: no automatic update checks.
- v1 files are unsigned. The review screen says so plainly and never shows a sender name as if it were verified. Signing arrives in M7.
- Exports never include `CUBBY_DATA_DIR`, so the sharer's saves and notes don't travel with the app.
- Cubby warns when an export is over 100 MB, which usually means build output or dependencies weren't excluded.

**Example: the interactive textbook.** If it is plain HTML and JavaScript, it needs no runtime at all, which makes it the ideal first app to share privately, by either channel:

```toml
schema = 1

[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "1.0.0"
summary = "Chapters with live, editable examples"
icon = "assets/icon.png"
network = "none"
tags = ["learning"]

[runtime]
kind = "static"

[launch]
type = "static-site"
root = "site"
```

If it has a build step (Vite, for example), it becomes a `node` runtime whose setup runs the build and whose launch serves the output folder.

## Managed runtimes

Cubby never uses the Python or Node already on the machine. Toolchains are shared across apps by version; environments are private to each installed app version. A fresh laptop with nothing but Cubby can run every app after one online setup pass.

| Runtime | Toolchain | Per-app environment | Setup step | Launch |
| --- | --- | --- | --- | --- |
| Python | uv (pinned, downloaded once) installs the requested version into Cubby's `toolchains/python` | `uv venv` in the app version's folder | `uv pip install -r` from `requirements.txt` or `pyproject.toml` (D-023) | venv's `bin` (or `Scripts`) first on `PATH` |
| Node | Official build for the major version, checksum-verified, cached in `toolchains/node` | `node_modules` in the app version's folder; npm cache inside Cubby | `[setup].run`, usually `npm ci` plus a build | Toolchain first on `PATH` |
| Static | None | None | None | Cubby's built-in static file server on `CUBBY_PORT` |
| Native | None | None | Optional `[setup].run` | Executable or `.app` bundle run directly |

**Behavior**

- Setup runs once per installed version, in the background, with output written to a per-app log file. The app card shows Installing, Ready, or Setup failed with a Retry button.
- A failed setup never touches the previous working version, so a bad update can't break an app that was working.
- After setup, launching works offline.
- Toolchains no app references are cleaned up by a "Free up space" action, never automatically.
- An adapter interface (`provision`, `setup`, `launch_env`) keeps each runtime in its own module, so adding Go or Deno later is one new adapter.

## Process supervision

The supervisor's job is that "Stop" always works and "Launch" always ends with the app in front of John. Most vibe-coded web apps are a tree of processes (`npm` starts `vite`, which starts `esbuild`), so killing one PID is not enough.

**Lifecycle states:** Stopped, Starting, Running, Stopping, Crashed. Starting becomes Running when the readiness check passes, or Crashed if the process exits or the check times out. Running becomes Crashed on an unexpected exit.

**Launch**

1. Pick a free localhost port and set `CUBBY_PORT`, `CUBBY_DATA_DIR`, `CUBBY_APP_ID`, and the runtime's `PATH`.
2. Spawn the process in its own group: a process group on macOS, a Job Object set to kill on close on Windows.
3. For `web-server` and `static-site` apps, poll the `ready` URL until it answers or `timeout_secs` passes, then open the default browser.
4. For `.app` bundles, run the executable named in the bundle's `Info.plist` directly rather than through `open`, so Cubby holds the real PID.

**Stop and recovery**

- Stop sends a graceful signal to the whole group, waits 5 seconds, then force-kills the group. On Windows the graceful step closes the app's windows; console programs are terminated at once (D-027).
- One instance per app by default. Launching a running web app just re-opens its browser tab.
- On a crash, keep the last 50 lines of stderr for the app page. There is no live log viewer in v1, but the per-launch log file is one click away.
- Quitting Cubby with apps running asks first, then stops them (D-030). On the next start, Cubby reconciles any PIDs left in the database from a hard quit, matching each PID with its OS start time so a reused PID is never touched (D-029).
- Every launch writes a session row (start, end, exit code), which feeds Recents and play time.

## Library and UX

The main window is a library, not a file browser: a sidebar of collections, a grid of app cards, and a detail page per app. Everything a user does often is reachable from the keyboard.

| Surface | What it does |
| --- | --- |
| Sidebar | All apps, Recents, Favorites, Running, then user collections. Manifest `tags` seed collections on import; John can add and rename collections freely. |
| App card | Icon, name, runtime badge, status (Ready, Installing, Running, Setup failed), one Play/Stop button. |
| App page | Screenshots, rendered README, repo link, version history, total play time, last launched, setup log, Update from source, Share, Export, Uninstall. |
| Recents | Sorted by last launch; play time summed from session rows. |
| Command palette | `Cmd+K` / `Ctrl+K`: fuzzy search over names, summaries, and tags; Enter launches, `Shift+Enter` opens the app page. |
| Import | Paste a GitHub URL, open a .cubby file, drag a folder onto the window, or `cubby import <path>`. Validation errors show inline with the manifest line that caused them. |

**Polish targets:** the library renders in under 300 ms with 100 apps, search results update on every keystroke, and every empty state (no apps, no recents, failed setup) tells John the next action.

## Data model and on-disk layout

An installed version is an immutable folder identified by its manifest version plus a content hash. Re-importing unchanged code is a no-op; changed code creates a new version even if John forgot to bump the number. The previous version is kept for one-click rollback.

```text
Cubby/                          macOS: ~/Library/Application Support/Cubby
                                 Windows: %LOCALAPPDATA%\Cubby
  cubby.db                      SQLite: library, sessions, collections
  toolchains/
    uv/
    python/cpython-3.12.x/
    node/20.x/
  apps/
    dev.john.serve/
      0.4.0+a1b2c3d/             immutable snapshot + its environment
        cubby.toml
        ...app files...
        .venv/ or node_modules/
        .cubby/install.json     content hash, setup status, toolchain used
  data/
    dev.john.serve/              CUBBY_DATA_DIR, survives updates
  logs/
    dev.john.serve/              one log file per setup and per launch
```

| Table | Key columns |
| --- | --- |
| apps | id, name, current\_version\_id, favorite, added\_at |
| versions | id, app\_id, version, content\_hash, source\_kind (folder, github, or file), source\_path or repo, commit\_sha, imported\_at, setup\_status |
| sessions | id, app\_id, version\_id, pid, port, started\_at, ended\_at, exit\_code |
| collections | id, name, sort\_order |
| app\_collections | app\_id, collection\_id |
| toolchains | kind, version, path, last\_used\_at |

The current version is a database pointer rather than a symlink, because symlinks need extra privileges on Windows. Migrations run on startup and are tested against a copy of the previous schema.

## Milestones

Nine milestones in three phases, measured by what works rather than by dates. Gate 2 (portfolio-ready) is the commitment; M7 and M8 are stretch work: signed bundles and a public catalog.

&#91;embedded content: roadmap · 9 milestones, 3 phases, 2 gates\]

Each phase ends at a gate that must pass on both macOS and Windows before the next phase starts.

### M0 Foundations

- [x] Go module: core packages, `cubby` CLI, Wails app
- [x] Manifest schema v1, parser, and `cubby validate` with line-numbered errors
- [x] SQLite schema and migration runner
- [x] CI on macOS and Windows runners: build, lint, test

Done when CI is green on both OSes and every invalid fixture manifest is rejected at the right line.

### M1 First launches

- [x] Import: copy with `[package].exclude`, content hash, version folder
- [x] Static runtime: built-in file server on `CUBBY_PORT`
- [x] Native runtime: per-OS launch targets, `.app` bundle executable lookup
- [x] Spawn in process groups (macOS) and Job Objects (Windows); Stop button
- [x] Bare-bones grid UI with Play and Stop

Done when a static site and a native game import, launch, and stop from the UI on both OSes.

### M2 Managed runtimes

- [x] Runtime adapter trait shared by all four runtimes
- [x] Bundle uv as a sidecar; Python adapter (toolchain, venv, requirements sync). uv is downloaded once and pinned for now; bundling it in the installer comes with packaging (D-023)
- [x] Node adapter: download, verify checksum, cache; run `[setup].run`
- [x] Background setup with Installing, Ready, and Setup failed states plus log files

Done when, on a fresh VM with only Cubby installed, a Streamlit app and a Vite app both reach Ready and launch.

### M3 Supervision

- [x] Free-port allocation and env injection
- [x] HTTP readiness check, then open the default browser
- [x] Graceful stop, then kill the whole tree; single-instance rule
- [x] Crash detection with stderr tail; session rows; PID reconciliation on startup

Done when an automated test launches each fixture app, stops it, and finds zero orphan processes on both OSes. This is Gate 1.

### M4 Library UX

- [x] Sidebar: All, Recents, Favorites, Running, collections
- [x] App page: screenshots, README, repo link, play time, setup log
- [x] Command palette with fuzzy search and keyboard launch
- [x] Drag-and-drop import with inline validation errors

Done when all of John's existing apps live in Cubby and it is how he launches them for a full week.

### M5 GitHub import, public and private

- [x] Parse GitHub URLs and `github:` refs; resolve a tag, branch, or SHA to a commit
- [x] Download and unpack the commit's source archive into the normal import pipeline
- [x] Sign in with GitHub (device flow), token in the OS keychain, private repo downloads
- [x] Review screen: publisher, public or private, runtime, network use, setup and launch commands
- [x] Register the `cubby://install` link handler on macOS and Windows
- [x] Share button, "From GitHub" badge, update checks, and the revoked-access state

Done when the interactive textbook, in a private repo, installs on a second machine for an invited collaborator, and a non-collaborator gets a clear "no access" message.

### M6 Lifecycle and file sharing

- [x] Update from source or GitHub, version history, one-click rollback
- [x] `.cubby` export, and open-file import with updates matched by app id
- [x] Uninstall and Free up space
- [x] Cubby self-update through the Wails v3 updater, with signed update archives (D-051)
- [ ] Demo video and write-up

Done when a deliberately broken update rolls back in one click with `CUBBY_DATA_DIR` intact, the write-up is published, and a friend has installed the textbook privately both ways: from a private repo and from a .cubby file exported on the other OS. This is Gate 2.

### M7 Signed bundles (stretch)

- [ ] Publisher keys (Ed25519), created and stored in the OS keychain
- [ ] Bundle signatures, verified on install
- [ ] Review screen shows a verified publisher in place of "unsigned"

Done when a signed file from a friend shows them as a verified publisher, and a tampered copy is rejected.

### M8 Public catalog (stretch)

- [ ] Permissions enforced, not just declared (network, files outside the data folder)
- [ ] Trust prompt for new publishers
- [ ] A catalog: a static JSON index of GitHub repos, browsable inside Cubby
- [ ] Signed Cubby installers for both platforms

Done when someone John doesn't know finds an app in the catalog, installs it, and runs it.

## Risks and open questions

The biggest technical risk is Windows process handling; the biggest product risk is running other people's code once sharing exists.

| Risk | Why it bites | Mitigation |
| --- | --- | --- |
| Windows process trees | `npm` is a `.cmd` shim, and Ctrl+C semantics differ from Unix signals | Job Objects from day one; integration tests on a Windows CI runner in M1 |
| Apps ignore `CUBBY_PORT` | Many Vite and Flask apps hardcode a port | Readiness failure suggests the fix; manifest allows a fixed `port` as an escape hatch |
| Disk usage | A `node_modules` per version adds up fast | Keep only current and previous versions; show size per app; "Free up space" action |
| Gatekeeper and SmartScreen | Unsigned binaries from another machine get blocked | Prefer sharing source over binaries; native apps from friends need signing (M7) |
| Cubby's own signing | Unsigned installers warn on both platforms | Friends at Gate 2 get a short guide to opening an unsigned app; buy Apple and Windows certificates before the public catalog (M8) |
| Running untrusted code | GitHub import brings other people's code into v1, running with the user's permissions | Review screen lists every command before setup; nothing runs without a click; manifest diffs on update. Sandboxing stays out of scope |

**Open questions**

- [x] GitHub access: an OAuth app with the broad repo scope (simple, but it also grants write access), or a GitHub App with read-only contents (narrow, but the sharer may need to install it on their repo)? A GitHub App, "Cubby Launcher" (D-040).
- [ ] Should one app be able to declare several launch targets, such as a server and a CLI?
- [x] Should Cubby draft a manifest by inspecting a folder or repo (`package.json`, `requirements.txt`, an `.exe`) so repos without a `cubby.toml` can still be imported? Yes: `cubby init` drafts one for the author to check (D-020).
- [ ] Is a linked "dev mode" (run from the source folder, no copy) worth adding later for apps under active development?
- [ ] What sandboxing is realistic per platform before a public catalog: macOS sandbox profiles, containers, or only signed publishers?
- [x] Final product name, and whether "Cubby" collides with anything. Kept "Cubby" (D-050).

## Portfolio angle

Cubby reads as systems and product engineering rather than another CRUD app, which is the signal a SWE resume needs. The work that earns that signal is the work that is easy to skip, so it is in scope, not optional.

- **Cross-platform systems work:** process groups vs Job Objects, path and signing differences, all behind one Go interface.
- **A real file format:** a versioned schema, a validator with good error messages, and database migrations.
- **Testing:** unit tests for manifest parsing and version hashing; integration tests that import and launch fixture apps (one per runtime) on macOS and Windows CI runners.
- **Release engineering:** tagged builds produce installers for both platforms through CI, with auto-update.
- **Dogfooding:** John's own scattered apps are the first library, which gives honest numbers for the write-up (apps imported, time from fresh machine to all apps running).
- **Write-up:** an architecture diagram, a 60-second demo video, and a "What I learned" section of insights that transfer to other projects.

A resume line it should support: built a cross-platform desktop launcher in Go and TypeScript that provisions isolated Python and Node environments and supervises process trees for N personal apps, shared privately through GitHub or a single file.
