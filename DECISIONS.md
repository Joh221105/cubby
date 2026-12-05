# Decisions

Noteworthy architecture and product decisions for Cubby, with the reasons behind them. Each entry should be enough to answer "why did you do it this way?" on its own.

**Status:** *Accepted* means John decided or approved it. *Proposed* means Claude recommended it and it still needs John's sign-off. *Superseded* means a later decision replaced it.

## Index

| ID | Decision | Status | Date |
| --- | --- | --- | --- |
| D-001 | Build Cubby with Go + Wails v3 instead of Tauri 2 + Rust | Accepted | 2026-11-07 |
| D-002 | First implementation round covers M0 (Foundations) only | Accepted | 2026-11-07 |
| D-003 | Manifest schema v1 allows one launch target per app | Accepted | 2026-11-07 |
| D-004 | A missing `[app].network` is valid and shown as "Not declared" | Accepted | 2026-11-07 |
| D-005 | Use Wails v3 rather than Wails v2 | Proposed | 2026-11-07 |
| D-006 | Schema v1 defaults for fields the spec left open | Proposed | 2026-11-07 |
| D-007 | One Go module: core in `internal/`, CLI in `cmd/cubby`, desktop app in `desktop/` | Proposed | 2026-11-07 |
| D-008 | The validator decodes into a generic map and reports every error with a line and a fix | Proposed | 2026-11-07 |
| D-009 | Pure-Go SQLite (`modernc.org/sqlite`) | Proposed | 2026-11-07 |
| D-010 | Migrations are numbered SQL files tracked by `PRAGMA user_version`; timestamps are Unix milliseconds | Proposed | 2026-11-07 |
| D-011 | The library window is laid out like Steam's game library | Accepted | 2026-11-07 |
| D-012 | A sample library is shown only when the UI runs in a plain browser during development | Proposed | 2026-11-07 |
| D-013 | Frontend tooling: TypeScript 6.0, ESLint, Vitest, and committed Wails bindings | Proposed | 2026-11-07 |
| D-014 | Packaging: NSIS-only Windows installer, macOS 13 minimum | Proposed | 2026-11-07 |
| D-015 | Cubby fills in `$CUBBY_*` variables in commands itself, then runs them with the system shell | Accepted | 2026-11-07 |
| D-016 | Imports copy into a staging folder while hashing, then move into place | Proposed | 2026-11-07 |
| D-017 | Process trees: process groups on macOS, Job Objects started suspended on Windows | Proposed | 2026-11-07 |
| D-018 | Static sites are served by a web server inside Cubby | Proposed | 2026-11-07 |
| D-019 | Until M2, imports are limited to apps Cubby can launch | Proposed | 2026-11-07 |
| D-020 | `cubby init` writes a commented `cubby.toml`, filled in from the project | Accepted | 2026-11-07 |
| D-021 | `[launch.env]` maps Cubby's variables to an app's own names | Accepted | 2026-11-07 |
| D-022 | An app can ask for extra toolchains next to its main runtime | Accepted | 2026-11-07 |
| D-023 | Toolchains: Node from nodejs.org with checksums, Python through a pinned uv, `uv pip install` for dependencies | Proposed | 2026-11-07 |
| D-024 | Setup runs in the background with a log; interrupted setups show as failed; the CLI waits | Proposed | 2026-11-07 |
| D-025 | Web-server launching and readiness pulled forward from M3 | Proposed | 2026-11-07 |
| D-026 | One small adapter per runtime kind | Proposed | 2026-11-07 |
| D-027 | Graceful stop: SIGTERM on macOS, closing windows on Windows, then kill after 5 seconds | Proposed | 2026-11-07 |
| D-028 | Every launch is a session row that records how it ended; crashes keep the last 50 lines of stderr | Proposed | 2026-11-07 |
| D-029 | After a hard quit, leftovers are found by PID plus OS start time and stopped | Proposed | 2026-11-07 |
| D-030 | Quitting with apps running offers Stop and Quit or Cancel, not "keep running" | Proposed | 2026-11-07 |
| D-031 | Collections live in the database; manifest tags seed them on an app's first import only | Proposed | 2026-11-07 |
| D-032 | App images and READMEs are treated as untrusted in Cubby's window | Proposed | 2026-11-07 |
| D-033 | ⌘K opens a fuzzy command palette; the sidebar box only filters | Proposed | 2026-11-07 |
| D-034 | Installed manifests are cached in memory | Proposed | 2026-11-07 |
| D-035 | The sidebar lists only Favorites and Apps for now | Accepted | 2026-11-07 |
| D-036 | Play time isn't shown | Accepted | 2026-11-07 |
| D-037 | Web apps open in a window of their own, shown by a separate viewer process | Accepted | 2026-11-07 |
| D-038 | Each app gets the same port on every launch when it's free | Proposed | 2026-11-07 |
| D-039 | Cubby's icon is a cubbyhole shelf, drawn as SVG | Accepted | 2026-11-07 |
| D-040 | Private installs use a Cubby GitHub App with device-flow sign-in | Accepted | 2026-11-07 |
| D-041 | GitHub apps are downloaded and validated into staging, and install only after a review | Proposed | 2026-11-07 |
| D-042 | Without a ref, Cubby follows the latest release, else the default branch | Proposed | 2026-11-07 |
| D-043 | The sign-in lives in the OS keychain; `CUBBY_GITHUB_TOKEN` overrides it for scripts | Proposed | 2026-11-07 |
| D-044 | Update and access checks run at startup and every 6 hours, kept in memory | Proposed | 2026-11-07 |
| D-045 | `cubby://install` links, with Cubby running as a single instance | Proposed | 2026-11-07 |
| D-046 | Rolling back switches the current version; nothing is reinstalled and data stays | Proposed | 2026-11-07 |
| D-047 | `.cubby` files: a zip with a hashed file list, built from a record kept at import | Proposed | 2026-11-07 |
| D-048 | Links, opened files, and dropped files all become one "open" request for the review | Proposed | 2026-11-07 |
| D-049 | App windows show the app's own icon in the Dock and taskbar | Accepted | 2026-11-07 |
| D-050 | Keep the name "Cubby" for the public release | Accepted | 2026-12-04 |
| D-051 | Cubby updates itself from signed GitHub Releases; Windows installs per user | Proposed | 2026-12-04 |
| D-052 | Restyle the library after John's redesign mockup: hero, tabs, and a quieter sidebar | Accepted | 2026-12-04 |

## Template

```markdown
## D-XXX: <title>

- **Status:** Proposed | Accepted | Superseded by D-YYY · <date>
- **Supersedes:** D-ZZZ (only if it replaces an earlier decision)
- **Context:** What forced a choice.
- **Options considered:** The real alternatives, one line each.
- **Decision:** What we chose.
- **John's reasons:** Only reasons John stated.
- **Drafted by Claude, confirm:** Claude's reasoning, until John confirms it.
- **Revisit if:** A concrete condition that would reopen this.
```

---

## D-001: Build Cubby with Go + Wails v3 instead of Tauri 2 + Rust

- **Status:** Accepted · 2026-11-07
- **Context:** The spec recommended Tauri 2 with a Rust core. Rust wasn't installed, and the stack has to be one John can explain in depth, since Cubby is a portfolio piece.
- **Options considered:** Tauri 2 + Rust (spec's pick); Go + Wails; Electron + TypeScript.
- **Decision:** Go for the core and CLI, Wails v3 for the desktop shell. The UI stays React + TypeScript + Vite.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Go is much faster to learn and explain than Rust and is still strong at the hard parts: processes, files, and Windows Job Objects through `golang.org/x/sys/windows`. It also builds the CLI as a single static binary. Electron was ruled out because stopping process trees on Windows is its weak spot and it ships ~100 MB+ apps. The cost is a smaller desktop-framework community than Tauri's.
- **Revisit if:** Wails v3 blocks a Gate 1 or Gate 2 requirement (file associations, the `cubby://` link handler, the updater, or signing) on macOS or Windows with no workaround.

## D-002: First implementation round covers M0 (Foundations) only

- **Status:** Accepted · 2026-11-07
- **Context:** The spec has nine milestones; the first round needed a stopping point for review.
- **Options considered:** M0 only; M0 + M1; M0 through M3 (Gate 1).
- **Decision:** Build M0 (workspace, manifest schema and validator, SQLite migrations, CI on macOS and Windows), then stop for review.
- **John's reasons:** Chose the recommended option.
- **Drafted by Claude, confirm:** The validator and schema are the contract everything else depends on, so they deserve review before anything is built on top.
- **Revisit if:** M0 lands quickly and the review finds nothing structural to change.

## D-003: Manifest schema v1 allows one launch target per app

- **Status:** Accepted · 2026-11-07
- **Context:** Open question in the spec: should an app be able to declare several launch targets, such as a server and a CLI?
- **Options considered:** One `[launch]` per app; a `[[launch]]` array with names and a default.
- **Decision:** One launch target in schema v1. Several targets can come later as schema 2, which the `schema` number exists for.
- **John's reasons:** Chose the recommended option.
- **Drafted by Claude, confirm:** Every example in the spec has one target, and several targets would complicate the UI, supervision, and validation from day one.
- **Revisit if:** Two or more of John's real apps need a second entry point.

## D-004: A missing `[app].network` is valid and shown as "Not declared"

- **Status:** Accepted · 2026-11-07
- **Context:** The review screen shows network use, but the spec's main example omits `network`.
- **Options considered:** Optional, shown as "Not declared"; required; optional with a default of `"none"`.
- **Decision:** Optional. When it's missing, the review screen says "Not declared."
- **John's reasons:** Chose the recommended option.
- **Drafted by Claude, confirm:** Keeps the spec's own examples valid without understating network use for code from other people.
- **Revisit if:** Network declarations become enforced (M8), at which point an explicit value should be required.

## D-005: Use Wails v3 rather than Wails v2

- **Status:** Proposed · 2026-11-07
- **Context:** Wails v3.0.0 went stable on 2026-10-26 (v3.1.0 on 2026-11-01). v2 (2.17.x) is the mature line.
- **Options considered:** Wails v3; Wails v2.
- **Decision:** Wails v3.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** v3 includes an in-app updater with GitHub Releases support, code signing, and installers for both platforms, which M6 and M8 need. Starting on v2 would mean migrating later. The risk is that v3 has only two weeks of stable releases.
- **Revisit if:** A v3 bug blocks a milestone and the fix isn't in a release within a few weeks.

## D-006: Schema v1 defaults for fields the spec left open

- **Status:** Proposed · 2026-11-07 (the `open` default changed to `"window"` in D-037)
- **Context:** The spec's examples leave a few manifest fields undefined or implied.
- **Options considered:** Define them now; leave them out of v1.
- **Decision:** An optional `[launch].port` lets apps that hardcode a port declare it. `ready` defaults to `{ http = "/", timeout_secs = 30 }` for `web-server` and `static-site` apps. `open` defaults to `"browser"` for those types, and `"none"` turns it off. `[app].version` must be semver without `+build` metadata, because Cubby's version folders use `+` for the content hash (`0.4.0+a1b2c3d`). `[app].id` must be reverse-DNS. Python apps may set both `[setup].requirements` and `[setup].run`; `run` happens after dependencies are installed. For native apps, `[launch].run` is a path to the executable or `.app` bundle rather than a command, so the validator can check that it exists. Static-site apps can't set `run` or `port`, since Cubby serves them itself. Paths always use forward slashes and must stay inside the app folder. A missing platform launch target is a warning, not an error, so single-platform native apps stay valid.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The spec's Risks section already calls for a fixed-port fallback, and the Streamlit example has no `ready`, so these make the spec's examples valid as written.
- **Revisit if:** Dogfooding in M4 turns up an app that these rules reject or launch incorrectly.

## D-007: One Go module: core in `internal/`, CLI in `cmd/cubby`, desktop app in `desktop/`

- **Status:** Proposed · 2026-11-07
- **Context:** The spec has one core library behind two front ends. Wails projects normally assume they are the root of their own Go module.
- **Options considered:** One module with the Wails project in `desktop/`; the Wails project at the repo root; separate modules joined by a `go.work` file.
- **Decision:** One module. Core packages live in `internal/` (`manifest`, `store`, `layout`, `cli`), the CLI's `main` is `cmd/cubby`, and the Wails project (Go `main`, `frontend/`, `build/`) lives in `desktop/`.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** One `go.mod` means one dependency graph and one version of every core package for both front ends. `internal/` keeps the core private to this repo. Wails's build tasks run from `desktop/` and work unchanged inside the parent module. One cost: `go test ./...` also reaches a stray Go package in `node_modules`, so scripts list packages explicitly.
- **Revisit if:** The core needs to be imported by another repo, such as a separate catalog service in M8.

## D-008: The validator decodes into a generic map and reports every error with a line and a fix

- **Status:** Proposed · 2026-11-07
- **Context:** The spec requires `cubby validate` to report every error with its file, line, and a suggested fix.
- **Options considered:** Strict decoding into Go structs (stops at the first type error, with a generic message); decoding into a generic map and checking each key by hand, using the TOML syntax tree for positions.
- **Decision:** Decode into a map, then read each key through a small typed reader that records missing, mistyped, and unknown keys (with "did you mean" suggestions). Positions come from walking go-toml's syntax tree. Every diagnostic must carry a fix, and a test enforces it. Invalid fixtures mark expected errors with `# want error: ...` comments on the exact line.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** It reports all problems in one pass, and every message is written for this schema rather than taken from a decoder. The `# want` fixtures make "rejected at the right line" (M0's done-when) a mechanical check. The cost is more code than struct tags, and go-toml's syntax tree is in its `unstable` package.
- **Revisit if:** go-toml changes its `unstable` API in a way that breaks positions, or the schema grows enough that a declarative schema (e.g. JSON Schema) pays for itself.

## D-009: Pure-Go SQLite (`modernc.org/sqlite`)

- **Status:** Proposed · 2026-11-07
- **Context:** The spec picks SQLite for the library database. Go has a cgo binding (`mattn/go-sqlite3`) and a pure-Go translation (`modernc.org/sqlite`).
- **Options considered:** `mattn/go-sqlite3` (cgo); `modernc.org/sqlite` (pure Go).
- **Decision:** `modernc.org/sqlite`.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** No C toolchain is needed for the CLI or for tests on Windows, and cross-compiling stays simple. It is somewhat slower than C SQLite, which doesn't matter for a library of hundreds of apps.
- **Revisit if:** Profiling shows database time is noticeable in the UI (e.g. the 300 ms library render target in M4).

## D-010: Migrations are numbered SQL files tracked by `PRAGMA user_version`; timestamps are Unix milliseconds

- **Status:** Proposed · 2026-11-07
- **Context:** The spec requires migrations on startup, tested against the previous schema.
- **Options considered:** A migration library (goose, golang-migrate); a small built-in runner. For timestamps, RFC 3339 text or integers.
- **Decision:** A ~70-line runner applies embedded `NNNN_name.sql` files in order, each in one transaction together with its `user_version` bump, and refuses to open a database written by a newer Cubby. A test upgrades from every earlier version and checks that the result matches a fresh install. Timestamps are integer Unix milliseconds (UTC).
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The runner is small enough to read in one sitting and has no dependency. `user_version` is SQLite's own slot for exactly this, so no extra table is needed. A failed migration rolls back completely. Integer timestamps make play time a subtraction and sort correctly.
- **Revisit if:** Migrations need down/rollback steps or Go code rather than plain SQL.

## D-011: The library window is laid out like Steam's game library

- **Status:** Accepted · 2026-11-07
- **Context:** The spec calls Cubby a "Steam-style library" with collections, recents, and app pages, but didn't define the layout.
- **Options considered:** A Steam-like launcher layout; a plain grid with a toolbar.
- **Decision:** A dark window with a sidebar (Home, search, apps grouped into Running, Favorites, each collection, and Uncategorized), a home view with a Recent shelf above an All apps grid of tall cover tiles, and an app page with hero art, a large Play button, last-launched and play-time stats, and a details panel. It uses Cubby's own colors and no Steam branding.
- **John's reasons:** He wants it laid out similar to Steam's game library.
- **Drafted by Claude, confirm:** It's a layout people already know for "a library of things you launch," and it fits the spec's play time and recents. Dark-only for now keeps the art-first tiles readable.
- **Revisit if:** Dogfooding in M4 shows the sidebar or tiles don't scale to John's real number of apps.

## D-012: A sample library is shown only when the UI runs in a plain browser during development

- **Status:** Proposed · 2026-11-07
- **Context:** Until import exists (M1), the real library is always empty, so the layout from D-011 can't be seen or checked.
- **Options considered:** Design against the empty state only; seed fake rows into the real database; show a sample library only in `npm run dev` outside the desktop app.
- **Decision:** The UI loads `library/sample.ts` only when `import.meta.env.DEV` is set and no native webview bridge is present. Production builds strip that branch (checked: the sample's names aren't in the bundle), and the status bar says "Sample library (browser preview)" whenever it is shown.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** It allows designing and screenshotting the layout in a normal browser without touching anyone's real library, and can't leak into a release.
- **Revisit if:** M1 lands and the real library has enough apps to design against, at which point the sample can be deleted.

## D-013: Frontend tooling: TypeScript 6.0, ESLint, Vitest, and committed Wails bindings

- **Status:** Proposed · 2026-11-07
- **Context:** TypeScript 7 is the latest release, but `typescript-eslint` 8.72 supports TypeScript below 6.1 only. Wails generates TypeScript bindings for Go services.
- **Options considered:** TypeScript 7 without type-aware lint; TypeScript 6.0 with `typescript-eslint`. Bindings generated at build time only, or committed.
- **Decision:** TypeScript `~6.0.3`, ESLint (strict `typescript-eslint` and React hooks rules), and Vitest for the pure view logic. The generated bindings are committed, and CI fails if a build changes them.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The React hooks rules already caught an impure render. Committed bindings let the UI typecheck without the Go toolchain and make Go API changes visible in code review.
- **Revisit if:** `typescript-eslint` supports TypeScript 7.

## D-014: Packaging: NSIS-only Windows installer, macOS 13 minimum

- **Status:** Proposed · 2026-11-07
- **Context:** The Wails template ships MSIX and NSIS packaging for Windows and targets macOS 12. Go 1.27's runtime is built for macOS 13, and linking for 12 printed a warning.
- **Options considered:** Keep both Windows formats; NSIS only. macOS 12 or 13 minimum.
- **Decision:** NSIS is the only Windows installer (MSIX files and tasks removed). macOS minimum is 13.0 in the build flags and `Info.plist`.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** NSIS installers are what friends at Gate 2 will run. MSIX mainly matters for the Microsoft Store, which isn't planned. macOS 13 matches what the Go toolchain actually supports.
- **Revisit if:** A Microsoft Store listing becomes a goal, or a Gate 2 friend is on macOS 12.

## D-015: Cubby fills in `$CUBBY_*` variables in commands itself, then runs them with the system shell

- **Status:** Accepted · 2026-11-07
- **Context:** Manifests are shared between macOS and Windows, but shells disagree on variables: `$CUBBY_PORT` works in `sh`, while `cmd.exe` expects `%CUBBY_PORT%`. Setup commands also chain steps with `&&`.
- **Options considered:** Pass commands to each OS's shell unchanged; have Cubby replace `$CUBBY_*` itself, then use the shell; split commands into arguments and skip the shell entirely.
- **Decision:** Before running `[setup].run` or `[launch].run`, Cubby replaces `$CUBBY_PORT`, `${CUBBY_PORT}`, and the other `CUBBY_*` variables with their values. It then runs the command with `/bin/sh -c` on macOS and `cmd.exe /d /s /c` on Windows. The variables are also set in the environment, so apps that read them directly work too.
- **John's reasons:** Approved the recommendation so one manifest works on both platforms.
- **Drafted by Claude, confirm:** Only Cubby's own variables are replaced, so everything else in a command behaves as its shell normally would. Keeping the shell means `&&` and `npm run` work on both platforms, which skipping the shell would break.
- **Revisit if:** Real manifests need shell features that differ between `sh` and `cmd.exe` beyond `&&`, such as pipes or quoting.

## D-016: Imports copy into a staging folder while hashing, then move into place

- **Status:** Proposed · 2026-11-07
- **Context:** The spec names installed versions by version number plus content hash, and requires that re-importing unchanged code is a no-op.
- **Options considered:** Hash the source first, then copy (reads every file twice, and the files can change in between); copy and hash in one pass into a staging folder.
- **Decision:** One pass. Files are copied into a hidden staging folder under `apps/<id>/` while a SHA-256 is computed over each file's path, contents, and executable bit (and each symlink's target), but not timestamps. The staging folder is then renamed to `<version>+<first 7 hash chars>`, or discarded if that version already exists. `.git`, `.cubby`, OS clutter, `node_modules`, `.venv`, and `__pycache__` are always excluded. An exclude pattern without a slash matches a name at any depth; one with a slash matches a path from the root. Symlinks must stay inside the app folder.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The hash always describes exactly the files that were installed, and a half-finished copy can never look installed, because the rename is the last step. The cost is that a no-op re-import still copies the files once before discarding them.
- **Revisit if:** Importing large apps that haven't changed is noticeably slow, in which case a quick hash-only pass can short-circuit the copy.

## D-017: Process trees: process groups on macOS, Job Objects started suspended on Windows

- **Status:** Proposed · 2026-11-07
- **Context:** Stop must end an app and everything it started. The spec calls Windows process handling the biggest technical risk.
- **Options considered:** Kill the PID only; walk the process tree and kill each child; OS grouping (process groups on macOS, Job Objects on Windows).
- **Decision:** On macOS the app becomes the leader of a new process group and Stop sends `SIGKILL` to the group. On Windows the app starts suspended, is put in a Job Object with kill-on-close, and only then resumes (through `NtResumeProcess`), so it can't start a child before it's in the job. When the app exits on its own, anything left in its group is killed too. In M1, Stop kills at once; the graceful signal and 5-second wait arrive in M3.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Walking the tree races with processes being started. Job Objects also mean that if Cubby crashes, Windows kills its apps when the job handle closes. Tests use the test binary as a parent that starts a child, and check that both are gone on both OSes in CI.
- **Revisit if:** An app needs to deliberately leave its group (for example a daemon it means to keep running), or graceful shutdown in M3 needs `CREATE_NEW_PROCESS_GROUP` on Windows.

## D-018: Static sites are served by a web server inside Cubby

- **Status:** Proposed · 2026-11-07
- **Context:** `static-site` apps have no runtime, but they still need to be served over HTTP to open in a browser like other web apps.
- **Options considered:** Open `index.html` as a `file://` URL; start a separate server process; serve from inside Cubby.
- **Decision:** Cubby serves the app's `root` from a Go HTTP server on `127.0.0.1` and a free port, with caching disabled so an updated app never shows stale pages. Stop shuts that server down.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** `file://` pages can't use `fetch` or ES modules reliably. A server inside Cubby needs no runtime and starts instantly, and Stop and status work the same as for any other app.
- **Revisit if:** Static apps need features like SPA fallback routing or custom headers.

## D-019: Until M2, imports are limited to apps Cubby can launch

- **Status:** Proposed · 2026-11-07
- **Context:** M1 can launch static sites and native window apps. Python and Node apps need managed runtimes (M2), and web servers and CLI apps need supervision (M3).
- **Options considered:** Import every valid app and fail at Play; refuse at import with a clear reason.
- **Decision:** `Import` refuses apps it can't launch yet, saying which runtime or launch type is missing. Each milestone that adds a runtime or launch type removes its line from that check.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The library never shows an app whose Play button can only fail.
- **Revisit if:** It becomes useful to keep not-yet-runnable apps in the library, such as when importing all of John's apps at once in M4.

## D-020: `cubby init` writes a commented `cubby.toml`, filled in from the project

- **Status:** Accepted · 2026-11-07
- **Context:** Every app needs a `cubby.toml`, and writing one from scratch means learning the schema first. The spec left open whether Cubby should draft manifests by inspecting a folder.
- **Options considered:** A `cubby init` command; a static template file to copy; both.
- **Decision:** `cubby init [path]` writes a commented `cubby.toml` into the app folder, with values it can detect (name, runtime, versions, likely commands) filled in and the rest marked for the author to finish. It never overwrites an existing manifest, and the result is checked with `cubby validate`.
- **John's reasons:** Suggested a template file that each app fills out, then chose `cubby init` as the way to create it.
- **Drafted by Claude, confirm:** Detection makes the common case a quick edit rather than a blank page, and the comments double as the schema's documentation.
- **Revisit if:** Detection guesses wrong often enough on real apps that a plain template would be less confusing.

## D-021: `[launch.env]` maps Cubby's variables to an app's own names

- **Status:** Accepted · 2026-11-07
- **Context:** Apps already have their own settings. backprop reads `PORT` and `BACKPROP_DATA_DIR`, and BigO reads `COURSE_DB`. Setting them with `PORT=$CUBBY_PORT cmd` only works in `sh`, not `cmd.exe`.
- **Options considered:** An `env` table in the manifest; changing each app to read `CUBBY_*` directly.
- **Decision:** Add an optional `env` table to `[launch]` (and to `[launch.macos]`/`[launch.windows]`), whose values may use `$CUBBY_*` variables, e.g. `env = { PORT = "$CUBBY_PORT", BACKPROP_DATA_DIR = "$CUBBY_DATA_DIR" }`. Cubby fills in the values (as in D-015) and sets them for both setup and launch.
- **John's reasons:** Chose the recommendation, which works on both platforms without changing the apps.
- **Drafted by Claude, confirm:** Apps stay independent of Cubby, and the mapping is visible on the review screen. It's an addition to schema 1 made before any manifests were shared, so it doesn't need a schema bump.
- **Revisit if:** Apps need values Cubby doesn't provide, such as secrets, which should never live in a manifest.

## D-022: An app can ask for extra toolchains next to its main runtime

- **Status:** Accepted · 2026-11-07
- **Context:** BigO's backend is Python 3.11+, but building its frontend needs Node 20+. Schema 1 allowed one runtime per app.
- **Options considered:** Extra toolchains in `[runtime]`; one runtime only, with apps committing their built output.
- **Decision:** `[runtime]` gets an optional `tools` table naming extra toolchains by version, e.g. `kind = "python"`, `version = "3.12"`, `tools = { node = "20" }`. Cubby provisions them like main runtimes and puts them on `PATH` for setup and launch. `kind` still decides how the app's own environment is built.
- **John's reasons:** Chose the recommendation.
- **Drafted by Claude, confirm:** Mixed stacks (a Python API with a Vite frontend) are common in exactly the kind of app Cubby is for, and committing build output to repos is easy to forget.
- **Revisit if:** An app needs two full environments (a venv and an npm project both used at runtime), which `tools` doesn't model.

## D-023: Toolchains: Node from nodejs.org with checksums, Python through a pinned uv, `uv pip install` for dependencies

- **Status:** Proposed · 2026-11-07
- **Context:** Cubby must never use the Node or Python already on a machine, and a fresh machine must be able to run every app after one online setup.
- **Options considered:** Node from nodejs.org, a version manager, or a package manager. uv bundled in the installer or downloaded on first use. `uv pip sync` (the spec's wording), `uv sync`, or `uv pip install`.
- **Decision:** Node is the newest stable release of the requested major version from nodejs.org, verified against its `SHASUMS256.txt` before it's unpacked, and kept in `toolchains/node/<version>`. uv is pinned (0.13.7), downloaded once from its GitHub release with its checksum, and run with `UV_PYTHON_PREFERENCE=only-managed` and `UV_NO_CONFIG=1`, so it only ever uses Pythons it installed into `toolchains/python`. Dependencies go in with `uv pip install -r` for both `requirements.txt` and `pyproject.toml`. Archives are unpacked into a staging folder and refused if an entry would land outside it. Installed toolchains are reused offline.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** `uv pip sync` installs exactly the listed packages without their dependencies, so the unpinned `requirements.txt` files that small apps have (BigO's included) would break. Downloading uv on first use keeps the installer small until packaging (M6). The checksum lists come from the same server as the downloads, so they catch corruption but not a compromised server; signature checks are a later hardening step.
- **Revisit if:** Packaging in M6 makes bundling uv easy, or apps need lockfile-exact installs (then use `uv sync` with `uv.lock` when present).

## D-024: Setup runs in the background with a log; interrupted setups show as failed; the CLI waits

- **Status:** Proposed · 2026-11-07
- **Context:** Setup can take minutes (toolchain downloads, `npm ci`, builds) and can fail.
- **Options considered:** Set up during import and block the UI; set up in the background with states.
- **Decision:** Import records the version as pending and starts setup in the background: toolchains, then the runtime's own environment (D-026), then `[setup].run` through the shell in its own process group. Everything goes to `logs/<app>/<time>-setup.log`. The app shows Installing, then Ready or Setup failed with a Retry button. A setup cut off by quitting Cubby shows as failed on the next start. `cubby import` waits for setup and reports the result, since its process would otherwise end mid-setup. `[launch].env` applies to setup too, so build steps see the same settings.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The library stays usable while an app installs, and a failure always leaves a log behind. Running setup in a process group means canceling it can't leave stray `npm` processes.
- **Revisit if:** Setups need to resume rather than restart after an interruption (e.g. very large downloads).

## D-025: Web-server launching and readiness pulled forward from M3

- **Status:** Proposed · 2026-11-07
- **Context:** BigO and backprop, the first real apps for M2, are both local web servers, which the spec puts in M3.
- **Options considered:** Finish M2 with only static and window apps; bring the basic web-server path forward.
- **Decision:** Web servers launch through the shell with a free `$CUBBY_PORT` (or the manifest's fixed `port`). The app shows Starting until `ready.http` answers with any HTTP response, then Running, and the desktop app opens the browser. If it exits first or doesn't answer within `ready.timeout_secs`, Cubby stops it and the error names the likely fix (`env` or `port`) and the log file. Readiness uses `localhost` because some servers only listen on IPv6. Graceful stop, crash detection with an stderr tail, session rows, and proper port reservation stay in M3.
- **John's reasons:** Not stated yet; follows from choosing BigO and backprop as the M2 targets.
- **Drafted by Claude, confirm:** It made M2's done-when testable on real apps. Any HTTP status counts as ready because a server that answers 404 at `/` is still up.
- **Revisit if:** An app needs a readiness check other than HTTP (a socket or a file), which M3 can add.

## D-026: One small adapter per runtime kind

- **Status:** Proposed · 2026-11-07
- **Context:** The spec calls for a runtime adapter interface so that adding a runtime is one new module. Python, Node, native, and static apps differ in how their environment is built and how they start.
- **Options considered:** `if kind == ...` checks in setup and launch; one adapter per kind.
- **Decision:** `runtimeAdapter` has three methods: `prepare` (build the version's own environment during setup, such as Python's venv), `env` (PATH entries and variables it adds), and `command` (how a launch target starts: the shell, or a native executable directly). Toolchains are provisioned the same way for every kind, outside the adapters.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Setup and launch read the same for every kind, and the Python-specific code lives in one place. Toolchains stay outside adapters because `tools` lets any kind use any toolchain.
- **Revisit if:** A runtime needs hooks at other points, such as cleanup on uninstall in M6.

## D-027: Graceful stop: SIGTERM on macOS, closing windows on Windows, then kill after 5 seconds

- **Status:** Proposed · 2026-11-07
- **Context:** The spec says Stop sends a graceful signal to the whole group, waits 5 seconds, then force-kills. Windows has no SIGTERM, and Ctrl+Break only reaches console programs that share a console with the sender, which a windowed Cubby doesn't have.
- **Options considered:** On Windows: Ctrl+Break through an attached console; `WM_CLOSE` to the job's windows; no graceful step.
- **Decision:** On macOS, Stop sends `SIGTERM` to the process group, waits up to 5 seconds, then sends `SIGKILL`. On Windows, Stop posts `WM_CLOSE` to the visible windows of every process in the Job Object, as clicking the close button would, waits up to 5 seconds, then terminates the job. A job with no windows, such as a web server, is terminated at once rather than after a pointless wait. Either way the app shows Stopping until it exits.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Apps get a chance to save, the way they would when quit by hand. Attaching consoles from a GUI process is fragile, and console servers on Windows generally don't handle Ctrl+Break specially anyway.
- **Revisit if:** A Windows console app needs to clean up on exit (e.g. flush a database), which would justify a console-based Ctrl+Break.

## D-028: Every launch is a session row that records how it ended; crashes keep the last 50 lines of stderr

- **Status:** Proposed · 2026-11-07
- **Context:** The spec wants crash detection with an stderr tail, play time, and recents, all from session rows.
- **Options considered:** Keep crash details in memory; store them with the session (schema 2).
- **Decision:** Launch writes a session row (PID, port, log file, OS start time); the end writes `ended_at`, `exit_code`, and `end_reason`: `stopped` (Stop pressed), `exited` (quit on its own with status 0), `crashed` (non-zero exit, or never answered its readiness check), or `lost` (see D-029). A crash also stores the last 50 stderr lines, each cut at 1,000 characters. An app whose last launch crashed shows Crashed until its next launch, with a report on its page and a link to the full log. Play time sums sessions, counting a running one up to now.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** A crash report survives restarting Cubby, which is when people look for it. This is the first real migration, so the "upgrade from every earlier schema" test now does real work.
- **Revisit if:** Apps write so much to stderr that the 50-line tail misses the cause; the full log is always one click away.

## D-029: After a hard quit, leftovers are found by PID plus OS start time and stopped

- **Status:** Proposed · 2026-11-07
- **Context:** If Cubby is killed or crashes, its sessions stay open. On macOS the apps' process groups keep running; on Windows the Job Objects close with Cubby and kill them. PIDs get reused, so a stored PID alone can't be trusted.
- **Options considered:** Mark leftover sessions lost and leave processes alone; kill by stored PID; kill only when PID and start time both match.
- **Decision:** Each session stores the process's start time as the OS reports it. On startup, Cubby looks at every open session: if a process with that PID has the same start time, Cubby kills its group. If the leader is gone but its process group still exists, the group can only be the app's own leftovers, so Cubby kills it too. If the PID now belongs to another process that leads its own group, Cubby leaves it alone. The session closes as `lost`, with play time up to now if the app was still running and none otherwise.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Leftover apps hold their ports, so stopping them keeps the next launch working, and checking the start time means an unrelated program is never killed.
- **Revisit if:** Users want apps to keep running across a Cubby restart, which would mean re-adopting them instead (see D-030).

## D-030: Quitting with apps running offers Stop and Quit or Cancel, not "keep running"

- **Status:** Proposed · 2026-11-07
- **Context:** The spec says quitting asks whether to stop running apps, which suggests a third choice: quit and leave them running.
- **Options considered:** Stop and Quit, Keep Running, Cancel; only Stop and Quit or Cancel.
- **Decision:** With apps running, quitting shows "1 app is running. Quitting Cubby stops it." with Stop and Quit (the default) and Cancel. Shutdown then stops each app gracefully (D-027) and records its session.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** On Windows the Job Objects that make Stop reliable also kill every app when Cubby exits, so "keep running" couldn't be honored there, and apps left running on macOS would be orphans that Cubby stops on its next start anyway (D-029).
- **Revisit if:** Running apps without Cubby open becomes a goal, which would need jobs that outlive Cubby and re-adopting apps on start.

## D-031: Collections live in the database; manifest tags seed them on an app's first import only

- **Status:** Proposed · 2026-11-07
- **Context:** The spec says manifest `tags` seed collections on import and that John can add and rename collections freely. Until M4, the sidebar grouped apps by tags straight from the manifest, which can't be edited.
- **Options considered:** Keep tags as collections; store collections in the database and seed them from tags every import; seed them on the first import only.
- **Decision:** Collections and memberships live in the `collections` and `app_collections` tables. An app's tags create or join collections (matched without regard to case) the first time it's imported; later versions don't touch its collections. Collections can be created from an app's page, renamed or deleted from the sidebar, and stay when empty. The sidebar shows Running, Favorites, Recents (launched in the last 30 days, up to 8), each collection, then All apps.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Re-seeding on every update would undo the user's own arrangement each time an app changes. Keeping empty collections means a new collection doesn't disappear before the first app goes in.
- **Revisit if:** Shared apps (M5, M6) should suggest collections to the recipient, which may want a prompt rather than silent seeding.

## D-032: App images and READMEs are treated as untrusted in Cubby's window

- **Status:** Proposed · 2026-11-07
- **Context:** App pages show an app's icon, screenshots, and README. Once sharing exists those come from other people, and Cubby's window can call Go services that launch apps, so anything an app ships must not be able to run script there.
- **Options considered:** Serve the app's folder as-is; serve only images, with restrictions; copy images elsewhere at import.
- **Decision:** `/app-files/<app id>/<path>` serves only image files (PNG, JPEG, GIF, WebP, AVIF, SVG, ICO) from the app's installed version, resolved so a path can't leave it, with `nosniff` and a `sandbox` content security policy. READMEs render with react-markdown, which doesn't render raw HTML. Their images load only from inside the app (relative to the README), remote images are shown as placeholders rather than loaded, and only `http(s)` links open, in the default browser, never in Cubby's window.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** It closes the obvious route from a shared README to Cubby's privileged window, and not loading remote images keeps a README from tracking who opened it. Serving from the installed copy means images update with the app.
- **Revisit if:** READMEs commonly rely on remote badges or images, which could be allowed per app after the review screen in M5.

## D-033: ⌘K opens a fuzzy command palette; the sidebar box only filters

- **Status:** Proposed · 2026-11-07
- **Context:** The spec wants `Cmd+K`/`Ctrl+K` fuzzy search where Enter launches and Shift+Enter opens the app page. Until M4, ⌘K focused the sidebar's search box.
- **Options considered:** Make the sidebar box fuzzy and keyboard-driven; a separate palette.
- **Decision:** ⌘K toggles a palette over the window. Every query letter must appear in order; consecutive letters and word starts score more, name matches count double, and with no query it lists recent apps. Arrow keys move, Enter launches, Shift+Enter opens the page, Escape closes. The sidebar box stays a plain filter of the list.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Launching is the palette's job and browsing is the sidebar's; keeping them apart means filtering the sidebar never launches anything by accident. The scoring is small, tested, and dependency-free.
- **Revisit if:** The palette needs more than apps (commands like "Add app" or "Open setup log").

## D-034: Installed manifests are cached in memory

- **Status:** Proposed · 2026-11-07
- **Context:** The library should render in under 300 ms with 100 apps, and the UI reloads the list after every change. Listing apps read and validated each app's manifest from disk every time.
- **Options considered:** Store manifest fields in the database; cache parsed manifests in memory.
- **Decision:** Parsed manifests are cached by version folder for as long as Cubby runs. A test imports 100 apps and requires a warm listing in under 100 ms (with the race detector on).
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Installed versions never change, so the cache can't go stale and needs no invalidation, and the database stays free of duplicated manifest data.
- **Revisit if:** Uninstall or "Free up space" (M6) deletes version folders, which should then drop their cache entries.

## D-035: The sidebar lists only Favorites and Apps for now

- **Status:** Accepted · 2026-11-07
- **Context:** M4 gave the sidebar a filter box and groups for Running, Favorites, Recents, each collection, and All apps (D-031). With only a few apps, that's more structure than the library needs.
- **Options considered:** Keep the full set of groups; show only Favorites and Apps.
- **Decision:** The sidebar shows Home, Favorites (when there are any), and Apps (every app, by name). The filter box and the other groups are gone; a running app still shows "Running" on its row, and the ⌘K palette is still there for finding apps. Collections stay in the database and on app pages.
- **John's reasons:** There aren't many apps yet, so a plain list of apps plus favorites is enough for now.
- **Drafted by Claude, confirm:** Removing it is cheap to undo; the grouping logic is in git history (M4 commit).
- **Revisit if:** The library grows past what fits on one screen of the sidebar, or collections are wanted for browsing again.

## D-036: Play time isn't shown

- **Status:** Accepted · 2026-11-07
- **Context:** M3 added play time (total running time from launch sessions), shown on app pages and offered as a sort order on Home.
- **Options considered:** Keep showing it; remove it from the UI.
- **Decision:** App pages no longer show play time and Home no longer sorts by it. Cubby still records every launch session, which drives Last launched, Recents, and crash reports, and the Go side still computes play time, so showing it again is a UI change only.
- **John's reasons:** He doesn't think the play-time stat is needed.
- **Drafted by Claude, confirm:** Most of these apps are tools rather than games, where time spent isn't a useful number.
- **Revisit if:** Play time becomes useful for the write-up's numbers or for games in the library.

## D-037: Web apps open in a window of their own, shown by a separate viewer process

- **Status:** Accepted · 2026-11-07
- **Context:** Web apps opened in the default browser, which makes them feel like websites rather than apps in a library. Showing them in Cubby's own windows looked simple, but Wails doesn't check where a call to Cubby's Go services comes from, so a page from someone else's app in one of Cubby's windows could launch or stop apps.
- **Options considered:** Keep opening the browser; open app pages in Cubby's own windows; open them in a separate process with no services.
- **Decision:** `open` gains a `"window"` value, now the default for web apps; `"browser"` and `"none"` remain. For `"window"`, Cubby starts itself again in viewer mode (`--cubby-viewer`): a separate process with one window on the app's URL and no services, titled with the app's name and showing its icon in the Dock where the OS can read the icon's format. Closing the window stops the app; stopping the app (or a crash) closes the window; launching a running app brings its window forward. Viewers quit when Cubby does (stdin closes, or on macOS the parent changes; on Windows the Job Object ends them).
- **John's reasons:** He wants apps to open in their own windows rather than a webpage.
- **Drafted by Claude, confirm:** The process boundary means an app's page can do no more than it could in a browser, whatever Wails allows inside a window. Each app also gets its own Dock or taskbar entry, like a desktop app.
- **Revisit if:** Wails gains per-window origin checks for service calls, which would allow simpler in-process windows.

## D-038: Each app gets the same port on every launch when it's free

- **Status:** Proposed · 2026-11-07
- **Context:** Apps got a random free port each launch. Browser storage (localStorage, IndexedDB) is per origin, which includes the port, so a web app storing data in the page lost it on every launch, and in its own window there's no address bar to notice why.
- **Options considered:** Random ports; a port remembered in the database; a port derived from the app's ID.
- **Decision:** An app's preferred port is 41000 plus a hash of its ID modulo 8000 (below the 49152+ range macOS and Windows use for outgoing connections). It's used whenever it's free, for both web servers and static sites; otherwise any free port is. A manifest's fixed `port` still wins.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Deriving it needs no storage and is the same on every machine. Two apps landing on the same preferred port just means the second gets a random one.
- **Revisit if:** Apps keep losing browser storage because their preferred port is often taken; then remember the last port per app.

## D-039: Cubby's icon is a cubbyhole shelf, drawn as SVG

- **Status:** Accepted · 2026-11-07
- **Context:** Cubby still used the Wails template's icon.
- **Options considered:** A wordmark; an abstract mark; a literal cubby.
- **Decision:** A 2×2 cubbyhole shelf on a dark navy squircle: a green Play tile, books, a toy, and one empty slot with a faint "+". The source is SVG in `desktop/build/icon-source` (with regeneration steps in its README). It's rendered to `appicon.png` for the macOS `.icns` and Windows `.ico`, used as an SVG layer for the macOS 26 icon, and shown in the sidebar and as the favicon.
- **John's reasons:** Asked for an icon for Cubby.
- **Drafted by Claude, confirm:** It says "a place to keep your apps" at a glance and uses the app's own palette.
- **Revisit if:** The product name changes (an open question in the spec).

## D-040: Private installs use a Cubby GitHub App with device-flow sign-in

- **Status:** Accepted · 2026-11-07
- **Context:** M5 installs apps from private repositories, which needs a GitHub sign-in. A desktop app can't keep a client secret, and a broad token would let Cubby read every repository a user can see.
- **Options considered:** A classic OAuth App with the `repo` scope; a GitHub App with read-only Contents and Metadata; personal access tokens pasted in by hand.
- **Decision:** A Cubby GitHub App with Contents and Metadata read-only and Device Flow enabled. Users sign in with a one-time code on github.com (no password, no client secret). Its tokens last 8 hours and renew with a refresh token that rotates on every use. The client ID is public and set at build time (`-ldflags`), or with `CUBBY_GITHUB_CLIENT_ID`; builds without one still install public apps. A token reaches only repositories where both the user and the App have access, so sharing privately means inviting a collaborator and installing the App on the repository.
- **John's reasons:** Went with the recommendation to proceed with M5 on a GitHub App.
- **Drafted by Claude, confirm:** It's the least access that works: read-only, per-repository, and short-lived, where an OAuth `repo` token is read-write on everything. The "not found" errors are mapped to what to do: sign in, or ask the owner for an invite and the App.
- **Revisit if:** Owners find installing the App on each repository too much friction for sharing; then reconsider an OAuth App with a narrower scope, if GitHub adds one.
- **Update 2026-12-04:** The App is registered as "Cubby Launcher" ("Cubby" is reserved on GitHub), installable on any account. Its client ID is now a constant in `internal/github` rather than an `-ldflags` value, so dev builds and the CLI can sign in too; `CUBBY_GITHUB_CLIENT_ID` still overrides it at run time.

## D-041: GitHub apps are downloaded and validated into staging, and install only after a review

- **Status:** Proposed · 2026-11-07
- **Context:** Installing from GitHub runs someone else's setup and launch commands on the user's machine.
- **Options considered:** Install straight away like a local folder; show the manifest before downloading (from the API); download and validate first, then review.
- **Decision:** Cubby downloads the commit's tarball into `staging/<id>`, validates its `cubby.toml`, and shows a review: the publisher as GitHub reports it, public or private, the exact commit, runtime, network use, every setup step, the launch command, and environment variables. Nothing runs until Install; Cancel deletes the download, and unreviewed downloads older than a day are cleared when the library opens. Updates get the same review plus a list of what changes (commands, network, runtimes, environment). Installing a repository whose app ID matches an app from a different source says it will replace that app.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Validating before the review means the review shows exactly what will install, from the files that will be copied, not from a separate API read that could differ. The replacement warning stops another publisher from quietly taking over an app by reusing its ID.
- **Revisit if:** Signed bundles (M7) arrive; the review should then show the signature too.

## D-042: Without a ref, Cubby follows the latest release, else the default branch

- **Status:** Proposed · 2026-11-07
- **Context:** `github:owner/repo` doesn't say which version to install, and update checks need something to follow.
- **Options considered:** Always the default branch; always the latest release; release first, then the default branch.
- **Decision:** With no `@ref`, Cubby installs the latest release, or the default branch's head if there are no releases, and update checks follow the same rule. An explicit `@tag`, `@branch`, or `@sha` is remembered and followed instead. Every install records the exact commit.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Releases are what publishers mean for others to use; small personal repositories often have none, so the branch fallback keeps them installable.
- **Revisit if:** Publishers want pre-releases offered, or a repository's releases lag far behind its branch.

## D-043: The sign-in lives in the OS keychain; `CUBBY_GITHUB_TOKEN` overrides it for scripts

- **Status:** Proposed · 2026-11-07
- **Context:** The GitHub token and refresh token need storing somewhere both the desktop app and the CLI can reach.
- **Options considered:** Cubby's SQLite database; a file in the data folder; the macOS Keychain and Windows Credential Manager.
- **Decision:** The token is saved as JSON in the OS credential store (`go-keyring`, service "Cubby", account "github") and never in Cubby's database or logs. `CUBBY_GITHUB_TOKEN`, when set, is used instead and can't be signed out of, for CI and scripts. Tests use go-keyring's in-memory mock.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The OS stores encrypt it and tie it to the user's login; a database row would be readable by any app that can read Cubby's folder.
- **Revisit if:** A platform where Cubby runs has no usable credential store.

## D-044: Update and access checks run at startup and every 6 hours, kept in memory

- **Status:** Proposed · 2026-11-07
- **Context:** GitHub apps should show when an update is available, and when the user has lost access (the "revoked" state).
- **Options considered:** Check only on demand; store check results in the database; check periodically and keep results in memory.
- **Decision:** The desktop app checks every GitHub app 5 seconds after opening and every 6 hours, plus on "Check for updates" and after signing in. A newer commit shows an Update badge and a "Review update" banner; a "not found" shows that access was lost, while the installed copy keeps working. Network errors and rate limits keep the last result. Results aren't stored; they're cheap to recompute.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Each check is two or three small API calls per app, well inside GitHub's limits even signed out. Keeping results in memory avoids stale "update available" rows after an update from the CLI.
- **Revisit if:** Libraries get big enough that checks approach the unauthenticated rate limit (60 requests an hour).

## D-045: `cubby://install` links, with Cubby running as a single instance

- **Status:** Proposed · 2026-11-07
- **Context:** Sharing needs a link that opens Cubby's install review. On Windows, opening a link starts a new copy of the app with the link as an argument.
- **Options considered:** Only share github.com links; a `cubby://` scheme handled by whichever copy starts; a `cubby://` scheme with a single running instance.
- **Decision:** `cubby://install?repo=owner/repo[&ref=...]` is registered in the macOS Info.plist and the Windows installer. The main app runs as a single instance (Wails `SingleInstance`), so a second copy hands its link to the running one and quits; viewer processes are exempt. A link opens the review; it never installs by itself. A link that arrives before the UI loads is held until the UI asks for it. Share shows both the `cubby://` link and the GitHub URL, with a note on inviting collaborators for private repositories.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Treating the link as "open the review" means a link from anywhere can't run anything without the user reading and accepting it.
- **Revisit if:** Links need to work for people without Cubby installed; then add a small web page that redirects to `cubby://` and explains how to get Cubby.

## D-046: Rolling back switches the current version; nothing is reinstalled and data stays

- **Status:** Proposed · 2026-11-07
- **Context:** M6 needs one-click rollback after a broken update, with the app's data intact.
- **Options considered:** Reinstall the old version from its source; keep every version installed and switch which one is current; snapshot the data folder with each version.
- **Decision:** Every installed version already keeps its own folder, including its setup output (venv, node_modules, build), so rolling back only changes which version is current. All versions share the app's data folder, which a rollback never touches. A crashed app's page offers "Roll back to <previous version>", and a Versions panel can switch to any version. A crash only counts against the version that crashed, so rolling back clears it. Switching is refused while the app is running or setting up. `cubby versions`, `cubby rollback`, and `cubby update` do the same from a terminal.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** Switching is instant and can't fail halfway, which matters most right after something broke. Copying the data folder on every update would double disk use for data-heavy apps.
- **Revisit if:** An update changes its data in a way the older version can't read; then consider snapshotting the data folder before updates.

## D-047: `.cubby` files: a zip with a hashed file list, built from a record kept at import

- **Status:** Proposed · 2026-11-07
- **Context:** Exports must contain only the app's source, not the sharer's setup output or data. But setup writes into the version folder, so the folder alone can't tell the two apart.
- **Options considered:** Zip the version folder with the default excludes; keep setup output outside the version folder; record the imported files at import time and export exactly those.
- **Decision:** Each import writes `.cubby/files.json` into the version folder, listing every file with its SHA-256 (the same list the content hash is computed from, so hashes didn't change). An export packs exactly those files, plus a `cubby.json` header holding the app's ID, version, hash, and file list. Opening a file checks the header's hash, every file's SHA-256, and that the zip holds nothing unlisted; it refuses unsafe paths, links that leave the app, and files that unpack past 4 GB. Then the same review as GitHub shows "Publisher: Unknown" because files aren't signed. A file for an installed app ID is reviewed as an update. Versions installed before the record existed export only if their folder still hashes to their recorded content hash.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** The record makes exports exact without changing where setup writes. The recipient gets the sharer's content hash, so the same version is recognizably the same code on both machines. Checking every hash means a damaged or edited file can't install as if it were the original, though without signing (M7) it says nothing about who made it.
- **Revisit if:** Signing (M7) lands; the header is where the signature goes.

## D-048: Links, opened files, and dropped files all become one "open" request for the review

- **Status:** Proposed · 2026-11-07
- **Context:** An install review can now start from a `cubby://` link, a double-clicked `.cubby` file, a file dropped on the window, or a second copy of Cubby on Windows passing either one along.
- **Options considered:** A separate path for each source; one request type that the UI handles in one place.
- **Decision:** All of them become an `OpenRequest` (a GitHub ref or a file path), held until the UI takes it and announced with an event. The UI opens the same install dialog for both kinds. `.cubby` is registered as a document type on macOS (an exported content type, `dev.john.cubby.app-file`) and in the Windows installer.
- **John's reasons:** Not stated yet.
- **Drafted by Claude, confirm:** One path means every way in ends at the same review, which is the rule that nothing installs without the user reading it.
- **Revisit if:** A request should do something other than open a review, such as launching an installed app from a link.

## D-049: App windows show the app's own icon in the Dock and taskbar

- **Status:** Accepted · 2026-11-07
- **Context:** App windows showed Cubby's icon in the Dock. The viewer set the app's icon with `App.SetIcon` before the app was running, which Wails ignores. On Windows, viewers also grouped under Cubby's taskbar button, since they run Cubby's executable, and Windows only reads PNG and ICO icons.
- **Options considered:** Keep Cubby's icon; set the icon at startup and convert where needed.
- **Decision:** The viewer passes the icon through `application.Options.Icon`, which Wails applies at startup. macOS gets the file as is (it reads SVG, PNG, JPEG, WebP, and ICO). On Windows, icons that aren't PNG or ICO are converted to PNG, SVGs drawn at 256×256 with `oksvg`, and each viewer sets its own AppUserModelID (`dev.john.cubby.app.<id>`) so it gets its own taskbar button.
- **John's reasons:** He wants the taskbar to show the icon of the app that's open, not Cubby's.
- **Drafted by Claude, confirm:** `oksvg` is pure Go and needs no system libraries, but it skips SVG text and rounded corners on rects, so a few icons look plainer on Windows than on macOS.
- **Revisit if:** Icons with text matter on Windows; then render SVGs with the system's WebView2 instead.

## D-050: Keep the name "Cubby" for the public release

- **Status:** Accepted · 2026-12-04
- **Context:** Before a public release, the name had to be settled. It runs through 199 files: `cubby.toml`, the `CUBBY_*` variables apps read, `cubby://` links, `.cubby` files, the CLI, and the Go module path. That makes renaming cheap only before people outside install it. No app launcher uses the name, and LogMeIn's CUBBY trademark (Reg. 4444291) was cancelled in 2020, per a third-party database. A daycare app, a self-storage SaaS, an inventory app, and an iOS productivity app use it now. The GitHub App name "Cubby" is reserved by the @cubby account, so the App is "Cubby Launcher".
- **Options considered:** Keep Cubby; rename now to a name clear of other software with a free GitHub name; freeze the identifiers and leave only the display name open.
- **Decision:** Keep "Cubby" everywhere, identifiers and display name alike.
- **John's reasons:** Went with the recommendation to keep it.
- **Drafted by Claude, confirm:** None of the other products is a launcher or developer tool, so confusion is unlikely, and a rename would cost a day and touch the manifest contract. This is a web search, not a legal clearance.
- **Revisit if:** Cubby starts charging, or a launcher or developer tool named Cubby appears.

## D-051: Cubby updates itself from signed GitHub Releases; Windows installs per user

- **Status:** Proposed · 2026-12-04
- **Context:** M6 calls for self-update through the Wails v3 updater. Cubby's builds are unsigned, so the updater's download has to be trusted some other way. Also, Cubby restarting stops running apps, and the Windows installer put Cubby in Program Files, where it can't replace its own executable without an admin prompt.
- **Options considered:** Checksums only (`SHA256SUMS` from the same release); a pinned Ed25519 key that signs each update archive; waiting for Apple and Windows code-signing certificates.
- **Decision:** Release builds carry their version (`-X main.version`) and check GitHub Releases at startup and every 6 hours. Each release ships a `-update.zip` per platform (Cubby.app, or Cubby.exe) and a `.sig` file with two Ed25519 signatures: one over the archive's SHA-256, which Wails's updater checks against the download, and one over a statement of version, archive name, and digest, which Cubby checks first so an old archive can't return under a newer tag. CI signs only on tag builds, with the `CUBBY_UPDATE_SIGNING_KEY` secret of a `release` environment that only `v*` tags may use. Cubby pins the public key (`internal/updatesig`) and refuses unsigned updates. It also refuses to start while an app is setting up, and says so when it can't write beside itself (a translocated or read-only copy). An update shows in the status bar, and its dialog says which running apps will stop before it restarts. Local builds have no version and never update. The Windows installer now installs per user, in `%LOCALAPPDATA%\Programs\Cubby`.
- **John's reasons:** Asked to go ahead with releases and self-update as the next step toward public use.
- **Drafted by Claude, confirm:** A checksum from the same release only catches corruption. Someone who can change the release can change both files. A pinned key means a compromised release page can't push code to every installed Cubby. The private key also lives in John's macOS Keychain ("Cubby update signing key"); losing it means installed copies can't update, only reinstall. Per-user installs need no UAC prompt, the way VS Code's user installer works.
- **Revisit if:** Cubby gets Apple and Windows signing certificates (then also verify the platform signature), or the key may have leaked (ship a release with a new key, which only reinstalls pick up).

## D-052: Restyle the library after John's redesign mockup: hero, tabs, and a quieter sidebar

- **Status:** Accepted · 2026-12-04
- **Context:** John made a redesign mockup (a static HTML page) and asked for something like it in the app. It keeps D-011's sidebar-plus-content layout but changes the look and the app page, and brings collections back to the sidebar, which D-035 had taken out.
- **Options considered:** Copy the mockup's markup and Tailwind; rebuild its look in Cubby's own components and CSS.
- **Decision:** Rebuilt in Cubby's components and CSS: the mockup's palette (charcoal surfaces, emerald accent, rose Stop), rounder cards, and thin scrollbars. The sidebar has the brand, "Find an app… ⌘K" (which opens the D-033 palette), Library Home with a count, apps with favorite stars, collections as filter chips, and Add app and the GitHub account at the bottom. The app page has one hero (icon tile, name, version, summary, pills), an action bar (Play or Stop, last played and a status dot, Favorite, Share, and a "•••" menu for updates, logs, and Uninstall), and Overview and Developer & Setup tabs. Status notices sit above the tabs. The footer shows the app count, with the library path on hover. The Home grid stays.
- **John's reasons:** He wants the app to look like his mockup.
- **Drafted by Claude, confirm:** The mockup loads Tailwind and Google Fonts from CDNs, which an offline app with a content security policy can't do, so its look is rebuilt in CSS and fonts fall back to the system font (Inter if installed). Its "Highlights" cards need content apps don't provide, so the README stays the app's About. The Developer & Setup tab holds versions, source, and the app's `cubby` commands, so the Overview stays about using the app.
- **Revisit if:** Users miss the version list on the first view of an app page, or collections are used enough to deserve their own sidebar groups again.

