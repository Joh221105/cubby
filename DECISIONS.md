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

- **Status:** Proposed · 2026-11-07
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
